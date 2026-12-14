import type { EditorView } from "@codemirror/view";
import { useLayoutEffect, useRef, type RefObject } from "react";

export const unsavedChangesMessage = "保存していない変更は失われます。移動しますか？";

declare global {
  interface Window {
    // Read-only editor state. This is deliberately not a native message/command bridge.
    // Absence means an unrecognised page, for which the shell stays conservative.
    __trackNativeEditorState?: () => boolean;
    __trackNativeWorkspaceState?: () => boolean | null;
  }
}

interface EditorState {
  body: string;
  liveEditor?: RefObject<EditorView | null>;
  textarea: RefObject<HTMLTextAreaElement | null>;
  savedBody: () => string;
  pending: boolean;
  auxiliaryDirty?: boolean;
  isDeleted: () => boolean;
}

export function useNativeEditorState(state: EditorState): void {
  const current = useRef({ ...state, baseline: state.savedBody() });
  useLayoutEffect(() => { current.current = { ...state, baseline: state.savedBody() }; });
  useLayoutEffect(() => {
    const activeInput = () => current.current.liveEditor?.current?.contentDOM ?? current.current.textarea.current;
    let composing: EventTarget | null = null;
    const start = (event: Event) => {
      if (event.target === activeInput()) composing = event.target;
    };
    const end = (event: Event) => {
      if (event.target === composing) composing = null;
    };
    const read = () => {
      const editor = current.current;
      if (editor.isDeleted()) return false;
      // Inspect the active editor as well as React state: marked IME text and the final input
      // event can precede React's commit. Pair the baseline with that commit: adopting another
      // note updates its saved ref before React has committed the corresponding buffer.
      return (composing !== null && composing === activeInput()) || editor.pending || editor.auxiliaryDirty === true ||
        (editor.liveEditor?.current?.state.sliceDoc() ?? editor.textarea.current?.value ?? editor.body) !== editor.baseline;
    };
    window.__trackNativeEditorState = read;
    document.addEventListener("compositionstart", start, true);
    document.addEventListener("compositionend", end, true);
    return () => {
      document.removeEventListener("compositionstart", start, true);
      document.removeEventListener("compositionend", end, true);
      if (window.__trackNativeEditorState === read) delete window.__trackNativeEditorState;
    };
  }, []);
}

// The shell is also present with zero tabs. An absent editor on these routes has no note draft;
// unrecognised tools retain the native shell's conservative confirmation.
export function useNativeWorkspaceState(path: string): void {
  const currentPath = useRef(path);
  useLayoutEffect(() => { currentPath.current = path; });
  useLayoutEffect(() => {
    const read = () => {
      if (window.__trackNativeEditorState) return window.__trackNativeEditorState();
      return /^(?:\/|\/empty|\/graph|\/calendar|\/tasks|\/notes\/[^/]+|\/day\/[^/]+|\/tags\/.+)$/.test(currentPath.current)
        ? false : null;
    };
    window.__trackNativeWorkspaceState = read;
    return () => {
      if (window.__trackNativeWorkspaceState === read) delete window.__trackNativeWorkspaceState;
    };
  }, []);
}
