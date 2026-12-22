package model

import (
	"time"

	"github.com/digikeeper/digikeeper-journal/internal/domain/core"
)

// CandidateAuditEvent records a completed compaction for the audit trail.
type CandidateAuditEvent struct {
	Partition    core.Partition `json:"partition"`
	AppliedCount int            `json:"applied_count"`
	CompletedAt  time.Time      `json:"completed_at"`
}

// Audit counts only rows changed by this rewrite, even after a cleanup retry.
func (r Rewrite) Audit(p core.Partition, at time.Time) CandidateAuditEvent {
	return CandidateAuditEvent{Partition: p, AppliedCount: r.Applied, CompletedAt: at}
}
