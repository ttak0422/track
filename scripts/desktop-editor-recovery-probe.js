// Runs only in the disposable WKWebView harness. No React internals or mocked network.
(() => {
  const headings = '\n\n## First section\n\n## Second section\n';
  const original = 'WK3 original body' + headings.trimEnd();
  const draft = 'WK3 unsaved draft\n日本語 café — second line\n' + headings;
  const finalBody = draft + 'Edited after retry.';
  const editor = () => document.querySelector('form.note-editor textarea[aria-label="Note body"]');
  const live = () => document.querySelector('form.note-editor .cm-content');
  const save = () => document.querySelector('form.note-editor button[type="submit"]');
  const assert = (ok, message) => { if (!ok) throw new Error(message); };
  const wait = async (predicate, message) => {
    const deadline = Date.now() + 12000;
    while (Date.now() < deadline) {
      if (await predicate()) return;
      await new Promise(resolve => setTimeout(resolve, 50));
    }
    throw new Error(message + '; UI=' + document.body.innerText.slice(0, 1500));
  };
  const mode = async label => {
    await wait(() => document.querySelector('button[aria-label^="Display mode:"]'), 'mode controls absent');
    if (!document.querySelector('[aria-label="Display mode"]')) {
      document.querySelector('button[aria-label^="Display mode:"]').click();
    }
    await wait(() => document.querySelector('[aria-label="Display mode"]'), 'mode menu absent');
    const button = [...document.querySelectorAll('[role="menuitemradio"]')]
      .find(button => button.textContent.trim() === label);
    assert(button, `missing ${label} mode`);
    button.click();
    await wait(() => label === 'Preview' ? !editor() && !live() : label === 'Edit' ? live() : editor(), 'mode did not change');
  };
  const type = value => {
    // Native setter bypasses React's DOM value tracker; input exercises its real onChange handler.
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value').set.call(editor(), value);
    editor().dispatchEvent(new Event('input', { bubbles: true }));
  };
  // On restart the old document can still show an enabled Save button while
  // the new process is serving confirmed notes from a read-only snapshot.
  const writable = async () => {
    const response = await fetch('/api/storage', { cache: 'no-store' });
    assert(response.ok, `storage GET ${response.status}`);
    const status = await response.json();
    return status.phase === 'ready' && status.read_only === false &&
      editor() && !editor().readOnly && save() && !save().disabled;
  };
  const bodyOnServer = async () => {
    const response = await fetch('/api/note?id=100', { cache: 'no-store' });
    assert(response.ok, `note GET ${response.status}`);
    return (await response.json()).note.body;
  };
  const checkDraft = () => {
    assert(window.__wk3Document === 'same-document', 'document replaced');
    assert(editor()?.value === draft, 'React draft lost');
    assert(document.querySelector('.tab.active.dirty'), 'React dirty marker lost');
    assert(save() && !save().disabled, 'Save must remain enabled');
  };
  const contents = async () => {
    await wait(() => document.querySelector('.note-toc a[href="#h-second-section"]'), 'Contents link absent');
    document.querySelector('.note-toc a[href="#h-second-section"]').click();
    await wait(() => location.hash === '#h-second-section', 'Contents anchor did not navigate');
  };
  const stages = {
    async clean() {
      await wait(() => document.querySelector('button[aria-label^="Display mode:"]'), 'note not loaded');
      window.__wk3Document = 'same-document';
      await contents();
      assert(window.__wk3Document === 'same-document', 'clean anchor replaced document');
    },
    async prepare() {
      const vaults = await fetch('/api/vaults', { cache: 'no-store' });
      assert(vaults.ok && (await vaults.json()).active?.path === window.__wk3ExpectedVault,
        'server is not using the isolated fixture vault');
      await wait(() => document.querySelector('button[aria-label^="Display mode:"]'), 'note not loaded');
      await mode('Split');
      await wait(() => editor() && !editor().readOnly, 'storage never enabled editing');
      await wait(() => editor()?.value === original, 'original body not adopted');
      window.__wk3Document = 'same-document';
      await mode('Edit');
      await wait(() => live()?.isContentEditable, 'live editor not writable');
      live().focus();
      const range = document.createRange();
      range.selectNodeContents(live());
      const selection = window.getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
      document.execCommand('insertText', false, draft);
      await wait(() => document.querySelector('.tab.active.dirty') && !save().disabled, 'React did not adopt input');
      // Read the raw draft in Split after unmounting the live editor.
      await mode('Preview');
      await mode('Split');
      checkDraft();
      history.replaceState(history.state, '', location.pathname);
      await mode('Preview');
      await contents();
      await mode('Split');
      checkDraft();
      assert(await bodyOnServer() === original, 'draft saved before requested');
    },
    async offline() {
      checkDraft();
      let failed = false;
      try { await bodyOnServer(); } catch (_) { failed = true; }
      assert(failed, 'server was not interrupted');
      save().click();
      await wait(() => document.querySelector('.editor-actions .error'), 'offline save error absent');
      checkDraft();
    },
    async recovered() {
      await wait(writable,
        'storage did not verify the retained draft for saving');
      checkDraft();
      assert(await bodyOnServer() === original, 'offline save unexpectedly persisted');
      type(finalBody);
      await wait(async () => await writable() && editor().value === finalBody, 'post-retry edit not accepted');
      save().click();
      await wait(() => save()?.disabled && !document.querySelector('.tab.active.dirty') &&
        document.querySelector('.editor-actions')?.textContent.includes('Saved.'), 'save did not finish cleanly');
      assert(await bodyOnServer() === finalBody, 'API body differs from full saved draft');
      await mode('Preview');
      await mode('Split');
      assert(editor()?.value === finalBody, 'saved React state differs');
    },
    async cancelled() { checkDraft(); },
  };
  window.__wk3Run = stage => {
    window.__wk3Result = null;
    stages[stage]().then(() => { window.__wk3Result = { ok: true, stage }; })
      .catch(error => { window.__wk3Result = { ok: false, stage, error: String(error) }; });
  };
})();
