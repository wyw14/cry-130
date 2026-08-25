package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wyw14/cry-130/internal/service"
)

func TestHealthAndInventoryRoutes(t *testing.T) {
	runtime, err := service.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	router := NewRouter(runtime)
	for _, path := range []string{"/healthz", "/api/operations", "/api/equipment", "/api/interlocks", "/api/incidents"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("%s returned %d", path, response.Code)
		}
	}
}
