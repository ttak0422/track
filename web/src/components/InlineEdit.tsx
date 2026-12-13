import { useState } from "react";
import { literalSpan } from "./passage";
import { useSaveNoteMutation } from "../queries";

export interface Replacement {
  start: number;
  end: number;
  body: string;
  etag: string;
  left: number;
  top: number;
}
export function replacement(range: Range, body: string, etag: string): Replacement | null {
  const span = literalSpan(range, body);
  if (!span) return null;
  const rect = range.getBoundingClientRect();
  return {
    ...span,
    body,
    etag,
    left: Math.max(8, Math.min(rect.left, innerWidth - 360)),
    top: Math.max(8, Math.min(rect.top, innerHeight - 180)),
  };
}
export function InlineEdit({ id, target, close }: { id: string; target: Replacement; close: () => void }) {
  const save = useSaveNoteMutation(id);
  const [text, setText] = useState(target.body.slice(target.start, target.end));
  return (
    <div
      role="dialog"
      className="inline-replacement"
      style={{ left: target.left, top: target.top }}
      onKeyDown={(e) => e.stopPropagation()}
    >
      <textarea
        autoFocus
        onFocus={(e) => e.target.select()}
        aria-label="Edit selected text"
        value={text}
        onChange={(e) => setText(e.target.value)}
      />
      {save.isError && <p role="alert">{save.error.message}</p>}
      <button
        type="button"
        disabled={save.isPending}
        onClick={() =>
          save.mutate(
            {
              etag: target.etag,
              body: target.body.slice(0, target.start) + text + target.body.slice(target.end),
            },
            { onSuccess: close },
          )
        }
      >
        Save text
      </button>
      <button type="button" disabled={save.isPending} onClick={close}>
        Cancel
      </button>
    </div>
  );
}
