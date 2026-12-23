package tests

import (
	"bytes"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/digikeeper/digikeeper-journal/internal/domain/core"
	"github.com/digikeeper/digikeeper-journal/internal/jsonx"
)

func TestPostThenGet(t *testing.T) {
	srv := setupTestServer(t)

	// act POST
	for _, postBody := range []string{
		`{"type":"note","ts":"2026-03-08T14:30:00Z","facets":{"topic":["fitness","health"]},"d":{"note":"running"}}`,
		`{"type":"note","ts":"2026-03-08T14:29:00Z","facets":{"topic":["health"]},"d":{"note":"pre-running"}}`,
	} {
		postResp := postJSON(t, srv.URL+"/v1/journal", postBody)
		defer closeResponseBody(t, postResp)
		require.Equal(t, http.StatusCreated, postResp.StatusCode)

		var postResult singleResponse
		require.NoError(t, jsonx.UnmarshalRead(postResp.Body, &postResult))
	}

	// act GET
	getResp := getURL(t, srv.URL+"/v1/journal?facet[topic]=fitness")
	defer closeResponseBody(t, getResp)

	require.Equal(t, http.StatusOK, getResp.StatusCode)
	assert.Equal(t, "application/vnd.api+json", getResp.Header.Get("Content-Type"))

	// assert
	var getResult listResponse
	require.NoError(t, jsonx.UnmarshalRead(getResp.Body, &getResult))

	assert.Equal(t, "records", getResult.Meta.Type)
	require.NotEmpty(t, getResult.Data)

	var found *resourceObject
	assert.Len(t, getResult.Data, 1)
	found = &getResult.Data[0]

	assert.Contains(t, found.Attributes.Facets["topic"], "fitness")
	assert.Equal(t, "running", found.Attributes.Data["note"])
	assert.Equal(t, "2026-03-08T14:30:00Z", found.Attributes.Timestamp)
}

// Verifies: REC-002, REV-004, CMP-002, CMP-003
func TestCandidateResolveAndCompactFlow(t *testing.T) {
	srv, dir, _ := openTestServer(t, t.TempDir())

	appendResp := postJSON(t, srv.URL+"/v1/journal",
		`{"type":"note","ts":"2026-03-08T10:00:00Z","facets":{"topic":["work"]},"d":{"note":"original"}}`)
	defer closeResponseBody(t, appendResp)
	require.Equal(t, http.StatusCreated, appendResp.StatusCode)
	var appended singleResponse
	require.NoError(t, jsonx.UnmarshalRead(appendResp.Body, &appended))

	submitBody := `{"rec_id":"` + appended.Data.ID + `","orig_ts":"2026-03-08T10:00:00Z","type":"note","facets":{"topic":["corrected"]},"d":{"note":"corrected text"}}`
	submitResp := postJSONWithHeaders(t, srv.URL+"/v1/candidates", submitBody, map[string]string{
		"X-Client-Id": "mobile",
	})
	defer closeResponseBody(t, submitResp)
	require.Equal(t, http.StatusCreated, submitResp.StatusCode)
	var submitted candidateResponse
	require.NoError(t, jsonx.UnmarshalRead(submitResp.Body, &submitted))
	assert.Equal(t, "candidates", submitted.Meta.Type)
	assert.NotEmpty(t, submitted.Data.ID)
	assert.Equal(t, appended.Data.ID, submitted.Data.Attributes.RecordID)
	assert.Equal(t, "corrected text", submitted.Data.Attributes.Record.Data["note"])

	batchResp := getURL(t, srv.URL+"/v1/candidates/pending?partition=2026-03-08")
	defer closeResponseBody(t, batchResp)
	require.Equal(t, http.StatusOK, batchResp.StatusCode)
	var batch candidateListResponse
	require.NoError(t, jsonx.UnmarshalRead(batchResp.Body, &batch))
	require.Len(t, batch.Data, 1)
	assert.Equal(t, submitted.Data.ID, batch.Data[0].ID)
	assert.Equal(t, appended.Data.ID, batch.Data[0].Attributes.RecordID)

	resolveBody := `{"partition":"2026-03-08","resolutions":[{"candidate_id":"` + batch.Data[0].ID + `","action":"apply","reason":"best correction"}]}`
	resolveResp := postJSONWithHeaders(t, srv.URL+"/v1/candidates/resolve", resolveBody, map[string]string{
		"X-Resolved-By": "tester",
	})
	defer closeResponseBody(t, resolveResp)
	require.Equal(t, http.StatusOK, resolveResp.StatusCode)
	var resolved candidateListResponse
	require.NoError(t, jsonx.UnmarshalRead(resolveResp.Body, &resolved))
	require.Len(t, resolved.Data, 1)
	assert.Equal(t, "apply", resolved.Data[0].Attributes.Action)
	assert.Equal(t, "tester", resolved.Data[0].Attributes.ResolvedBy)

	partition, err := core.ParsePartition("2026-03-08")
	require.NoError(t, err)
	path, err := dir.CandidatePath(core.CandidateApplied, partition)
	require.NoError(t, err)
	applied, err := os.ReadFile(path)
	require.NoError(t, err)
	compactResp := postJSON(t, srv.URL+"/v1/compaction", `{"partition":"2026-03-08"}`)
	defer closeResponseBody(t, compactResp)
	require.Equal(t, http.StatusOK, compactResp.StatusCode)

	queryResp := getURL(t, srv.URL+"/v1/journal?facet[topic]=corrected")
	defer closeResponseBody(t, queryResp)
	require.Equal(t, http.StatusOK, queryResp.StatusCode)
	var queried listResponse
	require.NoError(t, jsonx.UnmarshalRead(queryResp.Body, &queried))
	require.Len(t, queried.Data, 1)
	assert.Equal(t, appended.Data.ID, queried.Data[0].ID)
	assert.Equal(t, "corrected text", queried.Data[0].Attributes.Data["note"])
	assert.Equal(t, 2, queried.Data[0].Attributes.Meta.Revision)
	before, after := appended.Data.Attributes, queried.Data[0].Attributes
	assert.Equal(t, before.RequestID, after.RequestID)
	assert.Equal(t, before.CreatedAt, after.CreatedAt)
	assert.Equal(t, before.Timestamp, after.Timestamp)
	assert.Equal(t, before.Meta.Source, after.Meta.Source)

	// Recreate the state after a failed cleanup, then retry the same batch.
	require.NoError(t, os.WriteFile(path, applied, 0o600))
	compactAgainResp := postJSON(t, srv.URL+"/v1/compaction", `{"partition":"2026-03-08"}`)
	defer closeResponseBody(t, compactAgainResp)
	require.Equal(t, http.StatusOK, compactAgainResp.StatusCode)
	audit, err := os.ReadFile(dir.AuditPath(partition))
	require.NoError(t, err)
	var counts []int
	for line := range bytes.Lines(audit) {
		var event struct {
			Applied int `json:"applied_count"`
		}
		require.NoError(t, jsonx.Unmarshal(line, &event))
		counts = append(counts, event.Applied)
	}
	require.Equal(t, []int{1, 0}, counts)
}

