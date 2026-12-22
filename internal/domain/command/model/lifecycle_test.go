package model_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/digikeeper/digikeeper-journal/internal/domain/command/model"
	"github.com/digikeeper/digikeeper-journal/internal/domain/core"
)

func TestEditSchemaSelection(t *testing.T) {
	original := core.Record{Type: "note", Meta: core.RecordMeta{SchemaVersion: 3}}
	pinned := 2
	for _, tc := range []struct {
		name        string
		kind        string
		pin         *int
		lookup      bool
		wantKind    string
		wantVersion int
	}{
		{"implicit type", "", nil, false, "note", 3},
		{"same type", "note", nil, false, "note", 3},
		{"pinned edit", "note", &pinned, false, "note", 2},
		{"type change", "health", nil, true, "health", 7},
		{"pinned type change", "health", &pinned, false, "health", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := model.SubmitRequest{Type: tc.kind, SchemaVersion: tc.pin}
			require.Equal(t, tc.lookup, req.NeedsLatest(original))
			edit := req.Propose(original, "edit", time.Time{}, 7)
			require.Equal(t, tc.wantKind, edit.Record.Type)
			require.Equal(t, tc.wantVersion, edit.Record.Meta.SchemaVersion)
		})
	}
}

func TestApprovedEditChangesHistoryOnce(t *testing.T) {
	at := time.Unix(100, 0).UTC()
	observed := at.Add(-time.Hour)
	partition := core.PartitionFromTime(observed)
	add := model.AppendRequest{Type: "note", Timestamp: observed, Data: map[string]any{"text": "draft"}}
	row := add.NewRecord("row", "request", at, 42, 3)
	require.Equal(t, 1, row.Meta.Revision)
	require.Equal(t, 42, row.Meta.Source)
	require.Equal(t, observed, row.Timestamp)
	require.Equal(t, at, row.CreatedAt)
	require.Equal(t, "request", row.RequestID)
	require.NotNil(t, row.Facets)

	edit := model.SubmitRequest{RecordID: row.ID, OriginalTimestamp: observed, Data: map[string]any{"text": "final"}}
	candidate := edit.Propose(row, "edit", at.Add(time.Minute), 0)
	require.Equal(t, row.ID, candidate.RecordID)
	require.Equal(t, row.Meta, candidate.Record.Meta)
	require.False(t, candidate.IsResolved())

	decision := model.ResolveRequest{Resolutions: []model.ResolveItem{{CandidateID: "edit", Action: model.ApplyResolution}}}
	batch, err := decision.Resolve([]model.Candidate{candidate}, at.Add(2*time.Minute))
	require.NoError(t, err)
	first, err := model.Compact([]core.Record{row}, batch.Applied())
	require.NoError(t, err)
	expected := row
	expected.Data = edit.Data
	expected.Meta.Revision = 2
	require.Equal(t, []core.Record{expected}, first.Records)
	require.Equal(t, []string{"edit"}, first.ConsumedIDs)
	require.Equal(t, 1, first.Audit(partition, at).AppliedCount)

	// Replacement succeeded, but cleanup failed. Storage returns the same approval.
	retry, err := model.Compact(first.Records, batch.Applied())
	require.NoError(t, err)
	require.Equal(t, first.Records, retry.Records)
	require.Equal(t, first.ConsumedIDs, retry.ConsumedIDs)
	require.Equal(t, 0, retry.Audit(partition, at).AppliedCount)
}
