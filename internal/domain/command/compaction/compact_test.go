package compaction

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/digikeeper/digikeeper-journal/internal/domain/command/model"
	"github.com/digikeeper/digikeeper-journal/internal/domain/core"
)

func TestCompact_ReplacesAndAppendsMissingCandidates(t *testing.T) {
	t.Parallel()

	records := []core.Record{
		{ID: "record-a", Type: "note", Meta: core.RecordMeta{Revision: 1}},
		{ID: "record-b", Type: "note", Meta: core.RecordMeta{Revision: 1}},
	}
	applied := []model.Candidate{
		{
			RecordID: "record-b",
			Record:   core.Record{ID: "record-b", Type: "updated", Meta: core.RecordMeta{Revision: 1}},
		},
		{
			RecordID: "record-c",
			Record:   core.Record{ID: "record-c", Type: "added", Meta: core.RecordMeta{Revision: 1}},
		},
	}

	plan, err := model.Compact(records, applied)
	require.NoError(t, err)
	rewritten, count := plan.Records, plan.Applied

	require.Len(t, rewritten, 3)
	assert.Equal(t, 2, count)
	assert.Equal(t, core.Record{ID: "record-a", Type: "note", Meta: core.RecordMeta{Revision: 1}}, rewritten[0])
	assert.Equal(t, core.Record{ID: "record-b", Type: "updated", Meta: core.RecordMeta{Revision: 2}, Data: map[string]any{}, Facets: map[string][]string{}}, rewritten[1])
	assert.Equal(t, core.Record{ID: "record-c", Type: "added", Meta: core.RecordMeta{Revision: 2}}, rewritten[2])
}

func TestCompact_ReapplyIsIdempotent(t *testing.T) {
	t.Parallel()

	records := []core.Record{
		{ID: "record-a", Type: "note", Meta: core.RecordMeta{Revision: 1}},
		{ID: "record-b", Type: "updated", Meta: core.RecordMeta{Revision: 2}},
		{ID: "record-c", Type: "added", Meta: core.RecordMeta{Revision: 2}},
	}
	applied := []model.Candidate{
		{
			RecordID: "record-b",
			Record:   core.Record{ID: "record-b", Type: "updated", Meta: core.RecordMeta{Revision: 1}},
		},
		{
			RecordID: "record-c",
			Record:   core.Record{ID: "record-c", Type: "added", Meta: core.RecordMeta{Revision: 1}},
		},
	}

	plan, err := model.Compact(records, applied)
	require.NoError(t, err)
	assert.Zero(t, plan.Applied)
	assert.Equal(t, records, plan.Records)
	require.Len(t, plan.Skipped, 2)
	assert.Equal(t, 1, plan.Skipped[0].Expected)
	assert.Equal(t, 2, plan.Skipped[0].Current)
}
