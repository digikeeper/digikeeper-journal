# Candidate Compaction Architecture

## Short description

This RFC adds a candidate-compaction layer on top of an append-only records store.
A candidate is a proposed canonical version of a record. It is stored outside the main journal until it is approved, resolved and compacted.
Resolution is partition-wide: all pending candidates in one partition are decided together and split into applied and denied.
Compaction materializes applied candidates into the journal partition by rewriting that partition.

This design is intentionally strict, small-scale, and file-based.

## Main entities

Record -- canonical row stored in journal/{partition}.
Candidate -- proposed canonical row for a record_id in a partition.
Candidate identity: partition, record_id, submitted_at, client_id
Candidate states: pending; applied; denied.

Possible directory layout:
- journal/{partition} — canonical materialized records
- candidates/pending/{partition} — unresolved candidates
- candidates/applied/{partition} — accepted candidates waiting for compaction
- candidates/denied/{partition} — rejected candidates
- candidates/audit/... — operational records and trace

## Main logic

### Submit
- validate candidate shape
- create candidates/pending/{partition} if needed
- append candidate to candidates/pending/{partition}
- if another pending candidate exists for the same record_id, still append and log duplicate
Limitations:
- submit is blocked during any resolve or compaction (this is a simplification of locking; see ARCHITECTURE.md § Locking)
- submit is allowed while candidates/applied/{partition} exists

### Resolve
- run for non-empty candidates/pending/{partition}
- resolves the whole pending partition at once
- every candidate becomes either applied or denied
- for one record_id, at most one candidate may be applied
- two approvals for one record reject the whole request and leave it pending
- the store writes each nonempty destination batch
- resolved candidates are removed from candidates/pending/{partition} atomically
Limitation:
- resolve is blocked if candidates/applied/{partition} already exists
- writing applied/denied and removing pending should be atomic or idempotent

### Compact
- read journal/{partition} in original order
- replace rows whose record_id matches an applied candidate
- if a candidate from candidates/applied/{partition} has no matching row, append it to the end
- replace journal partition
- delete candidates/applied/{partition} after successful compaction
Limitation:
- replacing and deleting candidates/applied/{partition} should be atomic or idempotent
Notes:
- denied/{partition} is independent from compaction

## Journal invariants

The journal is canonical. A candidate is a proposal against a specific revision.
Approving an edit queues it for compaction. Only a partition rewrite changes what readers see.

| Rule | Where to read it |
| --- | --- |
| Append starts a record at revision 1 with a distinct observation time and creation time. | [AppendRequest.NewRecord](../internal/domain/command/model/append.go) |
| Edits preserve identity, source, request ID, both timestamps and base revision. A pinned schema wins. Otherwise only a type change requests the latest version. | [SubmitRequest.Propose](../internal/domain/command/model/submit.go) and [Record.WithContent](../internal/domain/core/record.go) |
| Each pending candidate gets exactly one decision. A record can have many proposals and at most one approval. Response and destination order follow the pending file. | [ResolveRequest.Resolve](../internal/domain/command/model/resolve.go) |
| Matching revisions advance once. A missing legacy revision counts as 1. Both stale and future revisions leave the row unchanged and contribute zero to the audit count. | [Compact](../internal/domain/command/model/compact.go) |
| Existing rows keep their positions. Missing targets append in approval order. Replaying a batch produces the same rows and zero new applications. | [FuzzCompact](../internal/domain/command/model/invariants_test.go) |
| Cleanup consumes every processed approval ID, including revision mismatches. The audit counts only newly installed edits. | [Rewrite.Audit](../internal/domain/command/model/audit.go) and [the lifecycle test](../internal/domain/command/model/lifecycle_test.go) |

For example, if two reviewers propose changes to revision 4, approving both in one batch fails. Approving one and denying the other produces revision 5 at compaction. If cleanup fails, the same approval still targets revision 4. The retry leaves revision 5 untouched.

Repeated decisions for a candidate, even identical ones, return HTTP 422 before storage changes. Duplicate record IDs, conflicting applied rows, inconsistent target IDs and revision overflow stop a rewrite before replacement. Inspect the partition and applied file before retrying these storage errors.

### Changing a rule

Start with a counterexample in the [model tests](../internal/domain/command/model/invariants_test.go). Change the rule in the model and keep locking, clocks, persistence and logging in the services. The import allowlist in [golangci-lint](../.golangci.yml) checks this dependency boundary. Treat nested payload maps as read-only.

Run `just lint` and `just unit` for the regular checks. To explore more partitions run

```sh
just test ./internal/domain/command/model -fuzz=FuzzCompact -fuzztime=30s
```

## Failure rules

If resolve fails before atomic replacement completes, committed state must remain readable and consistent.

If compaction installs the new record successfully but fails to delete applied/{partition}, keep applied/{partition} and allow retry.
Re-running compaction on the same applied batch must be safe -> idempotent.

Locking and protocol restrictions

Per partition:
- submit and resolve do not overlap
- resolve and compaction do not overlap
- if applied/{partition} exists, resolve is blocked
- submit may continue while applied/{partition} exists

## Journal

journal/ is temporary trace audit
Useful event types:
- candidate_submitted
- candidate_duplicate_detected
- partition_resolved
- candidate_resolved
- partition_compacted
- recovery_cleanup

To log an action on a candidate, use its identity.