// Verifies: REV-001, REV-002
func TestResolveCandidatesIncompleteResolution(t *testing.T) {
	srv := setupTestServer(t)
	recordID := appendTestRecord(t, srv)
	candidateA := submitTestCandidate(t, srv, recordID, "a", []string{"a"})
	_ = submitTestCandidate(t, srv, recordID, "b", []string{"b"})

	resolveBody := `{"partition":"2026-03-08","resolutions":[{"candidate_id":"` + candidateA + `","action":"deny"}]}`
	resp := postJSONWithHeaders(t, srv.URL+"/v1/candidates/resolve", resolveBody, map[string]string{
		"X-Resolved-By": "tester",
	})
	defer closeResponseBody(t, resp)
	assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

// Verifies: REV-003
func TestResolveCandidatesRejectsMultipleApplyForRecord(t *testing.T) {
	srv := setupTestServer(t)
	recordID := appendTestRecord(t, srv)
	candidateA := submitTestCandidate(t, srv, recordID, "a", []string{"a"})
	candidateB := submitTestCandidate(t, srv, recordID, "b", []string{"b"})

	resolveBody := `{"partition":"2026-03-08","resolutions":[{"candidate_id":"` + candidateA + `","action":"apply"},{"candidate_id":"` + candidateB + `","action":"apply"}]}`
	resp := postJSONWithHeaders(t, srv.URL+"/v1/candidates/resolve", resolveBody, map[string]string{
		"X-Resolved-By": "tester",
	})
	defer closeResponseBody(t, resp)
	assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

// Verifies: REV-002, REV-003
func TestInvalidDecisionsLeaveCandidatePending(t *testing.T) {
	srv := setupTestServer(t)
	id := submitTestCandidate(t, srv, appendTestRecord(t, srv), "edit", []string{"a"})
	resolve := func(items string) int {
		t.Helper()
		body := `{"partition":"2026-03-08","resolutions":[` + items + `]}`
		resp := postJSONWithHeaders(t, srv.URL+"/v1/candidates/resolve", body, map[string]string{"X-Resolved-By": "tester"})
		defer closeResponseBody(t, resp)
		return resp.StatusCode
	}
	apply := `{"candidate_id":"` + id + `","action":"apply"}`
	deny := `{"candidate_id":"` + id + `","action":"deny"}`
	require.Equal(t, http.StatusUnprocessableEntity, resolve(apply+","+deny))
	require.Equal(t, http.StatusUnprocessableEntity, resolve(apply+","+apply))
	require.Equal(t, http.StatusNotFound, resolve(`{"candidate_id":"unknown","action":"deny"}`))
	require.Equal(t, http.StatusUnprocessableEntity, resolve(`{"candidate_id":"`+id+`","action":"unknown"}`))
	require.Equal(t, http.StatusOK, resolve(deny))
}

// Verifies: REC-001, STO-001, STO-002
func TestAppendWithFailedIndexSurvivesReopen(t *testing.T) {
	path := t.TempDir()
	var saved singleResponse
	t.Run("append", func(t *testing.T) {
		srv, _, idx := openTestServer(t, path)
		require.NoError(t, idx.Close())
		resp := postJSON(t, srv.URL+"/v1/journal", `{"type":"note","ts":"2026-03-08T10:00:00Z","facets":{},"d":{"note":"saved"}}`)
		defer closeResponseBody(t, resp)
		require.Equal(t, http.StatusAccepted, resp.StatusCode)
		require.NoError(t, jsonx.UnmarshalRead(resp.Body, &saved))
		require.NotEmpty(t, saved.Data.ID)
	})
	if t.Failed() {
		return
	}
	_, dir, _ := openTestServer(t, path)
	p := core.PartitionFromTime(time.Date(2026, 3, 8, 0, 0, 0, 0, time.UTC))
	data, err := os.ReadFile(dir.JournalPath(p))
	require.NoError(t, err)
	var row core.Record
	require.NoError(t, jsonx.Unmarshal(data, &row))
	require.Equal(t, saved.Data.ID, row.ID)
	require.Equal(t, "saved", row.Data["note"])
}
