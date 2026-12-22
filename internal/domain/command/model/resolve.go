package model

import (
	"fmt"
	"slices"
	"time"

	"github.com/digikeeper/digikeeper-journal/internal/domain/core"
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
	all, applied, denied []Candidate
}

// Copies keep callers from reordering the batch or moving rows between outcomes.
// Payload maps remain read-only, as in Rewrite.
func (b ResolvedBatch) All() []Candidate     { return slices.Clone(b.all) }
func (b ResolvedBatch) Applied() []Candidate { return slices.Clone(b.applied) }
func (b ResolvedBatch) Denied() []Candidate  { return slices.Clone(b.denied) }
func (b ResolvedBatch) Empty() bool          { return len(b.all) == 0 }

func (b ResolvedBatch) Counts() (applied, denied int) { return len(b.applied), len(b.denied) }

// Resolve accepts exactly one decision per pending candidate and at most one
// approval per record. Invalid input yields no batch, even on the last decision.
func (req ResolveRequest) Resolve(pending []Candidate, at time.Time) (ResolvedBatch, error) {
	if len(req.Resolutions) == 0 {
		return ResolvedBatch{}, errs.ErrIncompleteResolution
	}
	type decision struct {
		item  ResolveItem
		state core.CandidateState
	}
	byID := make(map[string]decision, len(pending))
	for _, c := range pending {
		if _, exists := byID[c.ID]; exists {
			return ResolvedBatch{}, fmt.Errorf("duplicate pending candidate %s", c.ID)
		}
		byID[c.ID] = decision{}
	}
	for _, item := range req.Resolutions {
		state, valid := item.Action.EndState()
		if !valid {
			return ResolvedBatch{}, fmt.Errorf("candidate %s action %q: %w", item.CandidateID, item.Action, errs.ErrUnknownAction)
		}
		prior, ok := byID[item.CandidateID]
		if !ok {
			return ResolvedBatch{}, fmt.Errorf("candidate %s: %w", item.CandidateID, errs.ErrCandidateNotPending)
		}
		if prior.state != "" {
			return ResolvedBatch{}, fmt.Errorf("candidate %s: %w", item.CandidateID, errs.ErrDuplicateResolution)
		}
		byID[item.CandidateID] = decision{item, state}
	}

	batch := ResolvedBatch{all: make([]Candidate, 0, len(pending))}
	approved := make(map[string]bool)
	for _, c := range pending {
		d := byID[c.ID]
		if d.state == "" {
			return ResolvedBatch{}, fmt.Errorf("candidate %s: %w", c.ID, errs.ErrIncompleteResolution)
		}
		c.Action, c.Reason = d.item.Action, d.item.Reason
		c.ResolvedAt, c.ResolvedBy, c.ClientID = at, req.ResolvedBy, req.ClientID
		switch d.state {
		case core.CandidateApplied:
			if approved[c.RecordID] {
				return ResolvedBatch{}, fmt.Errorf("record %s: %w", c.RecordID, errs.ErrMultipleApply)
			}
			approved[c.RecordID] = true
			batch.applied = append(batch.applied, c)
		case core.CandidateDenied:
			batch.denied = append(batch.denied, c)
		}
		batch.all = append(batch.all, c)
	}
	return batch, nil
}
