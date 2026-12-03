import XCTest

// The screens a device walk looks at by eye (cats-mobile N-017, N-018, N-019).
// Each is pinned by a golden and a screen test in Go; what those cannot say is
// how the row reads on glass: a 10px dot beside a badge, a long title against
// a trailing badge, a notice strip wrapping. So each test gets the screen into
// the state under review, asserts the words that prove it is the right state,
// and attaches a screenshot to the result bundle for the walk to read.
//
// The desk has to be staged for them (a paired app, an agent, plugin panes of
// both kinds, workspaces whose trunks differ from their remotes, and a desktop
// window per workspace); the walk's session doc records how. The tests only
// look, apart from following a window in the last one, which is what a viewer
// is allowed to do.
//
//   scripts/ios-walk.sh CatsWalkScreensUITests
final class CatsWalkScreensUITests: XCTestCase {

    private func shot(_ name: String) {
        let a = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        a.lifetime = .keepAlways
        a.name = name
        add(a)
    }

    private func text(_ app: XCUIApplication, _ needle: String) -> XCUIElement {
        app.staticTexts.matching(NSPredicate(format: "label CONTAINS[c] %@", needle)).firstMatch
    }

    // A tab is a Box with OnClick, so it surfaces as a Button whose label is
    // the tab's name, plus ", selected" on the current one (navLabel).
    private func tab(_ app: XCUIApplication, _ name: String) -> XCUIElement {
        app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", name)).firstMatch
    }

    private func launchConnected() -> XCUIApplication {
        let app = XCUIApplication()
        app.launch()
        let row = app.buttons.matching(NSPredicate(format: "label CONTAINS[c] %@", "claude")).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 30), "no agent row: is the app paired and connected?")
        return app
    }

    // N-018: AGENT PLUGINS and PLUGINS, the hairline between plugin blocks, and
    // the type badge against a long terminal title.
    func testAgentsScreenPluginSections() throws {
        let app = launchConnected()
        XCTAssertTrue(text(app, "AGENT PLUGINS").waitForExistence(timeout: 15), "no AGENT PLUGINS heading")
        XCTAssertTrue(app.staticTexts["PLUGINS"].waitForExistence(timeout: 5), "no PLUGINS heading")
        shot("agents-plugin-sections")
    }

    // N-017: the git dot at the head of each window row's badges. Waits for a
    // "behind" phrase, because the server's first git sweep runs ten seconds
    // after the connect and the dots are all muted until then.
    func testWindowsScreenGitDots() throws {
        let app = launchConnected()
        let windows = tab(app, "Windows")
        XCTAssertTrue(windows.waitForExistence(timeout: 5), "no Windows tab")
        windows.tap()
        let behind = app.buttons.matching(NSPredicate(format: "label CONTAINS[c] %@", "behind")).firstMatch
        let behindText = text(app, "behind")
        let deadline = Date().addingTimeInterval(40)
        while Date() < deadline && !behind.exists && !behindText.exists { usleep(500_000) }
        XCTAssertTrue(behind.exists || behindText.exists, "no window row says behind; the git sweep never answered")
        shot("windows-git-dots")
    }

    // N-019: follow a side window, have the desk close it, and read the census
    // line and the notice strip. The desk side is a marker file: the walk's
    // window driver closes the w3 window when close-w3 appears in WALK_DIR.
    func testFollowedWindowClosesLeavesTheNotice() throws {
        guard let dir = ProcessInfo.processInfo.environment["WALK_DIR"], !dir.isEmpty else {
            throw XCTSkip("needs the walk's window driver; set TEST_RUNNER_WALK_DIR")
        }
        let side = ProcessInfo.processInfo.environment["WALK_SIDE"] ?? "level"
        let app = launchConnected()
        tab(app, "Windows").tap()

        let row = app.buttons.matching(NSPredicate(format: "label CONTAINS[c] %@", side)).firstMatch
        XCTAssertTrue(row.waitForExistence(timeout: 15), "no window row for \(side)")
        row.tap()
        let showing = text(app, "showing \(side)")
        XCTAssertTrue(showing.waitForExistence(timeout: 15), "the census never said it was showing \(side)")
        shot("following-\(side)")

        let ws = ProcessInfo.processInfo.environment["WALK_SIDE_WS"] ?? "w3"
        FileManager.default.createFile(atPath: (dir as NSString).appendingPathComponent("close-\(ws)"),
                                       contents: Data())

        let windowless = text(app, "(no window)")
        XCTAssertTrue(windowless.waitForExistence(timeout: 30), "the census line never said (no window)")
        let strip = text(app, "No desktop window is showing")
        let stripLive = strip.waitForExistence(timeout: 5)
        shot("followed-window-closed")

        // The same state drawn from scratch: leaving the tab drops its subtree
        // and coming back builds it anew, with no patch from a previous
        // render. If the strip shows here but not above, the screen is right
        // and the incremental update that reached it is not (the 2026-12-03
        // walk: the strip's slot came out as a second copy of a window row).
        tab(app, "Agents").tap()
        sleep(1)
        tab(app, "Windows").tap()
        let stripFresh = strip.waitForExistence(timeout: 5)
        shot("followed-window-closed-fresh")
        print("==> notice strip: live update \(stripLive), fresh render \(stripFresh)")
        XCTAssertTrue(stripLive, "no windowless notice strip after the live update"
                      + (stripFresh ? " (a fresh render of the tab does show it)" : ""))
        XCTAssertTrue(stripFresh, "no windowless notice strip even when the tab is drawn from scratch")
    }
}
