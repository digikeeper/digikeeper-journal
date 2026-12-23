# Append a record

[All flows](../../../../SPEC.md) · [append.go](append.go) · [Shared rules](../../core/SPEC.md)

- **REC-001** A new record gets an ID, revision 1, creation time, source and request ID. Its observation time determines its daily partition.
- **STO-001** An appended row remains readable after closing and reopening the store. Only one server may own a data directory at a time.
- **STO-002** Write JSONL before updating SQLite. If indexing fails after the write, return the saved record with HTTP 202. A fully indexed append returns 201.
