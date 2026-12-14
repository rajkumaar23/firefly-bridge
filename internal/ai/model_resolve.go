package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
)

// resolveModel fills cfg.Model in place when it is empty, by asking the
// endpoint which models it serves (GET {BaseURL}/models). An endpoint that
// advertises exactly one model gets that model; zero or several is a hard
// error — the caller must pick one explicitly. This keeps single-model local
// servers (llama.cpp, Ollama's OpenAI shim, …) zero-config while refusing to
// guess between candidates.
func resolveModel(ctx context.Context, cfg *Config, logger *logrus.Entry) error {
	if cfg.Model != "" {
		return nil
	}
	models, err := listModels(ctx, cfg.BaseURL, cfg.APIKey, time.Duration(cfg.TimeoutSeconds)*time.Second)
	if err != nil {
		return fmt.Errorf("ai.model is empty and querying %s/models failed: %w", cfg.BaseURL, err)
	}
	switch len(models) {
	case 1:
		cfg.Model = models[0]
		logger.Infof("ai.model not set; using the endpoint's only model %q", cfg.Model)
	case 0:
		return fmt.Errorf("ai.model is empty and %s lists no models; set ai.model explicitly", cfg.BaseURL)
	default:
		return fmt.Errorf("ai.model not specified and endpoint has %d models to choose from (%s); set ai.model to one of them",
			len(models), strings.Join(models, ", "))
	}
	return nil
}

// listModels returns the model IDs the OpenAI-compatible endpoint advertises
// under GET /models. Only the "data" array of the standard listing schema is
// required; servers that answer with something else yield an error rather than
// a silent empty list.
func listModels(ctx context.Context, baseURL, apiKey string, timeout time.Duration) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(baseURL, "/")+"/models", nil)
	if err != nil {
		return nil, fmt.Errorf("failed to build models request: %w", err)
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	res, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("models request failed: %w", err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read models response: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("models request returned %s: %s", res.Status, strings.TrimSpace(string(body)))
	}

	var listing struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &listing); err != nil {
		return nil, fmt.Errorf("failed to decode models response: %w", err)
	}
	models := make([]string, 0, len(listing.Data))
	for _, m := range listing.Data {
		if m.ID != "" {
			models = append(models, m.ID)
		}
	}
	return models, nil
}