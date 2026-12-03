import XCTest

// Resume's probe-and-redial, on iOS.
//
// Backgrounding a phone kills the socket: iOS suspends the process outright, so
// the connection is gone within seconds and nothing on this side notices — a
// suspended app runs no code to notice with. (On a device. The simulator does
// not suspend; see "Three walks" below.) Coming back is therefore not a
// matter of the socket resuming but of the app finding out it is dead and
// dialling again: core.OnLifecycle(.active) -> Connection.Resume -> a Ping probe
// -> redial on the backoff ladder. See Services.Bind and app/connection.go.
//
// The Android walk has watched this happen (about a minute on the ladder). This
// is the same walk on iOS, which no run had reached before: the two platforms
// sever the socket by different mechanisms — a suspended process here, a
// background firewall there — and only the second half, the redial, is shared.
//
// # What counts as proof, and what does not
//
// An earlier version asked "is the connection banner absent?" and called that
// connected. It is not: absence of a banner is also what a backgrounded app,
// a transition, or a query against the wrong element type looks like. That
// version reported a clean redial while its own screenshot showed the home
// screen.
//
// So the signal here is positive and specific — the roster's agent row, which
// only exists once the app is connected AND has folded a rollup. The banner is
// read too, but only to make a failure legible.
//
// Needs an app that is already paired and connected; run CatsPairUITests first.
//
//   scripts/ios-walk.sh CatsResumeUITests
//
// # Three walks, because one could not tell the cases apart
//
// The first version backgrounded for 20s and the roster came back 1.0s after
// foregrounding (cats-mobile N-004). That proved nothing. A desk-side proxy on
// 2026-12-03 showed why: on the simulator a backgrounded app is NOT suspended.
// Its process sleeps rather than stops, and it went on answering catway's
// pings for 160s, past catway's 90s read deadline (wsReadTimeout,
// cmd/catway/catway.go). The socket never died, so nothing was redialled; the
// roster was on screen because the connection had never gone anywhere.
//
//   testForegroundingRedialsTheDesk        away for 120s, past catway's read
//                                          deadline. On a device, where iOS
//                                          does suspend the process, the desk
//                                          has dropped the socket by the time
//                                          the app returns. On a simulator it
//                                          proves only that the app comes back
//                                          connected. Self-contained.
//   testDeskDropShowsTheBannerThenClears   the desk is cut while the app is
//                                          away and held down until the banner
//                                          shows, then restored: the banner
//                                          must appear AND then clear.
//   testResumeProbeFindsASilentSocket      the socket is left open but silent,
//                                          so only the resume probe can find
//                                          it dead; the redial is timed.
//
// The last two need a coordinator at the desk (described on each). Between
// them they cover what the first cannot on a simulator: the banner's
// appear-then-clear, and the probe-and-redial the item is named for.
final class CatsResumeUITests: XCTestCase {

    // catway's wsReadTimeout is 90s: a client that sends nothing for that long
    // is closed. 120s leaves the margin for the last pong landing just before
    // the app was suspended. Only a device suspends; see the class comment.
    private let suspendSeconds: UInt32 = 120

    // buttons, not staticTexts: the roster row's text lives inside a Box with
    // core.OnClick, so UIKit surfaces it as a Button. Plain Text nodes stay
    // StaticText, which is why the banner below is queried the other way.
    private func rosterRow(_ app: XCUIApplication) -> XCUIElement {
        app.buttons.matching(
            NSPredicate(format: "label CONTAINS[c] %@", "claude")).firstMatch
    }

    // Anything the connection banner (root.go) can say. Diagnostic only — never
    // a pass condition, for the reason in the file comment.
    private let bannerPhrases = ["Connecting to", "Reconnecting", "Not connected",
                                 "session has expired", "certificate changed"]

    private func bannerText(_ app: XCUIApplication) -> String? {
        for phrase in bannerPhrases {
            let el = app.staticTexts.matching(
                NSPredicate(format: "label CONTAINS[c] %@", phrase)).firstMatch
            if el.exists { return el.label }
        }
        return nil
    }

