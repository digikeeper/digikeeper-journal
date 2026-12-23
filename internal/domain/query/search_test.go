package query

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/digikeeper/digikeeper-journal/internal/domain/core"
	"github.com/digikeeper/digikeeper-journal/internal/domain/query/model"
)

// Verifies: QRY-001, QRY-002
func TestSearchFiltersBeforeLimiting(t *testing.T) {
	from, to := time.Unix(1, 0), time.Unix(2, 0)
	row := func(at time.Time, kind, tag, area string) core.Record {
		return core.Record{Timestamp: at, Type: kind, Facets: map[string][]string{"tag": {tag}, "area": {area}}}
	}
	first, last := row(from, "note", "run", "work"), row(to, "log", "walk", "work")
	records := []core.Record{
		first, row(to, "other", "run", "work"), row(to, "note", "run", "home"),
		row(to, "note", "swim", "work"), row(to.Add(time.Second), "log", "walk", "work"),
		row(from.Add(-time.Second), "note", "run", "work"), last,
	}
	p := model.SearchParams{From: from, To: to, Types: []string{"note", "log"}, Facets: map[string][]string{"tag": {"run", "walk"}, "area": {"work"}}}
	require.Equal(t, []core.Record{last, first}, filterRecords(records, p))
	p.Limit = 1
	require.Equal(t, []core.Record{last}, filterRecords(records, p))
	many := make([]core.Record, 1001)
	require.Len(t, filterRecords(many, model.SearchParams{}), 100)
	require.Len(t, filterRecords(many, model.SearchParams{Limit: 1001}), 1000)
}
