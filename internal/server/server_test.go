package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/audiof8/tricorder/internal/metric"
)

type stubStore struct {
	snap      metric.Snapshot
	hist      metric.History
	ok        bool
	lastName  string
	lastGroup string
	lastSince int64
}

func (s *stubStore) Latest(name, group string) (metric.Snapshot, bool) {
	s.lastName = name
	s.lastGroup = group
	return s.snap, s.ok
}

func (s *stubStore) History(name, group string, since int64) (metric.History, bool) {
	s.lastName = name
	s.lastGroup = group
	s.lastSince = since
	return s.hist, s.ok
}

func newTestServer(st Store) *Server {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := New(":0", st, logger)
	srv.now = func() time.Time { return time.Unix(1700001000, 0) }
	return srv
}

func TestHandleMetrics(t *testing.T) {
	st := &stubStore{
		ok: true,
		snap: metric.Snapshot{
			Timestamp: 1700001000,
			Metrics: []metric.Metric{
				{Name: "CPU", Group: "cpu", Value: 47.5, Unit: metric.UnitCelsius},
			},
		},
	}
	srv := newTestServer(st)

	req := httptest.NewRequest(http.MethodGet, "/metrics?group=cpu", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("got content-type %q, want application/json", ct)
	}
	if st.lastGroup != "cpu" {
		t.Fatalf("got group filter %q, want cpu", st.lastGroup)
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if body["timestamp"] != float64(1700001000) {
		t.Fatalf("unexpected timestamp: %v", body["timestamp"])
	}
}

func TestHandleMetricsUnavailable(t *testing.T) {
	srv := newTestServer(&stubStore{ok: false})

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got status %d, want 503", rec.Code)
	}
}

func TestHandleHistory(t *testing.T) {
	st := &stubStore{
		ok: true,
		hist: metric.History{
			Timestamps: []int64{1700000900, 1700001000},
			Metrics: []metric.Series{
				{Name: "CPU", Group: "cpu", Unit: metric.UnitCelsius, Values: []metric.Value{44.0, metric.NaN()}},
			},
		},
	}
	srv := newTestServer(st)

	req := httptest.NewRequest(http.MethodGet, "/history?name=CPU&minutes=5", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200", rec.Code)
	}
	if st.lastName != "CPU" {
		t.Fatalf("got name filter %q, want CPU", st.lastName)
	}
	if st.lastSince != 1700001000-300 {
		t.Fatalf("got since %d, want %d", st.lastSince, 1700001000-300)
	}

	want := `{"timestamps":[1700000900,1700001000],"metrics":[{"name":"CPU","group":"cpu","unit":"C","values":[44,null]}]}`
	if rec.Body.String() != want {
		t.Fatalf("got body %s, want %s", rec.Body.String(), want)
	}
}

func TestHandleHistoryInvalidMinutes(t *testing.T) {
	srv := newTestServer(&stubStore{ok: true})

	for _, raw := range []string{"0", "-2", "abc"} {
		req := httptest.NewRequest(http.MethodGet, "/history?minutes="+raw, nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("minutes=%s: got status %d, want 400", raw, rec.Code)
		}
	}
}

func TestMethodNotAllowed(t *testing.T) {
	srv := newTestServer(&stubStore{ok: true})

	req := httptest.NewRequest(http.MethodPost, "/metrics", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("got status %d, want 405", rec.Code)
	}
}
