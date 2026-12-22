package core

import "time"

type RecordMeta struct {
	SchemaVersion int `json:"schm_ver"`
	Revision      int `json:"rev"`
	Source        int `json:"src"`
}

type Record struct {
	ID        string              `json:"id"`
	RequestID string              `json:"request_id"`
	CreatedAt time.Time           `json:"created_at"`
	Meta      RecordMeta          `json:"m"`
	Timestamp time.Time           `json:"ts"`
	Type      string              `json:"type"`
	Facets    map[string][]string `json:"facets"`
	Data      map[string]any      `json:"d"`
}

// InitialRevision is also the logical revision of legacy rows without a revision.
const InitialRevision = 1

func (r Record) Revision() int { return max(InitialRevision, r.Meta.Revision) }

// WithContent changes only editable fields. Identity, provenance, timestamps
// and the base revision travel with the original record until compaction.
func (r Record) WithContent(kind string, version int, facets map[string][]string, data map[string]any) Record {
	r.Type, r.Meta.SchemaVersion = kind, version
	if facets == nil {
		facets = map[string][]string{}
	}
	if data == nil {
		data = map[string]any{}
	}
	r.Facets, r.Data = facets, data
	return r
}
