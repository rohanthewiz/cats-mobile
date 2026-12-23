// Package store is the phone's persistence: which catways it has paired with,
// the session token and certificate pin for each, and the handful of
// preferences the app keeps. It is the catsclient.TrustStore implementation
// the real app runs on.
//
// # Shape
//
// One bytdb file in mobile.DataDir(), one key/value table. The same
// integration shape as church_mobile's session store and grmob's own
// examples/todoapp: the engine opens lazily on first use, every method is
// nil-receiver-safe, and with no data directory registered (the WASM preview,
// bare unit tests) the store runs in memory. Callers never branch on whether
// persistence exists; they get the same answers either way, just not across a
// relaunch.
//
// # The honest security note
//
// The session token IS the credential: there is no second factor and no
// refresh flow (see catsclient.TrustStore). grmob has no keystore binding yet,
// so the token lives in the app's private data directory rather than the
// Keychain or EncryptedSharedPreferences. On a non-rooted device the OS sandbox
// keeps other apps out of it; it is NOT protected at rest by the device
// passcode. The mitigation is server-side: a session expires on catway's TTL,
// and "forget device" here clears the local copy. Swap the read/write pair in
// this file for grmob's keystore when that lands.
//
// # Keys
//
//	token:<endpointID>   the session credential
//	pin:<endpointID>     the certificate's SHA-256, lowercase hex
//	endpoints            the paired endpoints, as a JSON array (Endpoint)
//	active               the endpoint the app connects to on launch
//	ui:sidebar_hidden    "1" while an unfolded screen gives the pane the whole
//	                     width; absent means the sidebar is docked
//
// Tokens and pins are per endpoint id rather than per host so that a
// re-pairing after a certificate regeneration replaces the old pin under the
// same key instead of accumulating stale ones.
package store

import (
	"encoding/json"
	"errors"
	"log"
	"path/filepath"
	"slices"
	"sync"

	"github.com/rohanthewiz/bytdb"
	bsql "github.com/rohanthewiz/bytdb/sql"
	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/grmob/mobile"
)

// Store is the app's persistence handle. Safe for concurrent use: the
// connection manager writes a pin from the dial goroutine while a render
// pass reads the endpoint list.
//
// The zero value is not usable; call Open.
type Store struct {
	mu sync.Mutex
	// mem is the in-memory fallback, and also the write-through cache when
	// the file is open. Reads always come from here after the first load,
	// which keeps a render pass off the disk.
	mem map[string]string
	// eng/db are nil when running in memory.
	eng  *bytdb.Engine
	db   *bsql.DB
	path string
}

var (
	openMu sync.Mutex
	opened *Store
)

// Open returns the store for the current data directory, opening it on first
// use. Cheap to call repeatedly: after the first call it is a mutex acquire
// and a string compare. A changed data directory (tests moving to a fresh
// t.TempDir) closes the old engine and opens the new path.
//
// Never returns nil: with no data directory, or a file that will not open,
// the store runs in memory and says so in the log. Losing "stay paired"
// beats losing the app.
func Open() *Store {
	openMu.Lock()
	defer openMu.Unlock()

	dir := mobile.DataDir()
	path := ""
	if dir != "" {
		path = filepath.Join(dir, "cats.bytdb")
	}
	if opened != nil && opened.path == path {
		return opened
	}
	if opened != nil {
		opened.close()
		opened = nil
	}

	s := &Store{mem: map[string]string{}, path: path}
	if path != "" {
		if err := s.openFile(path); err != nil {
			log.Printf("store: %v; running in memory", err)
		}
	}
	opened = s
	return s
}

// Close releases the engine and forgets the singleton. The app never calls
// it (the engine lives for the process, and bytdb's WAL makes a hard kill
// safe); tests use it to simulate a relaunch.
func Close() {
	openMu.Lock()
	defer openMu.Unlock()
	if opened != nil {
		opened.close()
		opened = nil
	}
}

