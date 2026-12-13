package llm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ModelInfo is one entry of a provider's live model list (docs/adr/0031).
type ModelInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// ModelRequest names the provider to ask. APIKey and BaseURL are used for
// this one request only: never stored, logged or returned.
type ModelRequest struct {
	Provider string
	APIKey   string
	BaseURL  string
}

const (
	modelListTimeout  = 10 * time.Second
	modelCacheTTL     = 5 * time.Minute
	modelMaxPages     = 5
	modelMaxBodyBytes = 4 << 20
	anthropicBaseURL  = "https://api.anthropic.com"
	anthropicVersion  = "2023-06-01"
)

// reasonError is a German, user-facing failure reason (hence capitalized).
type reasonError string

func (reason reasonError) Error() string { return string(reason) }

type cachedModels struct {
	models  []ModelInfo
	expires time.Time
}

// ModelLister fetches live model lists from providers, with a short
// in-memory cache keyed by a hash of (provider, base URL, API key).
type ModelLister struct {
	client *http.Client
	mu     sync.Mutex
	cache  map[string]cachedModels
	now    func() time.Time
}

// NewModelLister returns a lister with the default 10 s request timeout.
func NewModelLister() *ModelLister {
	return &ModelLister{
		client: &http.Client{Timeout: modelListTimeout},
		cache:  map[string]cachedModels{},
		now:    time.Now,
	}
}

// List returns the provider's models. A non-nil error carries a German,
// user-facing reason (it never contains the API key); callers show it and
// keep the model field free text. Only successful lists are cached.
func (lister *ModelLister) List(ctx context.Context, req ModelRequest) ([]ModelInfo, error) {
	info, ok := FindProvider(req.Provider)
	if !ok {
		return nil, reasonError(fmt.Sprintf("Unbekannter Provider %q", req.Provider))
	}
	req.Provider = info.ID
	req.APIKey = strings.TrimSpace(req.APIKey)
	req.BaseURL = strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")

	switch info.ID {
	case "claude":
		if req.APIKey == "" {
			return nil, reasonError("Kein API-Key gesetzt")
		}
		if req.BaseURL == "" {
			req.BaseURL = anthropicBaseURL
		}
	default:
		if req.BaseURL == "" {
			return nil, reasonError("Keine Base URL gesetzt")
		}
		if info.RequiresAPIKey && req.APIKey == "" {
			return nil, reasonError("Kein API-Key gesetzt")
		}
	}
	if parsed, err := url.Parse(req.BaseURL); err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, reasonError("Base URL ist keine gültige http(s)-URL")
	}

	sum := sha256.Sum256([]byte(req.Provider + "\x00" + req.BaseURL + "\x00" + req.APIKey))
	key := hex.EncodeToString(sum[:])
	lister.mu.Lock()
	entry, hit := lister.cache[key]
	lister.mu.Unlock()
	if hit && lister.now().Before(entry.expires) {
		return entry.models, nil
	}

	var models []ModelInfo
	var err error
	if info.ID == "claude" {
		models, err = lister.listClaude(ctx, req)
	} else {
		models, err = lister.listOpenAI(ctx, req)
	}
	if err != nil {
		return nil, err
	}
	lister.mu.Lock()
	lister.cache[key] = cachedModels{models: models, expires: lister.now().Add(modelCacheTTL)}
	lister.mu.Unlock()
	return models, nil
}

func (lister *ModelLister) listClaude(ctx context.Context, req ModelRequest) ([]ModelInfo, error) {
	models := []ModelInfo{}
	afterID := ""
	for range modelMaxPages {
		endpoint := req.BaseURL + "/v1/models?limit=1000"
		if afterID != "" {
			endpoint += "&after_id=" + url.QueryEscape(afterID)
		}
		var page struct {
			Data []struct {
				ID          string `json:"id"`
				DisplayName string `json:"display_name"`
			} `json:"data"`
			HasMore bool   `json:"has_more"`
			LastID  string `json:"last_id"`
		}
		headers := map[string]string{"x-api-key": req.APIKey, "anthropic-version": anthropicVersion}
		if err := lister.getJSON(ctx, endpoint, headers, &page); err != nil {
			return nil, err
		}
		for _, item := range page.Data {
			if item.ID == "" {
				continue
			}
			label := item.DisplayName
			if label == "" {
				label = item.ID
			}
			models = append(models, ModelInfo{ID: item.ID, Label: label})
		}
		if !page.HasMore || page.LastID == "" {
			break
		}
		afterID = page.LastID
	}
	return models, nil
}

func (lister *ModelLister) listOpenAI(ctx context.Context, req ModelRequest) ([]ModelInfo, error) {
	var body struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	headers := map[string]string{}
	if req.APIKey != "" {
		headers["Authorization"] = "Bearer " + req.APIKey
	}
	if err := lister.getJSON(ctx, req.BaseURL+"/models", headers, &body); err != nil {
		return nil, err
	}
	models := make([]ModelInfo, 0, len(body.Data))
	for _, item := range body.Data {
		if item.ID != "" {
			models = append(models, ModelInfo{ID: item.ID, Label: item.ID})
		}
	}
	return models, nil
}

// getJSON performs a GET and decodes the JSON body. Errors are German
// reasons without URL or credentials (Go's url.Error would echo the URL).
func (lister *ModelLister) getJSON(ctx context.Context, endpoint string, headers map[string]string, dest any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return reasonError("Base URL ist ungültig")
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := lister.client.Do(request)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return reasonError("Zeitüberschreitung bei der Abfrage")
		}
		return reasonError("Provider nicht erreichbar")
	}
	defer func() { _ = response.Body.Close() }()
	switch {
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return reasonError("API-Key wurde abgelehnt")
	case response.StatusCode == http.StatusNotFound:
		return reasonError("Der Provider bietet keine Modellliste an")
	case response.StatusCode != http.StatusOK:
		return reasonError(fmt.Sprintf("Provider antwortete mit Status %d", response.StatusCode))
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, modelMaxBodyBytes)).Decode(dest); err != nil {
		return reasonError("Antwort des Providers nicht lesbar")
	}
	return nil
}
