package model

import (
	"time"

	"github.com/digikeeper/digikeeper-journal/internal/domain/core"
)

type AppendRequest struct {
	Type      string              `json:"type"`
	Timestamp time.Time           `json:"ts"`
	Facets    map[string][]string `json:"facets"`
	Data      map[string]any      `json:"d"`
	ClientID  string              `json:"-"`
}

// NewRecord starts a new history. The caller supplies the generated identity,
// clock reading and registry lookups. The initial revision belongs to the model.
func (req AppendRequest) NewRecord(id, requestID string, at time.Time, source, version int) core.Record {
	return core.Record{
		ID:        id,
		RequestID: requestID,
		CreatedAt: at,
		Timestamp: req.Timestamp,
		Meta:      core.RecordMeta{Revision: core.InitialRevision, Source: source},
	}.WithContent(req.Type, version, req.Facets, req.Data)
}
