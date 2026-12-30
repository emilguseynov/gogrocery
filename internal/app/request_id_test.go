package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"gogrocery/internal/domain"
	"gogrocery/internal/repository"
	"gogrocery/internal/requestid"
	"gogrocery/internal/service"
)

type recordingCatalog struct {
	repository.CatalogRepository
	id string
}

func (r *recordingCatalog) Stores(ctx context.Context) ([]domain.Store, error) {
	r.id = requestid.FromContext(ctx)
	return nil, nil
}

func TestRequestIDReachesRepository(t *testing.T) {
	for _, input := range []string{"", "invalid", uuid.NewString()} {
		repo := &recordingCatalog{}
		catalog := service.NewCatalog(repo)
		router := routes(&catalog, nil, nil, nil)
		req := httptest.NewRequest(http.MethodGet, "/stores", nil)
		if input != "" {
			req.Header.Set("X-Request-ID", input)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		id := rec.Header().Get("X-Request-ID")
		if rec.Code != http.StatusOK || uuid.Validate(id) != nil {
			t.Fatalf("input %q: status %d, response ID %q", input, rec.Code, id)
		}
		if uuid.Validate(input) == nil && id != input {
			t.Errorf("changed valid ID %q to %q", input, id)
		}
		if repo.id != id {
			t.Errorf("repository got %q, response had %q", repo.id, id)
		}
	}
}
