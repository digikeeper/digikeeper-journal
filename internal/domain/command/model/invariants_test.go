package model_test

import (
	"math"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/digikeeper/digikeeper-journal/internal/domain/command/model"
	"github.com/digikeeper/digikeeper-journal/internal/domain/core"
	"github.com/digikeeper/digikeeper-journal/internal/domain/errs"
)

func TestResolutionIsAnOrderedPartition(t *testing.T) {
	pending := []model.Candidate{{ID: "a", RecordID: "x"}, {ID: "b", RecordID: "x"}, {ID: "c", RecordID: "y"}}
	original := slices.Clone(pending)
	at := time.Unix(42, 0).UTC()
	req := model.ResolveRequest{ResolvedBy: "owner", ClientID: "bot", Resolutions: []model.ResolveItem{
		{CandidateID: "c", Action: model.ApplyResolution},
		{CandidateID: "b", Action: model.DenyResolution, Reason: "duplicate"},
		{CandidateID: "a", Action: model.ApplyResolution},
	}}
	batch, err := req.Resolve(pending, at)
	require.NoError(t, err)
	require.Equal(t, original, pending)
	require.Len(t, batch.All, 3)
	for i, c := range batch.All {
		require.Equal(t, pending[i].ID, c.ID)
		require.Equal(t, req.Resolutions[2-i].Action, c.Action)
		require.Equal(t, req.Resolutions[2-i].Reason, c.Reason)
		require.Equal(t, at, c.ResolvedAt)
		require.Equal(t, "owner", c.ResolvedBy)
		require.Equal(t, "bot", c.ClientID)
	}
	require.Equal(t, []model.Candidate{batch.All[0], batch.All[2]}, batch.Applied)
	require.Equal(t, []model.Candidate{batch.All[1]}, batch.Denied)
}

func TestInvalidDecisionsNeverProduceAPartialBatch(t *testing.T) {
	pending := []model.Candidate{{ID: "a", RecordID: "x"}, {ID: "b", RecordID: "x"}}
	a := model.ResolveItem{CandidateID: "a", Action: model.ApplyResolution}
	b := model.ResolveItem{CandidateID: "b", Action: model.DenyResolution}
	for _, tc := range []struct {
		name  string
		items []model.ResolveItem
		want  error
	}{
		{"missing", []model.ResolveItem{a}, errs.ErrIncompleteResolution},
		{"repeated", []model.ResolveItem{a, b, b}, errs.ErrDuplicateResolution},
		{"unknown", []model.ResolveItem{a, {CandidateID: "z", Action: model.DenyResolution}}, errs.ErrCandidateNotPending},
		{"invalid", []model.ResolveItem{a, {CandidateID: "b", Action: "later"}}, errs.ErrUnknownAction},
		{"two approvals", []model.ResolveItem{a, {CandidateID: "b", Action: model.ApplyResolution}}, errs.ErrMultipleApply},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := model.ResolveRequest{Resolutions: tc.items}
			batch, err := req.Resolve(pending, time.Time{})
			require.ErrorIs(t, err, tc.want)
			require.Zero(t, batch)
		})
	}
}

// Generate a mixed partition. Each byte describes a row and its proposed edit.
// Expected contents are built in journal order, then approvals arrive in reverse.
func FuzzCompact(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 14, 255})
	f.Fuzz(func(t *testing.T, input []byte) {
		if len(input) > 128 {
			t.Skip()
		}
		var before, want, missing []core.Record
		var edits []model.Candidate
		changes := 0
		for i, b := range input {
			id := strconv.Itoa(i)
			row := core.Record{
				ID: id, RequestID: "original", Type: "note",
				Timestamp: time.Unix(int64(i), 0),
				Meta:      core.RecordMeta{Revision: int(b) / 6, Source: 7},
			}
			edit := row.WithContent("edit", 2, map[string][]string{}, map[string]any{"text": id})
			base := max(1, row.Meta.Revision)
			mode := b % 6
			if mode != 5 {
				before = append(before, row)
			}
			switch mode {
			case 0: // untouched
				want = append(want, row)
				continue
			case 1: // future revision
				edit.Meta.Revision = base + 1
				want = append(want, row)
			case 2: // stale whenever the row has a predecessor
				edit.Meta.Revision = max(1, base-1)
				if base == 1 {
					edit.Meta.Revision = 2
				}
				want = append(want, row)
			case 3, 4: // replacement cannot change provenance
				expected := edit
				expected.Meta.Revision = base + 1
				want = append(want, expected)
				edit.RequestID = "changed"
				edit.Meta.Source = 99
				edit.Timestamp = time.Time{}
				changes++
			case 5: // append missing rows in approval order
				expected := edit
				expected.Meta.Revision = base + 1
				missing = append(missing, expected)
				changes++
			}
			edits = append(edits, model.Candidate{ID: "edit-" + id, RecordID: id, Record: edit})
		}
		slices.Reverse(edits)
		slices.Reverse(missing)
		want = append(want, missing...)
		original := slices.Clone(before)
		approvals := slices.Clone(edits)
		first, err := model.Compact(before, edits)
		require.NoError(t, err)
		require.Equal(t, original, before)
		require.Equal(t, approvals, edits)
		require.Equal(t, want, first.Records)
		require.Equal(t, changes, first.Applied)
		require.Len(t, first.Skipped, len(edits)-changes)

		retry, err := model.Compact(first.Records, edits)
		require.NoError(t, err)
		require.Equal(t, want, retry.Records)
		require.Zero(t, retry.Applied)
	})
}

func TestUnsafeRewriteReturnsNoRecords(t *testing.T) {
	row := core.Record{ID: "a"}
	edit := model.Candidate{RecordID: "a", Record: row}
	other := model.Candidate{RecordID: "b", Record: row}
	overflow := model.Candidate{RecordID: "b", Record: core.Record{ID: "b", Meta: core.RecordMeta{Revision: math.MaxInt}}}
	for _, tc := range []struct {
		name  string
		rows  []core.Record
		edits []model.Candidate
	}{
		{"ambiguous target", []core.Record{row, row}, []model.Candidate{edit}},
		{"duplicate approval", []core.Record{row}, []model.Candidate{edit, edit}},
		{"identity mismatch", []core.Record{row}, []model.Candidate{edit, other}},
		{"revision overflow", []core.Record{row}, []model.Candidate{edit, overflow}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := model.Compact(tc.rows, tc.edits)
			require.Error(t, err)
			require.Zero(t, plan)
		})
	}
}
