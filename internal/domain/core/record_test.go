package core

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRecordMeta_UsesCanonicalFieldNames(t *testing.T) {
	t.Parallel()

	meta := RecordMeta{SchemaVersion: 1, Revision: 2, Source: 3}
	data, err := json.Marshal(meta)
	require.NoError(t, err)

	var stored map[string]any
	require.NoError(t, json.Unmarshal(data, &stored))
	assert.Equal(t, float64(1), stored["schm_ver"])
	assert.Equal(t, float64(2), stored["rev"])
	assert.Equal(t, float64(3), stored["src"])
	assert.NotContains(t, stored, "v")
	assert.NotContains(t, stored, "schema_version")
	assert.NotContains(t, stored, "s")
}

func TestWithContentPreservesTheEnvelope(t *testing.T) {
	before := Record{
		ID: "record", RequestID: "request", Meta: RecordMeta{Revision: 4, Source: 7, SchemaVersion: 1},
		CreatedAt: time.Unix(100, 0), Timestamp: time.Unix(10, 0),
		Type: "note", Data: map[string]any{"text": "old"}, Facets: map[string][]string{"kind": {"old"}},
	}
	want := before
	want.Type = "updated"
	want.Meta.SchemaVersion = 2
	want.Facets = map[string][]string{}
	want.Data = map[string]any{}
	require.Equal(t, want, before.WithContent("updated", 2, nil, nil))
	require.Equal(t, "old", before.Data["text"])
	require.Equal(t, []string{"old"}, before.Facets["kind"])
}
