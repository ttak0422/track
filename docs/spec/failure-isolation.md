# Failure isolation and continued use

Track separates prerequisites from optional work. A recoverable failure must not discard verified
content or stop independent requests. Degraded operation is explicit; it is not a successful empty
read, a confirmed deletion, or permission to write uncertain data.

| Phase | Required dependency | Recoverable boundary and continuing behavior |
| --- | --- | --- |
| Configuration | Valid machine/vault configuration and a trustworthy root | Invalid configuration is an actionable failure, never default writable settings. A malformed/unreadable individual title sidecar is skipped with diagnostics, including on first startup. |
| Identity | A verified namespace for explicit-ID resolution and title-changing mutations | Startup/read availability does not certify unknown titles. Explicit target ambiguity checks and creation/rename preflights stay strict. |
| Index initialization/refresh | A usable database | Readable files publish together with links and partial state. Failed files and uncertain missing entries retain existing cache data. Empty-cache reads report partial results without claiming cached data exists. |
| Individual note | Verified body and identity | Failed lookups of related notes must not cause an editor to save unverified data. |
| Preview preparation | Safe Markdown rendering | A legacy code or query fence stays visible as text. A failed chart keeps its error local to the chart. |
| Graph/math/chart | The corresponding optional renderer | Local boundaries and handled loader promises preserve sibling content and navigation. Retry is explicit; rejected shared loaders are not permanent session failures. |
| Browser startup | The application bundle for interactive features | Failed preparation promises are handled independently. A boot-chunk failure preserves first-paint content and offers a reload action rather than an unhandled blank page. |
| Web snapshot | A verified local build | On a failed rebuild, discard the incomplete output. A browser request cannot modify the vault. |

## State, diagnostics and retry

`read_state` identifies partial results, cached entries and the last verification attempt. A check
timestamp is not a fresh complete snapshot. Missing sidecars that were previously indexed cannot
be offered as blank editable metadata. Read-triggered scans never confirm deletions; explicit
`reindex --prune-missing` validates its scanned baseline and expected directories before pruning.

Unchanged file failures retry at most once per 30 seconds during normal refresh, while observed
changes trigger an immediate attempt. Explicit reindex retries now. Reading a page does not set a shared reading timestamp.

File warnings retain at most 1,024 diagnostic identities and emit at most 128 warnings per minute,
with a suppression summary for larger bursts. Client optional-feature diagnostics retain at most
128 distinct identities. Repeated failures remain visible locally without repeated intrusive
notifications; logs retain the diagnostic cause.

## Deliberate limits

Nonblocking admission rejects pipes/devices and malformed text before parsing. It does not promise
that every regular-file filesystem operation, cloud-provider request, or initialization lock can
be cancelled by a context or deadline. Hard containment of those operations needs an owned worker
boundary and a separate design; cancelling an uncertain mutation must never lead to automatic
repetition. File enumeration is not an atomic snapshot against arbitrary external writers.

Report configuration, root and database failures even if earlier content is still visible.
An optional renderer failure is local to that feature.
