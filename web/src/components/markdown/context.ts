import { createContext } from "react";
import type { NoteID, NoteInclude, NoteTasks } from "../../types";

// Kind ("note"/"journal") of the note being rendered, so relative "assets/<file>" references resolve to
// the right per-kind assets directory on the server. Defaults to "note".
export const NoteKindContext = createContext<string>("note");

// Vault of the note being rendered (its registry name; "" for the vault the workspace was launched
// in). Everything a body refers to — its "assets/<file>" attachments, its [[links]], the notes its
// ![[includes]] and ```track-query blocks name, its ```viewspec data sources — lives in that same
// vault, and two vaults can hold different files under identical names. Without this the whole
// rendered body would silently resolve against the launch vault.
export const NoteVaultContext = createContext<string>("");

// Stateful external embeds belong to this document tree, including the host of an included note.
export const NoteIdentityContext = createContext<string>("");

// Resolved ![[...]] includes of the note being rendered (ADR 0031), indexed by the placeholder
// tokens spliceIncludeTokens left in the markdown. Module-level markdownComponents cannot close
// over per-render data, so the embed component reads them from here.
export const IncludesContext = createContext<NoteInclude[]>([]);

// The board shows the task list captured at export time.
export const TaskBoardContext = createContext<NoteTasks | undefined>(undefined);

// Raw markdown source of the note being rendered, for blocks that reflect over the whole note (an
// empty ```mindmap fence maps the note's heading tree). Same reason as IncludesContext: module-level
// markdownComponents cannot close over per-render data.
export const MarkdownSourceContext = createContext<string>("");
