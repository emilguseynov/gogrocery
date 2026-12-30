package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
	"gogrocery/internal/service"
)

func TestRouterCORS(t *testing.T) {
	router := NewRouter()
	const origin = "http://localhost:3000"
	req := httptest.NewRequest(http.MethodOptions, "/carts", nil)
	req.Header.Set("Origin", origin)
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "Content-Type,X-Dev-Customer-Id")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != origin ||
		!strings.Contains(rec.Header().Get("Access-Control-Allow-Methods"), "POST") ||
		!strings.Contains(strings.ToLower(rec.Header().Get("Access-Control-Allow-Headers")), "x-dev-customer-id") {
		t.Fatalf("preflight got %d %v", rec.Code, rec.Header())
	}
	for _, tc := range []struct {
		origin  string
		status  int
		allowed string
	}{
		{origin, http.StatusOK, origin},
		{"https://example.org", http.StatusForbidden, ""},
	} {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.Header.Set("Origin", tc.origin)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.status || rec.Header().Get("Access-Control-Allow-Origin") != tc.allowed {
			t.Errorf("origin %s got %d %v", tc.origin, rec.Code, rec.Header())
		}
	}
}

type timeoutCatalog struct {
	repository.CatalogRepository
	deadline time.Time
}

func (r *timeoutCatalog) Stores(ctx context.Context) ([]domain.Store, error) {
	r.deadline, _ = ctx.Deadline()
	return nil, context.DeadlineExceeded
}

func TestRouterRequestTimeout(t *testing.T) {
	repo := &timeoutCatalog{}
	catalog := service.NewCatalog(repo)
	router := routes(&catalog, nil, nil, nil)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/stores", nil)
	start := time.Now()
	router.ServeHTTP(rec, req)
	if repo.deadline.Before(start.Add(5*time.Second)) || repo.deadline.After(time.Now().Add(5*time.Second)) {
		t.Errorf("expected a five-second repository deadline, got %v", repo.deadline)
	}
	if rec.Code != http.StatusGatewayTimeout || rec.Body.String() != `{"code":"request_timeout","message":"request timed out"}` {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}
