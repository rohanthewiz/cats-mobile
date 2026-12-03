#!/usr/bin/env python3
"""A TCP forwarder in front of a walk desk's catway that can drop the phone.

    CTL=<dir> LISTEN=8590 UPSTREAM=8421 scripts/deskdrop.py
    PORT=8590 TEST_RUNNER_WALK_DIR=<dir> scripts/ios-walk.sh        # pair through it
    TEST_RUNNER_WALK_DIR=<dir> scripts/ios-walk.sh CatsResumeUITests

Why a proxy and not a catway restart: catway signs session cookies with a
per-process key (internal/gwauth), so a restart would answer the phone's redial
with "session has expired" -- a different path from the one under test. Cutting
the TCP leg in front of catway severs the socket the way a lost network does,
while the desk itself, and the phone's session, stay up.

    phone --> 127.0.0.1/::1:LISTEN --> (this) --> 127.0.0.1:UPSTREAM catway

The app must be paired THROUGH this port (ios-walk.sh's PORT), or there is no
leg here to cut. The iOS simulator reaches it as localhost and the Android
emulator as 10.0.2.2, both of which land on 127.0.0.1 or ::1.

Two marker protocols, through files in CTL (the tests read the same directory
as WALK_DIR, from TEST_RUNNER_WALK_DIR):

  Desk drop (CatsResumeUITests.testDeskDropShowsTheBannerThenClears)
    test   writes bg        after pressing home
    proxy  aborts every connection and closes the listener, writes down
    test   activates the app, waits for the banner, writes banner
    proxy  waits HOLD seconds, listens again, writes up
    test   waits for the banner to clear and the roster to return

  Black hole (CatsResumeUITests.testResumeProbeFindsASilentSocket)
    test   writes hole      after pressing home
    proxy  freezes every open connection: the app's side stays open and
           silent (no FIN, no RST), catway's side is closed; writes held
    test   activates the app
    proxy  writes redialed when the next connection opens

Markers are cleared when the proxy starts, so each walk needs a fresh start.
Every open, close and state change is logged to stdout with a timestamp. That
log is also the record for the plain resume walk, which uses no markers: it
shows whether the socket the app came back on is the one it left on.
"""
import asyncio
import os
import sys
import time

LISTEN = int(os.environ.get("LISTEN", "8590"))
UPSTREAM = int(os.environ.get("UPSTREAM", "8591"))
CTL = os.environ["CTL"]
HOLD = float(os.environ.get("HOLD", "8"))

T0 = time.time()
conns = {}  # id -> (client writer, upstream writer)
seq = 0


def log(msg):
    print(f"{time.strftime('%H:%M:%S')} +{time.time() - T0:7.1f}s {msg}", flush=True)


def marker(name):
    return os.path.join(CTL, name)


held = []  # client writers kept open, silent, after a black hole (see main)


async def pipe(reader, writer):
    try:
        while True:
            data = await reader.read(65536)
            if not data:
                break
            writer.write(data)
            await writer.drain()
    except asyncio.CancelledError:
        # Cancelled by the black hole: leave both ends exactly as they are.
        # Closing here would send the app a FIN, which is the one thing the
        # black hole exists to withhold.
        raise
    except ConnectionError:
        pass
    try:
        writer.close()
    except Exception:
        pass


async def handle(creader, cwriter):
    global seq
    seq += 1
    cid = seq
    peer = cwriter.get_extra_info("peername")
    try:
        ureader, uwriter = await asyncio.open_connection("127.0.0.1", UPSTREAM)
    except OSError as e:
        log(f"conn {cid} from {peer}: upstream refused ({e})")
        cwriter.close()
        return
    tasks = [asyncio.ensure_future(pipe(creader, uwriter)),
             asyncio.ensure_future(pipe(ureader, cwriter))]
    conns[cid] = (cwriter, uwriter, tasks)
    log(f"conn {cid} open from {peer}")
    if os.path.exists(marker("held")) and not os.path.exists(marker("redialed")):
        open(marker("redialed"), "w").close()
        log(f"conn {cid} is the redial after the black hole")
    try:
        await asyncio.gather(*tasks)
    except asyncio.CancelledError:
        log(f"conn {cid} black-holed (app side left open, silent)")
        return
    conns.pop(cid, None)
    log(f"conn {cid} closed")


async def serve():
    return await asyncio.start_server(handle, host=["127.0.0.1", "::1"], port=LISTEN)


async def main():
    for m in ("bg", "down", "banner", "up", "hole", "held", "redialed"):
        try:
            os.remove(marker(m))
        except FileNotFoundError:
            pass
    server = await serve()
    log(f"listening on :{LISTEN} -> 127.0.0.1:{UPSTREAM}")
    while True:
        await asyncio.sleep(0.25)
        if os.path.exists(marker("bg")) and not os.path.exists(marker("down")):
            log("marker bg: dropping the desk")
            server.close()
            for cw, uw, _ in list(conns.values()):
                for w in (cw, uw):
                    try:
                        w.transport.abort()
                    except Exception:
                        pass
            await server.wait_closed()
            open(marker("down"), "w").close()
            log("desk down (listener closed, connections aborted)")
        # Black hole: the app's socket stays open but nothing crosses it in
        # either direction, as when a phone's network path dies without a
        # FIN or RST. The app cannot tell from its reader; only the probe
        # that Connection.Resume sends on foregrounding can. catway's side
        # is closed, so the desk forgets the phone as it would after its
        # read deadline. The listener stays up: the redial must succeed, and
        # its arrival writes the redialed marker.
        if os.path.exists(marker("hole")) and not os.path.exists(marker("held")):
            log("marker hole: black-holing every open connection")
            for cid, (cw, uw, tasks) in list(conns.items()):
                for t in tasks:
                    t.cancel()
                cw.transport.pause_reading()
                held.append(cw)
                uw.transport.abort()
                conns.pop(cid, None)
            open(marker("held"), "w").close()
            log(f"held {len(held)} app socket(s) open and silent")
        if os.path.exists(marker("banner")) and not os.path.exists(marker("up")):
            log(f"marker banner: holding {HOLD}s, then listening again")
            await asyncio.sleep(HOLD)
            server = await serve()
            open(marker("up"), "w").close()
            log("desk up")


if __name__ == "__main__":
    try:
        asyncio.run(main())
    except KeyboardInterrupt:
        sys.exit(0)
