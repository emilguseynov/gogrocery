package app

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequestLogger(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))

	router := NewRouter()
	router.POST("/panic", func(*gin.Context) { panic("test panic") })

	for _, tc := range []struct {
		method string
		path   string
		status int
	}{
		{http.MethodGet, "/healthz", http.StatusOK},
		{http.MethodGet, "/missing", http.StatusNotFound},
		{http.MethodPost, "/panic", http.StatusInternalServerError},
	} {
		t.Run(tc.path, func(t *testing.T) {
			logs.Reset()
			req := httptest.NewRequest(tc.method, tc.path+"?example=1", nil)
			req.RemoteAddr = "192.0.2.10:1234"
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			id := rec.Header().Get("X-Request-ID")
			if id == "" {
				t.Fatal("missing response request ID")
			}
			var entry map[string]any
			if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
				t.Fatalf("expected one JSON log entry: %v, got %q", err, logs.String())
			}
			for key, want := range map[string]any{
				"msg":        "request completed",
				"request_id": id,
				"method":     tc.method,
				"path":       tc.path,
				"status":     float64(tc.status),
				"client_ip":  "192.0.2.10",
			} {
				if got := entry[key]; got != want {
					t.Errorf("%s = %v, want %v", key, got, want)
				}
			}
			if duration, ok := entry["duration"].(float64); !ok || duration < 0 {
				t.Errorf("invalid duration: %v", entry["duration"])
			}
		})
	}
}