    func testForegroundingRedialsTheDesk() throws {
        let app = XCUIApplication()
        app.launch()

        let row = rosterRow(app)
        XCTAssertTrue(row.waitForExistence(timeout: 30),
                      "no agent row to begin with -- is the app paired and connected? "
                      + "Run CatsPairUITests first. Banner says: \(bannerText(app) ?? "(none)")")

        // Out of the foreground. On a device iOS suspends shortly after, and
        // the wait has to outlast the desk's read deadline for the desk to be
        // the one that drops the socket. A simulator does not suspend, so
        // there the socket survives and this only shows the app returning.
        XCUIDevice.shared.press(.home)
        sleep(suspendSeconds)

        app.activate()

        // The app has to be genuinely back in front before anything on screen
        // means anything -- this is what the previous version skipped, and why
        // it screenshotted the home screen and called it a success.
        XCTAssertTrue(app.wait(for: .runningForeground, timeout: 30),
                      "the app never came back to the foreground after activate()")

        // The redial is a backoff ladder, not an instant reconnect -- the
        // Android walk measured about a minute -- so this waits generously. What
        // is asserted is that the roster returns on its own, with no tap.
        let start = Date()
        let back = row.waitForExistence(timeout: 150)
        let elapsed = Date().timeIntervalSince(start)

        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.lifetime = .keepAlways
        shot.name = back ? "resumed" : "still-disconnected"
        add(shot)

        XCTAssertTrue(back,
                      "the app did not redial after foregrounding; "
                      + "the banner says: \(bannerText(app) ?? "(none)")")
        print("==> roster returned \(String(format: "%.1f", elapsed))s after foregrounding")
    }

    // The desk drops the phone while it is away, and stays down until the
    // banner has been seen. Coordinated through marker files in WALK_DIR,
    // passed to xcodebuild as TEST_RUNNER_WALK_DIR (Xcode hands TEST_RUNNER_*
    // variables to the runner with the prefix stripped). The simulator runs as
    // the Mac's user, so the runner can read and write a host path directly.
    //
    //   test         writes bg      after pressing home
    //   coordinator  cuts every connection to the desk and refuses new ones,
    //                writes down
    //   test         activates the app, waits for the banner, writes banner
    //   coordinator  holds a few seconds, accepts again, writes up
    //   test         waits for the banner to clear and the roster to return
    //
    // The coordinator is scripts/deskdrop.py, a TCP forwarder the app was
    // paired through (ios-walk.sh's PORT), not a catway restart: catway signs sessions with a per-process key, so a
    // restart would answer the redial with "session has expired", which is a
    // different path. Skipped when WALK_DIR is unset.
    func testDeskDropShowsTheBannerThenClears() throws {
        guard let dir = ProcessInfo.processInfo.environment["WALK_DIR"], !dir.isEmpty else {
            throw XCTSkip("needs a desk-drop coordinator; set TEST_RUNNER_WALK_DIR")
        }
        let fm = FileManager.default
        func path(_ name: String) -> String { (dir as NSString).appendingPathComponent(name) }
        func touch(_ name: String) { fm.createFile(atPath: path(name), contents: Data()) }
        func await_(_ name: String, _ timeout: TimeInterval) -> Bool {
            let deadline = Date().addingTimeInterval(timeout)
            while Date() < deadline {
                if fm.fileExists(atPath: path(name)) { return true }
                usleep(250_000)
            }
            return false
        }
        func shot(_ name: String) {
            let a = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
            a.lifetime = .keepAlways
            a.name = name
            add(a)
        }

        let app = XCUIApplication()
        app.launch()
        let row = rosterRow(app)
        XCTAssertTrue(row.waitForExistence(timeout: 30),
                      "no agent row to begin with; banner says: \(bannerText(app) ?? "(none)")")

        XCUIDevice.shared.press(.home)
        sleep(3)
        touch("bg")
        XCTAssertTrue(await_("down", 30), "the coordinator never dropped the desk (no down marker)")

        app.activate()
        XCTAssertTrue(app.wait(for: .runningForeground, timeout: 30),
                      "the app never came back to the foreground after activate()")

        // The banner is the claim under test, so it is waited for positively,
        // by its words, not inferred from the roster's absence.
        let reconnecting = app.staticTexts.matching(
            NSPredicate(format: "label CONTAINS[c] %@", "Reconnecting")).firstMatch
        let t0 = Date()
        let sawBanner = reconnecting.waitForExistence(timeout: 30)
        let bannerAfter = Date().timeIntervalSince(t0)
        shot(sawBanner ? "banner-up" : "no-banner")
        touch("banner")
        XCTAssertTrue(sawBanner,
                      "no Reconnecting banner while the desk was down; banner says: \(bannerText(app) ?? "(none)")")
        print("==> banner up \(String(format: "%.1f", bannerAfter))s after foregrounding")

        XCTAssertTrue(await_("up", 60), "the coordinator never brought the desk back (no up marker)")
        let t1 = Date()
        // The ladder tops out at 30s (catsclient/backoff.go), plus jitter, so
        // the next dial after the desk returns lands within about 36s.
        let cleared = NSPredicate(format: "exists == false")
        let gone = XCTWaiter().wait(for: [expectation(for: cleared, evaluatedWith: reconnecting)],
                                    timeout: 90) == .completed
        let clearedAfter = Date().timeIntervalSince(t1)
        let back = row.waitForExistence(timeout: 10)
        shot(gone && back ? "banner-cleared" : "banner-stuck")
        XCTAssertTrue(gone, "the banner never cleared after the desk came back; it says: \(bannerText(app) ?? "(none)")")
        XCTAssertTrue(back, "the banner cleared but the roster row did not return")
        print("==> banner cleared \(String(format: "%.1f", clearedAfter))s after the desk came back")
    }

