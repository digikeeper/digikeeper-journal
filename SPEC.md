# Journal invariants

JSONL holds the canonical records. SQLite helps locate partitions. An approved edit changes the journal only when compaction installs it.

- [Append a record](internal/domain/command/append/SPEC.md)
- [Propose and resolve edits](internal/domain/command/candidate/SPEC.md)
- [Compact a partition](internal/domain/command/compaction/SPEC.md)
- [Search records](internal/domain/query/SPEC.md)
- [Shared schema and storage rules](internal/domain/core/SPEC.md)

## Scope and maintenance

Reopen covers a normal close. Append does not sync each write. Power loss, crash-atomic moves across multiple files and immediate index repair are outside these guarantees. A failed rebuild can leave search stale.

Define each rule once in the owning package’s `SPEC.md` and link the file above. Keep IDs stable across moves. Search an ID with `git grep CMP-003` to find its definition and evidence. Put `// Enforces: CMP-003` on an implementing function and `// Verifies: CMP-003` on a test or fuzz target. Use `// Assumes: CMP-003` for a caller relying on it. Separate multiple IDs with commas.

Run `just lint` for traceability and import boundaries, then `just unit` for behavior. CI runs both. References establish coverage links, not proof.

The [linter configuration](.golangci.yml) restricts model imports, keeps HTTP and concrete stores out of domain services except for the storefs transaction package, and lets storage import command and query models without depending on services. A lint suppression must name its check and explain why.
