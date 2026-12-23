package model

import (
	"time"

	"github.com/digikeeper/digikeeper-journal/internal/domain/core"
)

type Candidate struct {
	ID                string              `json:"id"`
	RecordID          string              `json:"rec_id"`
	OriginalTimestamp time.Time           `json:"original_ts"`
	Record            core.Record         `json:"record"`
	CreatedAt         time.Time           `json:"created_at"`
	Action            CandidateResolution `json:"action,omitempty"`
	ResolvedBy        string              `json:"resolved_by,omitempty"`
	ResolvedAt        time.Time           `json:"resolved_at,omitzero"`
	Reason            string              `json:"reason,omitempty"`
	ClientID          string              `json:"client_id,omitempty"`
}

func (c *Candidate) IsResolved() bool {
	return c.Action.IsValid()
}

// CandidateAuditEvent records a completed compaction for the audit trail.
type CandidateAuditEvent struct {
	Partition    core.Partition `json:"partition"`
	AppliedCount int            `json:"applied_count"`
	CompletedAt  time.Time      `json:"completed_at"`
}
