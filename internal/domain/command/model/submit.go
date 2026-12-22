package model

import (
	"time"

	"github.com/digikeeper/digikeeper-journal/internal/domain/core"
)

type SubmitRequest struct {
	RecordID          string              `json:"rec_id"`
	OriginalTimestamp time.Time           `json:"orig_ts"`
	Type              string              `json:"type"`
	SchemaVersion     *int                `json:"schm_ver,omitempty"`
	Facets            map[string][]string `json:"facets"`
	Data              map[string]any      `json:"d"`
	ClientID          string              `json:"-"`
}

// NeedsLatest is true only for a type change without a pinned version.
func (req SubmitRequest) NeedsLatest(original core.Record) bool {
	return req.Type != "" && req.Type != original.Type && req.SchemaVersion == nil
}

// Propose binds the edit to the stored record and its base revision.
// Only a type change with no pinned version needs the supplied latest version.
func (req SubmitRequest) Propose(original core.Record, id string, at time.Time, latest int) Candidate {
	kind := req.Type
	if kind == "" {
		kind = original.Type
	}
	version := original.Meta.SchemaVersion
	switch {
	case req.SchemaVersion != nil:
		version = *req.SchemaVersion
	case req.NeedsLatest(original):
		version = latest
	}
	return Candidate{
		ID:                id,
		RecordID:          original.ID,
		Record:            original.WithContent(kind, version, req.Facets, req.Data),
		OriginalTimestamp: req.OriginalTimestamp,
		CreatedAt:         at,
	}
}
