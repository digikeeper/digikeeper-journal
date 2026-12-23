# Search records

[All flows](../../../SPEC.md) · [search.go](search.go) · [Shared rules](../core/SPEC.md)

- **IDX-001** A file's index row combines timestamp bounds, types and facet values. Rebuilding replaces this summary and removes it for an empty partition.
- **QRY-001** Filter individual records by inclusive time bounds, any requested type and every requested facet key. Any requested value matches within a key.
- **QRY-002** Return newest records first. Apply the limit after filtering and sorting, defaulting to 100 and capping at 1,000.
- **QRY-003** Reject blank type filters and time ranges where the start follows the end.
