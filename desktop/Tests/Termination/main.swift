import AppKit
import Foundation
import TrackWebCore
import WebKit

@MainActor
final class TestApplication: NSApplication {
    var harness: TerminationHarness!
    override func reply(toApplicationShouldTerminate shouldTerminate: Bool) {
        harness.replies.append(shouldTerminate)
        if shouldTerminate {
            harness.complete()
        } else {
            super.reply(toApplicationShouldTerminate: false)
        }
    }
}

@MainActor
final class TerminationHarness: NSObject, NSApplicationDelegate {
    let app: TestApplication
    let delegate: AppDelegate
    let scenario: String
    let resultURL: URL
    var webView: WKWebView!
    var window: NSWindow!
    var prompts = 0
    var handledPanels = Set<ObjectIdentifier>()
    var childPID: Int32?
    var started: TimeInterval = 0
    var replies: [Bool] = []
    var callbackReplies: [Int] = []
    var duplicateSent = false
    var timer: Timer?
    var finished = false
    var phase = "loading fixture"
    var startupSnapshots: [[String: Any]] = []
    var expectedPrompts: Int { scenario.contains("cancel") || scenario == "dirty-discard" || scenario == "dirty-tab-discard" || scenario == "event-discard" ? 1 : 0 }

    init(app: TestApplication) {
        self.app = app
        let args = CommandLine.arguments
        scenario = args[1]
        resultURL = URL(fileURLWithPath: args[3])
        delegate = AppDelegate(application: app, arguments: ["fixture"],
                               workspaceOrigin: URL(string: "http://127.0.0.1:\(args[2])")!,
                               websiteDataStore: .nonPersistent())
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        if scenario != "initial-os" { delegate.applicationDidFinishLaunching(notification) }
        timer = Timer(timeInterval: 0.03, repeats: true) { [weak self] _ in
            MainActor.assumeIsolated { self?.handleAlert() }
        }
        RunLoop.main.add(timer!, forMode: .common)
        RunLoop.main.add(timer!, forMode: .modalPanel)
        if scenario == "startup-os" {
            // Request before yielding to server-readiness tasks and the first document load.
            requestTermination()
        } else {
            Task { @MainActor in
                do { try await run() }
                catch { finish(error: String(describing: error)) }
            }
        }
        Task { @MainActor in
            try? await Task.sleep(for: .seconds(25))
            finish(error: "termination harness timed out")
        }
    }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        let reply = delegate.applicationShouldTerminate(sender)
        callbackReplies.append(Int(reply.rawValue))
        if !duplicateSent && (scenario == "clean-os" || scenario.contains("cancel")) {
            duplicateSent = true
            callbackReplies.append(Int(delegate.applicationShouldTerminate(app).rawValue))
            if let window, delegate.windowShouldClose(window) { finish(error: "duplicate close bypassed pending termination") }
        }
        return reply
    }

    func applicationWillTerminate(_ notification: Notification) { delegate.applicationWillTerminate(notification) }

    func findWebView(_ view: NSView) -> WKWebView? {
        if let web = view as? WKWebView { return web }
        return view.subviews.compactMap(findWebView).first
    }

    func evaluate(_ script: String) async throws -> Any? {
        try await webView.evaluateJavaScript(script)
    }

    func waitFor(_ expression: String) async throws {
        for _ in 0..<200 {
            if (try? await evaluate(expression)) as? Bool == true { return }
            try await Task.sleep(for: .milliseconds(25))
        }
        let details = try? await evaluate("JSON.stringify({url:location.href, editor:window.__trackNativeEditorState?.(), workspace:window.__trackNativeWorkspaceState?.(), text:document.body.innerText.slice(0,1200), links:Array.from(document.links).map(a=>a.getAttribute('href'))})")
        throw Failure("timeout: \(expression); \(details ?? "no details")")
    }

    func recordStartup(_ stage: String) {
        guard scenario.hasPrefix("startup") else { return }
        let view = app.windows.first(where: { $0.delegate === delegate })?.contentView.flatMap(findWebView)
        let coordinator = view?.navigationDelegate as? WebViewCoordinator
        startupSnapshots.append(["stage": stage, "uptime": ProcessInfo.processInfo.systemUptime,
            "url": view?.url?.absoluteString ?? "<nil>", "loading": view?.isLoading ?? false,
            "hidden": view?.isHidden ?? true, "completedNavigation": coordinator?.hasCompletedWorkspaceNavigation ?? false])
    }

    func run() async throws {
        if scenario == "initial-os" {
            perform(#selector(requestTermination), with: nil, afterDelay: 0)
            return
        }
        if scenario == "startup-os" || scenario == "startup-document-cancel" {
            window = app.windows.first { $0.delegate === delegate }!
            webView = findWebView(window.contentView!)!
            guard let path = ProcessInfo.processInfo.environment["TRACK_TERMINATION_STARTUP_GATE"] else {
                throw Failure("startup fixture has no launcher gate")
            }
            let gate = URL(fileURLWithPath: path)
            let deadline = ContinuousClock.now.advanced(by: .seconds(5))
            while !FileManager.default.fileExists(atPath: path) && ContinuousClock.now < deadline {
                try await Task.sleep(for: .milliseconds(25))
            }
            guard let pid = Int32((try? String(contentsOf: gate, encoding: .utf8)) ?? ""), pid > 1 else {
                throw Failure("startup launcher receipt missing before deadline")
            }
            childPID = pid
            try require(kill(pid, 0) == 0, "startup launcher is not running")
            try require(webView.url == nil && !webView.isLoading && webView.isHidden,
                        "startup fixture advanced past its no-document precondition")
            recordStartup("gated-before-document")
            if scenario == "startup-document-cancel" {
                // An origin document without workspace capabilities is unknown, even at startup.
                webView.loadHTMLString("<textarea id='startup-draft'>Fixture startup text 日本語</textarea>",
                                       baseURL: (webView.navigationDelegate as! WebViewCoordinator).workspaceOrigin)
                try await waitFor("document.getElementById('startup-draft')?.value === 'Fixture startup text 日本語' && typeof window.__trackNativeWorkspaceState === 'undefined' && typeof window.__trackNativeEditorState === 'undefined'")
                try require(webView.url != nil, "unknown startup document has no URL")
                recordStartup("unknown-document")
            }
            perform(#selector(requestTermination), with: nil, afterDelay: 0)
            if scenario == "startup-document-cancel" {
                let cancelDeadline = ContinuousClock.now.advanced(by: .seconds(5))
                while replies != [false] && ContinuousClock.now < cancelDeadline {
                    try await Task.sleep(for: .milliseconds(25))
                }
                try require(replies == [false] && prompts == 1, "unknown startup document must warn and Cancel once")
                try require((try await evaluate("document.getElementById('startup-draft')?.value === 'Fixture startup text 日本語'")) as? Bool == true,
                            "Cancel lost the unknown startup document")
                _ = try await evaluate("document.getElementById('startup-draft').value = ''; window.__trackNativeEditorState = () => false; true")
                perform(#selector(requestTermination), with: nil, afterDelay: 0)
            }
            return
        }
        window = app.windows.first { $0.delegate === delegate }!
        webView = findWebView(window.contentView!)!
        try require(webView.uiDelegate?.responds(to: NSSelectorFromString("webView:runJavaScriptConfirmPanelWithMessage:initiatedByFrame:completionHandler:")) == true,
                    "WKWebView must use Track's JavaScript confirmation delegate")
        try await waitFor("window.__trackNativeWorkspaceState?.() === false")
        _ = try await evaluate("(() => { const a = document.createElement('a'); a.href = '/notes/100'; document.body.appendChild(a); a.click(); return true; })()")
        try await waitFor("location.pathname === '/notes/100' && !!document.querySelector('.tab-close') && typeof window.__trackNativeEditorState === 'function'")
        try await waitFor("document.body.innerText.includes('Original fixture') && window.__trackNativeEditorState() === false")
        while webView.isLoading { try await Task.sleep(for: .milliseconds(25)) }
        let cache = URL(fileURLWithPath: ProcessInfo.processInfo.environment["TRACK_CACHE_DIR"]!)
        let leases = try FileManager.default.contentsOfDirectory(at: cache, includingPropertiesForKeys: nil).filter { $0.pathExtension == "pid" }
        childPID = Int32(try String(contentsOf: leases.first!, encoding: .utf8).split(separator: "\n")[0])
        if scenario == "stopped-child-quit" { try require(kill(childPID!, SIGSTOP) == 0, "could not suspend owned child") }
        if scenario == "empty-close" {
            _ = try await evaluate("document.querySelector('.tab-close').click(); true")
            try await waitFor("document.querySelectorAll('.tab').length === 0")
        }
        phase = "clean tab navigation"
        if scenario == "multi-clean" || scenario == "dirty-multi-cancel" {
            _ = try await evaluate("(() => { const a = document.createElement('a'); a.href = '/notes/101'; document.body.appendChild(a); a.click(); return true; })()")
            try await waitFor("document.querySelectorAll('.tab').length === 2")
            _ = try await evaluate("Array.from(document.querySelectorAll('.tab-label')).find(b => b.querySelector('.tab-title').textContent === 'Fixture').click(); true")
            try await waitFor("location.pathname === '/notes/100' && document.body.innerText.includes('Original fixture') && window.__trackNativeEditorState?.() === false")
        }
        phase = "editing fixture"
        if scenario.hasPrefix("event-") {
            _ = try await evaluate("(() => { const a = document.createElement('a'); a.href = '/calendar'; document.body.appendChild(a); a.click(); return true; })()")
            try await waitFor("location.pathname === '/calendar' && window.__trackNativeWorkspaceState?.() === false")
            try await waitFor("Array.from(document.querySelectorAll('button')).some(b => b.textContent === 'New event' && !b.disabled)")
            _ = try await evaluate("Array.from(document.querySelectorAll('button')).find(b => b.textContent === 'New event').click(); true")
            try await waitFor("!!document.querySelector('dialog.calendar-event-dialog[open] input')")
            _ = try await evaluate("""
            (() => { const input = document.querySelector('dialog.calendar-event-dialog input');
            Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, 'Fixture event draft 日本語');
            input.dispatchEvent(new Event('input', {bubbles:true})); return true; })()
            """)
            try await waitFor("document.querySelector('dialog.calendar-event-dialog input').value === 'Fixture event draft 日本語'")
        }
        if scenario.hasPrefix("dirty") || scenario == "saved-quit" || scenario == "pending-cancel" || scenario == "ime-cancel" || scenario == "clean-edit-quit" {
            // First paint may be a confirmed read-only snapshot. Editing fixtures must
            // wait for actual write controls, not equate a readable body with verified storage.
            try await waitFor("!!document.querySelector('button[aria-label^=\"Display mode:\"]:not(:disabled)')")
            phase = "opening edit mode"
            _ = try await evaluate("(() => { if (!document.querySelector('[aria-label=\"Display mode\"]')) document.querySelector('button[aria-label^=\"Display mode:\"]').click(); return true; })()")
            try await waitFor("!!document.querySelector('[aria-label=\"Display mode\"]')")
            _ = try await evaluate("Array.from(document.querySelectorAll('[role=menuitemradio]')).find(b => b.textContent.trim() === 'Edit').click(); true")
            phase = "waiting for writable fixture"
            try await waitFor("!!document.querySelector('form.note-editor .cm-content[contenteditable=true]')")
            phase = "typing fixture"
            if scenario != "ime-cancel" && scenario != "clean-edit-quit" {
            _ = try await evaluate("""
            (() => { const t = document.querySelector('form.note-editor .cm-content');
            t.focus();
            const range = document.createRange();
            range.selectNodeContents(t);
            const selection = window.getSelection();
            selection.removeAllRanges();
            selection.addRange(range);
            document.execCommand('insertText', false, 'Fixture unsaved 日本語'); return true; })()
            """)
            try await waitFor("window.__trackNativeEditorState() === true && !!document.querySelector('.tab.dirty')")
            }
        }
        if scenario == "ime-cancel" {
            _ = try await evaluate("document.querySelector('form.note-editor .cm-content').dispatchEvent(new CompositionEvent('compositionstart', {bubbles:true})); true")
        }
        if scenario == "pending-cancel" {
            try require(kill(childPID!, SIGSTOP) == 0, "could not suspend owned child")
            _ = try await evaluate("document.querySelector('form.note-editor button[type=submit]').click(); true")
            try await waitFor("document.querySelector('form.note-editor button[type=submit]').textContent === 'Saving...'")
        }
        if scenario == "saved-quit" { try await save() }
        if scenario == "timeout-cancel" {
            // Hold WebKit's process, not the native run loop. The bounded probe must settle once;
            // its late clean response must not approve a cancelled termination.
            _ = try await evaluate("window.__trackNativeEditorState = () => { const end = Date.now() + 3500; while (Date.now() < end) {} return false; }; true")
        }
        if scenario == "probe-error-cancel" { _ = try await evaluate("window.__trackNativeEditorState = () => { throw Error('fixture'); }; true") }
        if scenario == "unknown-cancel" { _ = try await evaluate("delete window.__trackNativeEditorState; delete window.__trackNativeWorkspaceState; true") }
        if scenario == "tab-close-clean" || scenario == "dirty-tab-cancel" || scenario == "dirty-tab-discard" {
            phase = "dispatching Cmd-W"
            pressCloseTab()
            phase = "waiting for Cmd-W"
            if scenario == "dirty-tab-cancel" {
                for _ in 0..<200 {
                    if prompts == 1 && window.attachedSheet == nil { break }
                    try await Task.sleep(for: .milliseconds(25))
                }
                try require(prompts == 1, "Cmd-W did not confirm the dirty tab")
                try require((try await evaluate("location.pathname === '/notes/100' && !!document.querySelector('.tab.dirty') && document.querySelector('form.note-editor .cm-content').textContent === 'Fixture unsaved 日本語'")) as? Bool == true,
                            "Cancel must retain the tab, dirty indicator and draft")
                try require(replies.isEmpty, "Cmd-W reached application termination")
                try await save()
                pressCloseTab()
            }
            try await waitFor("location.pathname === '/' && document.querySelectorAll('.tab').length === 0 && window.__trackNativeWorkspaceState?.() === false")
            try require(replies.isEmpty && window.isVisible, "closing the last tab must leave the app open")
            pressCloseTab()
            try await Task.sleep(for: .milliseconds(100))
            try require(replies.isEmpty && window.isVisible, "Cmd-W on an empty strip must not quit")
            perform(#selector(requestTermination), with: nil, afterDelay: 0)
            return
        }
        perform(#selector(requestTermination), with: nil, afterDelay: 0)
        if scenario.contains("cancel") {
            for _ in 0..<300 {
                if replies == [false] { break }
                try await Task.sleep(for: .milliseconds(25))
            }
            try require(replies == [false], "cancel must issue exactly one negative AppKit reply: \(replies)")
            try require(!webView.isHidden, "cancel hid the draft")
            if scenario.hasPrefix("event-") {
                try require((try await evaluate("document.querySelector('dialog.calendar-event-dialog[open] input')?.value === 'Fixture event draft 日本語'")) as? Bool == true,
                            "native Cancel lost the event draft")
                _ = try await evaluate("Array.from(document.querySelectorAll('dialog.calendar-event-dialog button')).find(b => b.textContent === 'Cancel').click(); true")
                try await waitFor("!document.querySelector('dialog[open]') && window.__trackNativeWorkspaceState?.() === false")
            } else if scenario == "ime-cancel" {
                try require((try await evaluate("window.__trackNativeEditorState()")) as? Bool == true, "composition was not protected")
                _ = try await evaluate("document.querySelector('form.note-editor .cm-content').dispatchEvent(new CompositionEvent('compositionend', {bubbles:true})); true")
            } else if scenario == "pending-cancel" {
                try require((try await evaluate("window.__trackNativeEditorState()")) as? Bool == true, "pending save was not protected")
                try require(kill(childPID!, SIGCONT) == 0, "could not resume owned child")
                try await waitFor("window.__trackNativeEditorState() === false && !document.querySelector('.tab.dirty')")
            } else if scenario.hasPrefix("dirty") {
                try require((try await evaluate("window.__trackNativeEditorState()")) as? Bool == true, "cancel lost draft")
                try await save()
            } else {
                try await Task.sleep(for: .seconds(4))
                try require(replies == [false], "late probe issued a second reply")
                _ = try await evaluate("window.__trackNativeEditorState = () => false; true")
            }
            perform(#selector(requestTermination), with: nil, afterDelay: 0)
        }
    }

    func save() async throws {
        _ = try await evaluate("document.querySelector('form.note-editor button[type=submit]').click(); true")
        try await waitFor("window.__trackNativeEditorState() === false && !document.querySelector('.tab.dirty')")
    }

    func pressCloseTab() {
        let event = NSEvent.keyEvent(with: .keyDown, location: .zero, modifierFlags: .command,
            timestamp: ProcessInfo.processInfo.systemUptime, windowNumber: window.windowNumber,
            context: nil, characters: "w", charactersIgnoringModifiers: "w", isARepeat: false, keyCode: 13)!
        if app.mainMenu?.performKeyEquivalent(with: event) != true { finish(error: "Cmd-W not handled") }
    }

    @objc func requestTermination() {
        recordStartup("requested")
        phase = "quitting"
        started = ProcessInfo.processInfo.systemUptime
        if scenario.hasSuffix("close") {
            window.performClose(nil)
        } else if scenario.contains("os") {
            // Simulate the delegate callback used by OS termination; never request logout/shutdown.
            _ = applicationShouldTerminate(app)
        } else {
            let event = NSEvent.keyEvent(with: .keyDown, location: .zero, modifierFlags: .command,
                timestamp: ProcessInfo.processInfo.systemUptime, windowNumber: window.windowNumber,
                context: nil, characters: "q", charactersIgnoringModifiers: "q", isARepeat: false, keyCode: 12)!
            if app.mainMenu?.performKeyEquivalent(with: event) != true { finish(error: "Cmd-Q not handled") }
        }
    }

    func handleAlert() {
        let panels = app.windows.filter { $0 is NSPanel }
        for panel in panels where panel.isVisible && !handledPanels.contains(ObjectIdentifier(panel)) {
            func buttons(_ view: NSView) -> [NSButton] {
                (view as? NSButton).map { [$0] } ?? view.subviews.flatMap(buttons)
            }
            guard let content = panel.contentView else { continue }
            let choices = buttons(content)
            guard let cancel = choices.first(where: { $0.title == "Cancel" }) else { continue }
            handledPanels.insert(ObjectIdentifier(panel))
            prompts += 1
            recordStartup("warning")
            if started == 0 && phase != "dispatching Cmd-W" && phase != "waiting for Cmd-W" {
                cancel.performClick(nil)
                finish(error: "unexpected warning during \(phase)")
                return
            }
            if prompts > expectedPrompts {
                cancel.performClick(nil)
                finish(error: "unexpected unsaved-edits warning in \(scenario)")
                return
            }
            let button = scenario == "dirty-discard" || scenario == "dirty-tab-discard" || scenario == "event-discard" ? choices.first(where: { $0.title == "Continue" })! : cancel
            button.performClick(nil)
        }
    }

    func complete() {
        if started == 0 {
            finish(error: "application terminated before the fixture requested quit"); return
        }
        if let childPID, kill(childPID, 0) == 0 || errno != ESRCH {
            finish(error: "AppKit received approval before owned Go child was reaped"); return
        }
        if scenario == "stopped-child-quit", ProcessInfo.processInfo.systemUptime - started < 2.5 {
            finish(error: "stopped child bypassed bounded graceful shutdown"); return
        }
        if prompts != expectedPrompts { finish(error: "prompt count \(prompts), expected \(expectedPrompts)"); return }
        if replies != (scenario.contains("cancel") && scenario != "dirty-tab-cancel" ? [false, true] : [true]) {
            finish(error: "unexpected termination replies: \(replies)"); return
        }
        if callbackReplies.contains(Int(NSApplication.TerminateReply.terminateCancel.rawValue)) {
            finish(error: "synchronous cancel bypassed deferred flow"); return
        }
        finish(error: nil)
    }

    func finish(error: String?) {
        guard !finished else { return }
        finished = true
        let result: [String: Any] = ["scenario": scenario, "startupSnapshots": startupSnapshots, "ok": error == nil, "error": error ?? "",
                                    "prompts": prompts, "replies": replies, "callbacks": callbackReplies,
                                    "duplicateSent": duplicateSent, "phase": phase, "stopDuration": ProcessInfo.processInfo.systemUptime - started]
        try! JSONSerialization.data(withJSONObject: result, options: [.sortedKeys]).write(to: resultURL)
        print(String(data: try! JSONSerialization.data(withJSONObject: result, options: [.sortedKeys]), encoding: .utf8)!)
        exit(error == nil ? 0 : 1)
    }
}

struct Failure: Error, CustomStringConvertible { let description: String; init(_ value: String) { description = value } }
func require(_ value: Bool, _ message: String) throws { if !value { throw Failure(message) } }
let app = TestApplication.shared as! TestApplication
let harness = TerminationHarness(app: app)
app.harness = harness
app.delegate = harness
app.run()
