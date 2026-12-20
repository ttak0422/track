> Historical reference for the retired client. See [ADR 0088](../adr/0088-markdown-in-neovim.md) for v1.

# Clean and dirty native termination regression

```sh
make desktop-clean-termination-test
# Or reuse a release build:
python3 scripts/desktop-clean-termination.py build/desktop/Track.app/Contents/Resources/track
```

The driver compiles the production `AppDelegate`, coordinator and process supervisor unchanged
into a standalone AppKit harness. Constructor injection supplies an owned ephemeral loopback
pair and a nonpersistent WebKit store. These are not launch flags or user settings; production
keeps its fixed origins and persistent store. Each run has a separate bundle identifier,
synthetic vault, machine config and cache. No installed application or user vault is selected.
The driver reserves adjacent ports until launch, and the supervisor verifies its child's readiness
token. Cleanup only targets the process group that the driver created, never a process found by
name or port. Both listeners must disappear. A graceful exit removes its PID lease; a force-killed child may
leave only a stale lease naming a dead PID, removed with the temporary fixture.

The actual window delegate receives `performClose`, and the installed native menu receives a Cmd-Q
key equivalent. OS termination is simulated by calling `applicationShouldTerminate`; this test
never asks macOS to shut down, log out or reboot. A test `NSApplication` subclass records replies
and exits after checking that the Go child has already been reaped. The separate existing
`desktop-shutdown-test.py` checks the real AppKit reply-to-exit handoff as well.

| Scenario | Required result |
| --- | --- |
| Unedited note (Preview/Edit): window Close, Cmd-Q, OS callback | No warning; one positive deferred reply |
| Saved note, empty tab strip, multiple clean tabs | No warning; disk bytes unchanged or successfully saved |
| Dirty note: Cancel then Save and retry Close/Quit | One warning, negative then positive reply; exact saved disk bytes |
| Dirty note: Continue | One warning, positive reply; original disk bytes retained |
| Dirty OS callback and repeated requests | One pending check/sheet, one reply per completed attempt |
| No window / gated startup before first document | No warning; owned startup child is cancelled and reaped safely |
| Startup origin document without workspace/editor capabilities | Conservative warning; Cancel retains its text; an explicitly clean state can then quit |
| Probe error, missing capabilities, 3.5-second blocked WebKit probe | Conservative warning; Cancel replies once; late clean result is ignored |
| Go child suspended with SIGSTOP | No dirty warning; graceful deadline, force stop and reap precede approval |
| Save pending against a SIGSTOP'd server | Cancel keeps draft; resume completes Save; next Quit is clean |
| IME compositionstart before the buffer changes | Cancel protects composition; compositionend restores clean state |
| Dirty note with two tabs open | Cancel and Save preserve the active draft; clean tabs do not mask it |
| Open event editor: window Close / Cmd-Q, then Cancel | One warning; draft remains, cancelling editor makes the next termination clean |

Native confirmation buttons are activated through their real AppKit controls. Editor actions use
DOM buttons and native textarea setters with bubbling input events, without React internals or a
mock server. IME events are synthetic; this does not claim testing a physical input method.
The pending-save case suspends and resumes only the fixture's recorded child. Probe failures and
latency are injected only in the disposable WebKit document.

## Red/green and coverage boundary

At base `bca14a2`, `applicationShouldTerminate` and `windowShouldClose` called the synchronous
potential-data-loss alert unconditionally. With only the fixture constructor seam added, the
native `clean-close` case failed with `prompts=1`, `replies=[]` and
`unexpected unsaved-edits warning in clean-close`. Navigation's existing editor probe did not
participate in either path. The regression requires `prompts=0`, `replies=[true]` after the fix.

Unknown pages, open dialogs and focused embedded frames remain conservative.
An unavailable probe cannot establish a clean editor, so it still warns after a bounded timeout.
The read-only state probe does not add a native command or message bridge. The native Cancel
button leaves the existing web Save action available; this change adds no new save workflow.

`web/src/nativeEventNavigation.test.tsx` runs the literal production native probe against the
real event dialog and workspace capability: untouched/edited, pending/failed save, cancellation,
and successful-save closure. Native `<dialog open>` and explicit ARIA dialogs both stay
conservative. `web/src/components/CalendarEventDialog.navigation.test.tsx` also exercises real
browser-history Back, day-route parameter navigation, pending/failed writes, intentional editor
cancellation, composition/live DOM input, and beforeunload after cancelled Back. The form's
unload listener remains independent of the history library's one-shot unload suppression.

Run `web/src/nativeNavigation.test.tsx` for pending/failed saves, current DOM text, a newer edit
arriving during a save, deletion and mount/unmount behavior. Also run
`desktop-editor-recovery.py` for the existing real offline-save/retry flow and disk verification,
and `desktop-verify.sh` for Swift lifecycle/URL-policy and Go regression tests.


## Startup phase preconditions

`startup-os` holds the fixture's resource launcher before it execs Go. The launcher writes its
owned PID receipt atomically, and the harness has a five-second deadline to observe it. It verifies that
the WebView has no URL, is not loading, and is hidden before scheduling termination. The gate
stays closed until the production supervisor cancels/reaps that PID. The launcher also has its
own bounded release deadline; it never adds a delay to the shipped server. Other scenarios
immediately exec the actual Go executable through the same launcher.

`startup-document-cancel` uses the same gate, then loads a synthetic origin document with a
textarea and no workspace/editor capabilities. That document must produce one conservative
warning, retain its text after Cancel, and issue a single negative reply even with duplicate
termination requests. Clearing the synthetic draft and explicitly reporting clean permits the
next termination. This is distinct from the no-document contract: a zero-delay run-loop selector
alone does not establish that a document has not appeared.

Startup reports include URL, loading/hidden state, navigation completion and monotonic timestamps
at the gated/request/warning phases. Repeated scenario arguments use separate fixtures, for example:

```sh
python3 scripts/desktop-clean-termination.py build/desktop/Track.app/Contents/Resources/track startup-os startup-os startup-document-cancel
python3 -B -m unittest discover -s tests/desktop_termination -v
```

A controlled negative probe applying the no-warning expectation after the unknown document exists
fails with one warning and a negative reply. The same production guard passes the two correctly
conditioned scenarios. Historical failures without document-state observations cannot establish
their exact ordering merely from a subsequent successful rerun; keep their original failure log.
These fixture changes do not alter the production unknown-document or timeout policy.
