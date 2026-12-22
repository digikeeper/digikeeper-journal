package model

import (
	"fmt"
	"time"

	"github.com/digikeeper/digikeeper-journal/internal/domain/errs"
)

type ResolveRequest struct {
	Resolutions []ResolveItem `json:"resolutions"`
	ResolvedBy  string        `json:"-"`
	ClientID    string        `json:"-"`
}

type ResolveItem struct {
	CandidateID string              `json:"candidate_id"`
	Action      CandidateResolution `json:"action"`
	Reason      string              `json:"reason,omitempty"`
}

// ResolvedBatch preserves pending order in both the response and each destination.
type ResolvedBatch struct {
	All, Applied, Denied []Candidate
}

// Resolve accepts exactly one decision per pending candidate and at most one
// approval per record. Invalid input yields no batch, even on the last decision.
func (req ResolveRequest) Resolve(pending []Candidate, at time.Time) (ResolvedBatch, error) {
	byID := make(map[string]ResolveItem, len(pending))
	for _, c := range pending {
		if _, exists := byID[c.ID]; exists {
			return ResolvedBatch{}, fmt.Errorf("duplicate pending candidate %s", c.ID)
		}
		byID[c.ID] = ResolveItem{}
	}
	for _, item := range req.Resolutions {
		if !item.Action.IsValid() {
			return ResolvedBatch{}, fmt.Errorf("candidate %s action %q: %w", item.CandidateID, item.Action, errs.ErrUnknownAction)
		}
		prior, ok := byID[item.CandidateID]
		if !ok {
			return ResolvedBatch{}, fmt.Errorf("candidate %s: %w", item.CandidateID, errs.ErrCandidateNotPending)
		}
		if prior.Action != "" {
			return ResolvedBatch{}, fmt.Errorf("candidate %s: %w", item.CandidateID, errs.ErrDuplicateResolution)
		}
		byID[item.CandidateID] = item
	}

	batch := ResolvedBatch{All: make([]Candidate, 0, len(pending))}
	approved := make(map[string]bool)
	for _, c := range pending {
		item := byID[c.ID]
		if item.Action == "" {
			return ResolvedBatch{}, fmt.Errorf("candidate %s: %w", c.ID, errs.ErrIncompleteResolution)
		}
		c.Action, c.Reason = item.Action, item.Reason
		c.ResolvedAt, c.ResolvedBy, c.ClientID = at, req.ResolvedBy, req.ClientID
		switch c.Action {
		case ApplyResolution:
			if approved[c.RecordID] {
				return ResolvedBatch{}, fmt.Errorf("record %s: %w", c.RecordID, errs.ErrMultipleApply)
			}
			approved[c.RecordID] = true
			batch.Applied = append(batch.Applied, c)
		case DenyResolution:
			batch.Denied = append(batch.Denied, c)
		}
		batch.All = append(batch.All, c)
	}
	return batch, nil
}
