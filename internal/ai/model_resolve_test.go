package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
)

func modelsServer(t *testing.T, body string, code int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func testLogger() *logrus.Entry {
	return logrus.NewEntry(logrus.New())
}

func TestResolveModelUsesTheOnlyAdvertisedModel(t *testing.T) {
	srv := modelsServer(t, `{"data":[{"id":"qwen2.5:9b","object":"model"}]}`, http.StatusOK)
	cfg := &Config{BaseURL: srv.URL, TimeoutSeconds: 5}
	if err := resolveModel(context.Background(), cfg, testLogger()); err != nil {
		t.Fatalf("resolveModel: %v", err)
	}
	if cfg.Model != "qwen2.5:9b" {
		t.Fatalf("model = %q, want qwen2.5:9b", cfg.Model)
	}
}

func TestResolveModelFailsWhenEndpointListsSeveral(t *testing.T) {
	srv := modelsServer(t, `{"data":[{"id":"alpha"},{"id":"beta"}]}`, http.StatusOK)
	cfg := &Config{BaseURL: srv.URL, TimeoutSeconds: 5}
	err := resolveModel(context.Background(), cfg, testLogger())
	if err == nil {
		t.Fatal("expected an error when the endpoint lists more than one model")
	}
	if !strings.Contains(err.Error(), "model not specified") ||
		!strings.Contains(err.Error(), "alpha") || !strings.Contains(err.Error(), "beta") {
		t.Fatalf("error does not name the candidates: %v", err)
	}
	if cfg.Model != "" {
		t.Fatalf("model was set to %q despite the ambiguity", cfg.Model)
	}
}

func TestResolveModelFailsWhenEndpointListsNone(t *testing.T) {
	srv := modelsServer(t, `{"data":[]}`, http.StatusOK)
	cfg := &Config{BaseURL: srv.URL, TimeoutSeconds: 5}
	err := resolveModel(context.Background(), cfg, testLogger())
	if err == nil || !strings.Contains(err.Error(), "no models") {
		t.Fatalf("expected a no-models error, got %v", err)
	}
}

func TestResolveModelKeepsAnExplicitModel(t *testing.T) {
	srv := modelsServer(t, `treated as unreachable`, http.StatusInternalServerError)
	cfg := &Config{BaseURL: srv.URL, Model: "preset-model", TimeoutSeconds: 5}
	if err := resolveModel(context.Background(), cfg, testLogger()); err != nil {
		t.Fatalf("resolveModel: %v", err)
	}
	if cfg.Model != "preset-model" {
		t.Fatalf("model = %q, want preset-model", cfg.Model)
	}
}

func TestResolveModelSurfacesRequestErrors(t *testing.T) {
	srv := modelsServer(t, `{"error":"boom"}`, http.StatusUnauthorized)
	cfg := &Config{BaseURL: srv.URL, TimeoutSeconds: 5}
	err := resolveModel(context.Background(), cfg, testLogger())
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected the endpoint's error to surface, got %v", err)
	}
}