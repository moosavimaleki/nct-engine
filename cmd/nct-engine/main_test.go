package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	nct "hamgit.ir/hamed19/nct-go-engine"
)

func TestHTTPReplay(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, body string
		status                   int
	}{
		{"health", "GET", "/healthz", "", 204},
		{"valid chart", "POST", "/v1/replay", `{"bars":[{"time":2,"open":100,"high":101,"low":99,"close":100}]}`, 200},
		{"unknown setting", "POST", "/v1/replay", `{"settings":{"mystery":12},"bars":[]}`, 400},
		{"invalid OHLC", "POST", "/v1/replay", `{"bars":[{"time":2,"open":100,"high":101,"low":100.5,"close":100}]}`, 422},
		{"wrong method", "GET", "/v1/replay", "", 405},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := httptest.NewRecorder()
			handler().ServeHTTP(got, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
			if got.Code != tc.status {
				t.Fatalf("status %d, want %d: %s", got.Code, tc.status, got.Body)
			}
			if got.Code == http.StatusOK {
				var s nct.Snapshot
				if err := json.Unmarshal(got.Body.Bytes(), &s); err != nil {
					t.Fatal(err)
				}
				if s.Index != 0 || s.Time != 2 || s.Statistics == nil {
					t.Fatalf("invalid result %+v", s)
				}
			}
		})
	}
}

func TestHTTPTraceReportsLateValidationError(t *testing.T) {
	t.Parallel()
	body := `{"trace":true,"bars":[{"time":2,"open":100,"high":101,"low":99,"close":100},{"time":1,"open":100,"high":101,"low":99,"close":100}]}`
	got := httptest.NewRecorder()
	handler().ServeHTTP(got, httptest.NewRequest("POST", "/v1/replay", strings.NewReader(body)))
	if got.Code != 200 || !strings.Contains(got.Body.String(), "out of chronological order") {
		t.Fatal(got.Body.String())
	}
	if got.Result().Header.Get("Content-Type") != "application/x-ndjson" {
		t.Fatal("incorrect trace content type")
	}
}
