# Shared schema and storage rules

[All flows](../../../SPEC.md) · [Schemas](../../schemaregistry/registry.go) · [Storage](../../infrastructure/storefs/storefs.go) · [Locks](../../infrastructure/storefs/lock.go)

- **SCH-001** The registry rejects invalid or unsupported schemas. Validation uses the stored JSON representation.
- **SCH-002** Append validates against the latest version and saves that version. A proposal uses its explicit version, otherwise the original version for the same type or the latest for a changed type. Invalid records never enter the journal or pending batch.

- **STO-003** Reject absolute paths and parent traversal in relative data paths. Each candidate state maps to a known directory.

- **LCK-001** Shared transactions can overlap. Resolution and compaction take exclusive access. An exclusive holder excludes other transactions across handles.
- **LCK-002** A transaction is valid only for its own directory during its callback. Every exit releases the lock. Only exclusive callbacks receive a write transaction.
