# Compact a partition

[All flows](../../../../SPEC.md) · [compact.go](compact.go) · [Shared rules](../../core/SPEC.md)

- **CMP-001** Preserve existing row order and untouched rows. Replace matching IDs in place and append missing targets in approval order.
- **CMP-002** Install a replacement only when its base revision matches. Treat a missing legacy revision as 1. Each installed edit advances the revision once.
- **CMP-003** Replace the partition before clearing approvals. If cleanup fails, replaying the batch leaves the same records and counts zero new edits. The audit count excludes skipped revisions.
