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
- if another pending candidate exists for the same record_id, still append
Limitations:
- submit is blocked during any resolve or compaction (this is a simplification of locking; see ARCHITECTURE.md § Locking)
- submit is allowed while candidates/applied/{partition} exists

### Resolve
- run for non-empty candidates/pending/{partition}
- resolves the whole pending partition at once
- every candidate becomes either applied or denied
- for one record_id, at most one candidate may be applied
- conflicting approvals reject the entire batch
- write nonempty destinations before removing pending candidates
Limitation:
- resolve is blocked while the applied batch is nonempty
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

## Guarantees and recovery

See [review](../internal/domain/command/candidate/SPEC.md), [compaction](../internal/domain/command/compaction/SPEC.md) and [locking](../internal/domain/core/SPEC.md) for the rules. If cleanup
fails after a successful rewrite, retry the same applied batch. The revision
check prevents a second application. Index rebuilding and audit are best effort.

## Proposed audit events

Useful event types:
- candidate_submitted
- candidate_duplicate_detected
- partition_resolved
- candidate_resolved
- partition_compacted
- recovery_cleanup

To log an action on a candidate, use its identity.
