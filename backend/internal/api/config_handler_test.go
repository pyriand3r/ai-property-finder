package api

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"propertyfinder/internal/config"
	"propertyfinder/internal/llm"
	"strings"
	"sync/atomic"
	"testing"
)

type memoryStore struct{ cfg config.LLM }

func (store *memoryStore) Load(context.Context) (config.LLM, error) { return store.cfg, nil }

func (store *memoryStore) Save(_ context.Context, cfg config.LLM, _ bool) error {
	store.cfg = cfg
	return nil
}

func newConfigTestHandler(t *testing.T) *ConfigHandler {
	t.Helper()
	store := &memoryStore{cfg: config.LLM{
		Provider: "claude", APIKey: "sk-secret-value", Model: "claude-sonnet-5",
		TimeoutSeconds: 30, MaxRetries: 2, MaxToolCallsPerTurn: 15, MaxLLMRoundtrips: 5, ReasoningLanguage: "de",
	}}
	runtime, err := llm.New(store.cfg, store)
	if err != nil {
		t.Fatalf("llm.New: %v", err)
	}
	return &ConfigHandler{runtime: runtime, models: llm.NewModelLister()}
}

// TestConfigHandler_NeverEchoesAPIKey: issue #23 acceptance — the key must not
// appear in GET or in the PATCH response, even right after it was set.
func TestConfigHandler_NeverEchoesAPIKey(t *testing.T) {
	handler := newConfigTestHandler(t)

	getRecorder := httptest.NewRecorder()
	handler.get(getRecorder, httptest.NewRequest(http.MethodGet, "/api/config", http.NoBody))

	patchRecorder := httptest.NewRecorder()
	handler.patch(patchRecorder, httptest.NewRequest(http.MethodPatch, "/api/config", strings.NewReader(`{"llm":{"api_key":"sk-brand-new","model":"claude-opus-4-5"}}`)))

	if patchRecorder.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d, body %s", patchRecorder.Code, patchRecorder.Body)
	}
	for name, body := range map[string]string{"GET": getRecorder.Body.String(), "PATCH": patchRecorder.Body.String()} {
		if strings.Contains(body, "sk-secret-value") || strings.Contains(body, "sk-brand-new") {
			t.Errorf("%s response leaks the API key: %s", name, body)
		}
		if !strings.Contains(body, `"api_key_configured":true`) {
			t.Errorf("%s response lacks api_key_configured=true: %s", name, body)
		}
	}
	if !strings.Contains(patchRecorder.Body.String(), `"model":"claude-opus-4-5"`) {
		t.Errorf("PATCH response does not show the new model: %s", patchRecorder.Body)
	}
}

func TestConfigHandler_Patch_InvalidValueIs400(t *testing.T) {
	handler := newConfigTestHandler(t)
	recorder := httptest.NewRecorder()

	handler.patch(recorder, httptest.NewRequest(http.MethodPatch, "/api/config", strings.NewReader(`{"llm":{"provider":"openai"}}`)))

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body %s", recorder.Code, recorder.Body)
	}
}

// TestConfigHandler_ListModels_PostKeyIsPerRequest: issue #60 — a key typed
// into the form but not saved loads the list; it is not stored, logged or
// echoed, and a provider failure is a 200 with a German error.
func TestConfigHandler_ListModels_PostKeyIsPerRequest(t *testing.T) {
	var gotKey atomic.Value
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		gotKey.Store(request.Header.Get("x-api-key"))
		_, _ = writer.Write([]byte(`{"data":[{"id":"claude-x","display_name":"Claude X"}],"has_more":false}`))
	}))
	defer provider.Close()

	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	handler := newConfigTestHandler(t)
	payload := `{"provider":"claude","api_key":"sk-unsaved-key","base_url":"` + provider.URL + `"}`
	recorder := httptest.NewRecorder()
	handler.listModels(recorder, httptest.NewRequest(http.MethodPost, "/api/config/models", strings.NewReader(payload)))

	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"id":"claude-x"`) {
		t.Fatalf("status %d body %s", recorder.Code, recorder.Body)
	}
	if gotKey.Load() != "sk-unsaved-key" {
		t.Errorf("provider got key %v", gotKey.Load())
	}
	if strings.Contains(recorder.Body.String(), "sk-unsaved-key") || strings.Contains(logs.String(), "sk-unsaved-key") {
		t.Errorf("key leaked: body %s log %s", recorder.Body, logs.String())
	}
	if handler.runtime.Config().APIKey != "sk-secret-value" {
		t.Error("POST must not change the stored key")
	}

	failing := httptest.NewRecorder()
	handler.listModels(failing, httptest.NewRequest(http.MethodGet, "/api/config/models?provider=lmstudio", http.NoBody))
	if failing.Code != http.StatusOK || !strings.Contains(failing.Body.String(), `"models":[]`) || strings.Contains(failing.Body.String(), `"error":null`) {
		t.Errorf("failure response: %d %s", failing.Code, failing.Body)
	}
	bad := httptest.NewRecorder()
	handler.listModels(bad, httptest.NewRequest(http.MethodGet, "/api/config/models?provider=nope", http.NoBody))
	if bad.Code != http.StatusBadRequest {
		t.Errorf("unknown provider status = %d", bad.Code)
	}
}

func TestConfigHandler_Get_HasNoModelsField(t *testing.T) {
	recorder := httptest.NewRecorder()
	newConfigTestHandler(t).get(recorder, httptest.NewRequest(http.MethodGet, "/api/config", http.NoBody))
	if strings.Contains(recorder.Body.String(), `"models"`) {
		t.Errorf("GET /api/config still has models: %s", recorder.Body)
	}
}