    // The resume probe itself: Connection.Resume, status Connected, a Ping
    // bounded by probeTimeout (5s), and the redial when it fails.
    //
    // Neither walk above reaches it on a simulator. A backgrounded app is not
    // suspended there (its process sleeps, not stops, and it kept answering
    // catway's pings for 160s on 2026-12-03), so a cut connection is heard at
    // once by the app's own reader, and the app is already Reconnecting when
    // it comes back. The probe only matters for a socket that is dead without
    // having said so, which is what a real phone's suspension leaves behind.
    //
    // So the coordinator (scripts/deskdrop.py) black-holes the socket: it
    // stays open and nothing crosses it, no FIN and no RST. The proxy marks
    // the redial when the new connection arrives, which is the positive
    // signal: the roster stays on screen as "the last known state"
    // throughout, so it cannot show a redial.
    //
    // Why the timing proves it was the probe:
    //
    //   hole ── 2s ── activate ── probe 5s ── close 5s ── redial   (~10s, seen)
    //   hole ── keepalive tick ≤20s ── ping timeout 20s ── close 5s ── redial
    //
    // The app's own keepalive (catsclient/ws.go) sends its next ping at or
    // after the hole and gives it 20s, so it cannot redial before hole+25s,
    // which is about 23s after activation. The probe's path measured 10.9s
    // on 2026-12-03, 5s more than probeTimeout, because WSSocket.Close waits
    // out coder/websocket's close handshake on a peer that will never answer
    // (cats-mobile N-020). A 15s window takes either, and only the probe.
    //
    //   test         writes hole     after pressing home
    //   coordinator  freezes every open connection, writes held
    //   test         checks there is no redialed marker yet, activates the app
    //   coordinator  writes redialed when the next connection opens
    func testResumeProbeFindsASilentSocket() throws {
        guard let dir = ProcessInfo.processInfo.environment["WALK_DIR"], !dir.isEmpty else {
            throw XCTSkip("needs a desk-drop coordinator; set TEST_RUNNER_WALK_DIR")
        }
        let fm = FileManager.default
        func path(_ name: String) -> String { (dir as NSString).appendingPathComponent(name) }
        func exists(_ name: String) -> Bool { fm.fileExists(atPath: path(name)) }

        let app = XCUIApplication()
        app.launch()
        let row = rosterRow(app)
        XCTAssertTrue(row.waitForExistence(timeout: 30),
                      "no agent row to begin with; banner says: \(bannerText(app) ?? "(none)")")

        XCUIDevice.shared.press(.home)
        sleep(2)
        fm.createFile(atPath: path("hole"), contents: Data())
        var deadline = Date().addingTimeInterval(10)
        while Date() < deadline && !exists("held") { usleep(100_000) }
        XCTAssertTrue(exists("held"), "the coordinator never black-holed the socket (no held marker)")
        sleep(2)
        XCTAssertFalse(exists("redialed"),
                       "the app redialled while still in the background; the probe was not what found it")

        app.activate()
        XCTAssertTrue(app.wait(for: .runningForeground, timeout: 30),
                      "the app never came back to the foreground after activate()")
        let t0 = Date()
        var sawBanner = false
        deadline = t0.addingTimeInterval(15)
        while Date() < deadline && !exists("redialed") {
            if !sawBanner, bannerText(app) != nil { sawBanner = true }
            usleep(100_000)
        }
        let elapsed = Date().timeIntervalSince(t0)
        let redialed = exists("redialed")
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.lifetime = .keepAlways
        shot.name = redialed ? "probe-redialed" : "probe-no-redial"
        add(shot)
        XCTAssertTrue(redialed, "no redial within 15s of foregrounding; the probe did not find the dead socket")
        XCTAssertTrue(row.waitForExistence(timeout: 10), "redialled, but the roster row is gone")
        print("==> redial \(String(format: "%.1f", elapsed))s after foregrounding (banner seen: \(sawBanner))")
    }
}
