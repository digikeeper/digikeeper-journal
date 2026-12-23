# Journal invariants

JSONL holds the canonical records. SQLite helps locate partitions. An approved edit changes the journal only when compaction installs it.

## Records and schemas

- **REC-001** A new record gets an ID, revision 1, creation time, source and request ID. Its observation time determines its daily partition.
- **REC-002** An edit preserves the record ID, request ID, source, creation time and observation time. The proposal copies the base revision.
- **SCH-001** The registry rejects invalid or unsupported schemas. Validation uses the stored JSON representation.
- **SCH-002** Append validates against the latest version and saves that version. A proposal uses its explicit version, otherwise the original version for the same type or the latest for a changed type. Invalid records never enter the journal or pending batch.

## Candidate review

- **REV-001** Proposals must target an existing record in the selected partition. Multiple proposals for one record may coexist.
- **REV-002** Resolve decides the entire pending partition. Each pending ID must occur exactly once with an apply or deny decision. Unknown IDs and invalid decisions leave the batch pending.
- **REV-003** At most one proposal per record may be approved in a batch. Denying all is valid.
- **REV-004** Pending, applied and denied candidates have distinct destinations. Only applied candidates reach compaction. A nonempty applied batch blocks another resolution.

## Compaction

- **CMP-001** Preserve existing row order and untouched rows. Replace matching IDs in place and append missing targets in approval order.
- **CMP-002** Install a replacement only when its base revision matches. Treat a missing legacy revision as 1. Each installed edit advances the revision once.
- **CMP-003** Replace the partition before clearing approvals. If cleanup fails, replaying the batch leaves the same records and counts zero new edits. The audit count excludes skipped revisions.

## Storage and concurrency

- **STO-001** An appended row remains readable after closing and reopening the store. Only one server may own a data directory at a time.
- **STO-002** Write JSONL before updating SQLite. If indexing fails after the write, return the saved record with HTTP 202. A fully indexed append returns 201.
- **STO-003** Reject absolute paths and parent traversal in relative data paths. Each candidate state maps to a known directory.
- **LCK-001** Shared transactions can overlap. Resolution and compaction take exclusive access. An exclusive holder excludes other transactions across handles.
- **LCK-002** A transaction is valid only for its own directory during its callback. Every exit releases the lock. Only exclusive callbacks receive a write transaction.

## Search

- **IDX-001** A file's index row combines timestamp bounds, types and facet values. Rebuilding replaces this summary and removes it for an empty partition.
- **QRY-001** Filter individual records by inclusive time bounds, any requested type and every requested facet key. Any requested value matches within a key.
- **QRY-002** Return newest records first. Apply the limit after filtering and sorting, defaulting to 100 and capping at 1,000.
- **QRY-003** Reject blank type filters and time ranges where the start follows the end.

## Scope and maintenance

Reopen covers a normal close. Append does not sync each write. Power loss, crash-atomic moves across multiple files and immediate index repair are outside these guarantees. A failed rebuild can leave search stale.

Keep IDs stable. Search an ID with `git grep CMP-003` to find its definition and evidence. Put `// Enforces: CMP-003` on an implementing function and `// Verifies: CMP-003` on a test or fuzz target. Use `// Assumes: CMP-003` for a caller relying on it. Separate multiple IDs with commas.

Run `just lint` for traceability and import boundaries, then `just unit` for behavior. CI runs both. References establish coverage links, not proof.

The [linter configuration](.golangci.yml) restricts model imports, keeps HTTP and concrete stores out of domain services except for the storefs transaction package, and lets storage import command and query models without depending on services. A lint suppression must name its check and explain why.
