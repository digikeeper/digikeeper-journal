package model

import (
	"fmt"
	"math"
	"slices"

	"github.com/digikeeper/digikeeper-journal/internal/domain/core"
)

// Rewrite describes the next partition and the decisions behind its audit count.
type Rewrite struct {
	Records []core.Record
	// ConsumedIDs includes revision mismatches so retries drain stale approvals.
	ConsumedIDs []string
	Applied     int
	Skipped     []RevisionMismatch
}

type RevisionMismatch struct {
	CandidateID, RecordID string
	Expected, Current     int
}

// Compact preserves row order and appends missing records in approval order.
// A retry sees the advanced revisions and makes no further changes.
// The returned slice owns its rows. Nested maps are shared and must stay read-only.
func Compact(records []core.Record, applied []Candidate) (Rewrite, error) {
	positions := make(map[string]int, len(records))
	for i, r := range records {
		if _, exists := positions[r.ID]; exists {
			return Rewrite{}, fmt.Errorf("duplicate journal record %s", r.ID)
		}
		positions[r.ID] = i
	}

	out := Rewrite{Records: slices.Clone(records)}
	seen := make(map[string]bool, len(applied))
	for _, c := range applied {
		if c.RecordID != c.Record.ID || c.RecordID == "" {
			return Rewrite{}, fmt.Errorf("candidate %s has inconsistent record identity", c.ID)
		}
		if seen[c.RecordID] {
			return Rewrite{}, fmt.Errorf("multiple applied candidates for record %s", c.RecordID)
		}
		seen[c.RecordID] = true
		out.ConsumedIDs = append(out.ConsumedIDs, c.ID)

		i, exists := positions[c.RecordID]
		next := c.Record
		if exists {
			current := records[i]
			if current.Revision() != next.Revision() {
				out.Skipped = append(out.Skipped, RevisionMismatch{
					CandidateID: c.ID, RecordID: c.RecordID,
					Expected: next.Revision(), Current: current.Revision(),
				})
				continue
			}
			next = current.WithContent(next.Type, next.Meta.SchemaVersion, next.Facets, next.Data)
		}
		if next.Revision() == math.MaxInt {
			return Rewrite{}, fmt.Errorf("revision exhausted for record %s", c.RecordID)
		}
		next.Meta.Revision = next.Revision() + 1
		if exists {
			out.Records[i] = next
		} else {
			out.Records = append(out.Records, next)
		}
		out.Applied++
	}
	return out, nil
}
