# Propose and resolve edits

[All flows](../../../../SPEC.md) · [submit.go](submit.go) · [resolve.go](resolve.go) · [Shared rules](../../core/SPEC.md)

- **REC-002** An edit preserves the record ID, request ID, source, creation time and observation time. The proposal copies the base revision.
- **REV-001** Proposals must target an existing record in the selected partition. Multiple proposals for one record may coexist.
- **REV-002** Resolve decides the entire pending partition. Each pending ID must occur exactly once with an apply or deny decision. Unknown IDs and invalid decisions leave the batch pending.
- **REV-003** At most one proposal per record may be approved in a batch. Denying all is valid.
- **REV-004** Pending, applied and denied candidates have distinct destinations. Only applied candidates reach compaction. A nonempty applied batch blocks another resolution.