// openFile opens the bytdb file, creates the table, and loads every row into
// the cache so subsequent reads are memory reads.
func (s *Store) openFile(path string) error {
	eng, err := bytdb.Open(path)
	if err != nil {
		return err
	}
	db := bsql.New(eng)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS kv (key text PRIMARY KEY, value text)`); err != nil {
		_ = eng.Close()
		return err
	}
	res, err := db.Exec(`SELECT key, value FROM kv`)
	if err != nil {
		_ = eng.Close()
		return err
	}
	for _, row := range res.Rows {
		if len(row) < 2 {
			continue
		}
		key, _ := row[0].(string)
		value, _ := row[1].(string)
		if key != "" {
			s.mem[key] = value
		}
	}
	s.eng, s.db = eng, db
	return nil
}

func (s *Store) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.eng != nil {
		if err := s.eng.Close(); err != nil {
			log.Printf("store: closing %s: %v", s.path, err)
		}
		s.eng, s.db = nil, nil
	}
}

// get reads one key from the cache.
func (s *Store) get(key string) (string, bool) {
	if s == nil {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.mem[key]
	return v, ok
}

// put writes one key, to the cache and then to the file. A file write
// failure is returned: pairing persists the token before it activates the
// connection, so a failure surfaces as an error the pair screen shows rather
// than as a session the next launch cannot find.
func (s *Store) put(key, value string) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mem[key] = value
	if s.db == nil {
		return nil
	}
	// DELETE + INSERT rather than an upsert: bytdb's SQL layer has no
	// ON CONFLICT, and the pair is atomic enough under this mutex, which is
	// the only writer.
	if _, err := s.db.Exec(`DELETE FROM kv WHERE key = $1`, key); err != nil {
		return err
	}
	_, err := s.db.Exec(`INSERT INTO kv (key, value) VALUES ($1, $2)`, key, value)
	return err
}

// del removes one key. Failures are logged and swallowed: local teardown
// must always succeed from the caller's perspective, so that "forget device"
// works in airplane mode and a corrupt row cannot trap the user with a
// server they cannot reach.
func (s *Store) del(key string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.mem, key)
	if s.db == nil {
		return
	}
	if _, err := s.db.Exec(`DELETE FROM kv WHERE key = $1`, key); err != nil {
		log.Printf("store: deleting %s: %v", key, err)
	}
}

// --- catsclient.TrustStore --------------------------------------------------

func (s *Store) ReadToken(endpointID string) (string, bool, error) {
	v, ok := s.get("token:" + endpointID)
	return v, ok, nil
}

func (s *Store) WriteToken(endpointID, token string) error {
	return s.put("token:"+endpointID, token)
}

func (s *Store) ClearToken(endpointID string) error {
	s.del("token:" + endpointID)
	return nil
}

func (s *Store) ReadPin(endpointID string) (string, bool, error) {
	v, ok := s.get("pin:" + endpointID)
	return v, ok, nil
}

func (s *Store) WritePin(endpointID, sha256Hex string) error {
	return s.put("pin:"+endpointID, sha256Hex)
}

// ClearPin forgets an endpoint's certificate. Part of "forget device": a
// re-pairing after the server regenerated its certificate must start from
// no pin, or DecideCert reports a mismatch against the one it just forgot.
func (s *Store) ClearPin(endpointID string) {
	s.del("pin:" + endpointID)
}

// --- endpoints ----------------------------------------------------------------

const (
	keyEndpoints = "endpoints"
	keyActive    = "active"
)

// Endpoints is every catway the phone has paired with, in pairing order.
// The slice is the caller's to keep; it is decoded fresh from the cache.
func (s *Store) Endpoints() []catsclient.Endpoint {
	raw, ok := s.get(keyEndpoints)
	if !ok || raw == "" {
		return nil
	}
	var list []catsclient.Endpoint
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		// A row that will not decode is treated as empty rather than fatal;
		// the next pairing overwrites it. Logged so it is not silent.
		log.Printf("store: endpoints row is unreadable: %v", err)
		return nil
	}
	return list
}

// AddEndpoint records an endpoint, replacing any earlier one with the same
// ID, and makes it the active one. Pairing again with the same server is the
// common way to recover from a regenerated certificate, so "same id" means
// "replace", not "duplicate".
func (s *Store) AddEndpoint(e catsclient.Endpoint) error {
	list := s.Endpoints()
	replaced := false
	for i := range list {
		if list[i].ID == e.ID {
			list[i] = e
			replaced = true
		}
	}
	if !replaced {
		list = append(list, e)
	}
	if err := s.putEndpoints(list); err != nil {
		return err
	}
	return s.put(keyActive, e.ID)
}

// RemoveEndpoint forgets an endpoint and everything stored under its id. If
// it was the active one, the first remaining endpoint (if any) becomes
// active, so the app lands on a working server rather than an empty screen.
func (s *Store) RemoveEndpoint(id string) error {
	list := s.Endpoints()
	kept := list[:0]
	for _, e := range list {
		if e.ID != id {
			kept = append(kept, e)
		}
	}
	if err := s.putEndpoints(kept); err != nil {
		return err
	}
	_ = s.ClearToken(id)
	s.ClearPin(id)
	if active, _ := s.get(keyActive); active == id {
		if len(kept) > 0 {
			return s.put(keyActive, kept[0].ID)
		}
		s.del(keyActive)
	}
	return nil
}

// MoveEndpoint records that a desk is now reached at host:port, keeping its
// credential, its certificate pin, its place in the list and whether it is the
// active one. It returns the endpoint as stored.
//
// The desk's id is its address (Endpoint.WithAddress), so everything filed
// under the old id is refiled. The file has no transaction across keys, so the
// order is what keeps a kill in the middle harmless:
//
//	token, pin          under the new id; nothing refers to them yet
//	endpoints: old, new both listed, both usable
//	active: new
//	endpoints: new
//	token, pin          deleted under the old id
//
// At every step the active id names a listed endpoint that has its credential.
// The worst a kill leaves is the old address still in the list, to be
// forgotten by hand.
//
// An address another desk already holds is refused: the two would share an id,
// and one desk's credential would replace the other's.
func (s *Store) MoveEndpoint(id, host string, port int) (catsclient.Endpoint, error) {
	list := s.Endpoints()
	at := -1
	for i := range list {
		if list[i].ID == id {
			at = i
		}
	}
	if at < 0 {
		return catsclient.Endpoint{}, errors.New("that desk is no longer paired")
	}
	old := list[at]
	moved := old.WithAddress(host, port)
	if moved.Host == old.Host && moved.Port == old.Port {
		return old, nil
	}
	for i, e := range list {
		// By address as well as by id: an id written by an older build, or
		// from an IPv6 address typed by hand, may spell the address another
		// way.
		if i != at && (e.ID == moved.ID || (e.Host == moved.Host && e.Port == moved.Port)) {
			return catsclient.Endpoint{}, errors.New("another paired desk is already at " + moved.Label())
		}
	}
	// The new id can equal the old one, for an endpoint whose id did not match
	// its address. Then there is nothing to refile, only the entry to replace.
	refile := moved.ID != old.ID

	if refile {
		if token, ok, _ := s.ReadToken(old.ID); ok {
			if err := s.WriteToken(moved.ID, token); err != nil {
				return catsclient.Endpoint{}, err
			}
		}
		if pin, ok, _ := s.ReadPin(old.ID); ok {
			if err := s.WritePin(moved.ID, pin); err != nil {
				return catsclient.Endpoint{}, err
			}
		}
		if err := s.putEndpoints(slices.Insert(slices.Clone(list), at+1, moved)); err != nil {
			return catsclient.Endpoint{}, err
		}
		if active, _ := s.get(keyActive); active == old.ID {
			if err := s.put(keyActive, moved.ID); err != nil {
				return catsclient.Endpoint{}, err
			}
		}
	}
	list[at] = moved
	if err := s.putEndpoints(list); err != nil {
		return catsclient.Endpoint{}, err
	}
	if refile {
		_ = s.ClearToken(old.ID)
		s.ClearPin(old.ID)
	}
	return moved, nil
}

func (s *Store) putEndpoints(list []catsclient.Endpoint) error {
	if len(list) == 0 {
		s.del(keyEndpoints)
		return nil
	}
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return s.put(keyEndpoints, string(raw))
}

// Active is the endpoint the app connects to on launch, or false when the
// phone has never paired (or has forgotten every server).
func (s *Store) Active() (catsclient.Endpoint, bool) {
	id, ok := s.get(keyActive)
	if !ok {
		return catsclient.Endpoint{}, false
	}
	for _, e := range s.Endpoints() {
		if e.ID == id {
			return e, true
		}
	}
	return catsclient.Endpoint{}, false
}

// SetActive switches which endpoint the app connects to. Unknown ids are
// ignored rather than stored, so Active can never name an endpoint the list
// does not hold.
func (s *Store) SetActive(id string) error {
	for _, e := range s.Endpoints() {
		if e.ID == id {
			return s.put(keyActive, id)
		}
	}
	return nil
}

// --- layout preferences --------------------------------------------------------

// keySidebarHidden holds the unfolded layout's mode. A ui: prefix keeps the
// preferences apart from the credential keys above, so a later "reset
// preferences" can clear one family without touching the other.
const keySidebarHidden = "ui:sidebar_hidden"

// SidebarHidden reports whether the unfolded layout gives the open pane the
// whole width. False until the user hides the sidebar: a first unfold shows
// the roster beside the pane, which is the layout that explains itself.
//
// A device preference rather than a per-endpoint one. It describes how the
// person holds and reads this phone, which does not change with the desk it
// is paired to.
func (s *Store) SidebarHidden() bool {
	v, _ := s.get(keySidebarHidden)
	return v == "1"
}

// SetSidebarHidden records the unfolded layout's mode. Showing the sidebar
// deletes the key instead of writing "0", so the default is never stored and
// a store that has never been toggled holds nothing for this preference.
//
// A failed write is returned but leaves the cache updated (put writes the
// cache first), so the toggle still takes effect for this run; only the
// relaunch forgets it.
func (s *Store) SetSidebarHidden(hidden bool) error {
	if !hidden {
		s.del(keySidebarHidden)
		return nil
	}
	return s.put(keySidebarHidden, "1")
}
