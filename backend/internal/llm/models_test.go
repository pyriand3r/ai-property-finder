package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestModelLister_Claude_PaginatesAndSendsKey(t *testing.T) {
	var pages atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		pages.Add(1)
		if request.Header.Get("x-api-key") != "sk-test" || request.URL.Path != "/v1/models" {
			t.Errorf("bad request: %s key=%q", request.URL, request.Header.Get("x-api-key"))
		}
		if request.URL.Query().Get("after_id") == "" {
			_, _ = writer.Write([]byte(`{"data":[{"id":"m1","display_name":"Model One"}],"has_more":true,"last_id":"m1"}`))
			return
		}
		_, _ = writer.Write([]byte(`{"data":[{"id":"m2"}],"has_more":false,"last_id":"m2"}`))
	}))
	defer server.Close()

	models, err := NewModelLister().List(context.Background(), ModelRequest{Provider: "claude", APIKey: "sk-test", BaseURL: server.URL})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(models) != 2 || models[0].Label != "Model One" || models[1].ID != "m2" || models[1].Label != "m2" {
		t.Errorf("models = %+v", models)
	}
}

func TestModelLister_OpenAI_BearerOptional(t *testing.T) {
	var auth atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		auth.Store(request.Header.Get("Authorization"))
		if request.URL.Path != "/v1/models" {
			t.Errorf("path = %s", request.URL.Path)
		}
		_, _ = writer.Write([]byte(`{"data":[{"id":"qwen3"}]}`))
	}))
	defer server.Close()

	models, err := NewModelLister().List(context.Background(), ModelRequest{Provider: "lmstudio", BaseURL: server.URL + "/v1/"})
	if err != nil || len(models) != 1 || models[0].ID != "qwen3" {
		t.Fatalf("models = %+v, err = %v", models, err)
	}
	if auth.Load() != "" {
		t.Errorf("Authorization = %q, want none without key", auth.Load())
	}
	if _, err := NewModelLister().List(context.Background(), ModelRequest{Provider: "lmstudio", APIKey: "k", BaseURL: server.URL + "/v1"}); err != nil {
		t.Fatal(err)
	}
	if auth.Load() != "Bearer k" {
		t.Errorf("Authorization = %q", auth.Load())
	}
}

func TestModelLister_Errors_AreGermanAndKeyFree(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	lister := NewModelLister()

	_, err := lister.List(context.Background(), ModelRequest{Provider: "claude", APIKey: "sk-secret", BaseURL: server.URL})
	if err == nil || !strings.Contains(err.Error(), "abgelehnt") || strings.Contains(err.Error(), "sk-secret") {
		t.Errorf("401 err = %v", err)
	}
	if _, err = lister.List(context.Background(), ModelRequest{Provider: "claude"}); err == nil {
		t.Error("claude without key must fail")
	}
	if _, err = lister.List(context.Background(), ModelRequest{Provider: "lmstudio"}); err == nil {
		t.Error("lmstudio without base URL must fail")
	}
	_, err = lister.List(context.Background(), ModelRequest{Provider: "lmstudio", BaseURL: "http://127.0.0.1:1/v1"})
	if err == nil || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("unreachable err = %v", err)
	}
}

func TestModelLister_CachesSuccessOnly(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = writer.Write([]byte(`{"data":[{"id":"a"}]}`))
	}))
	defer server.Close()
	lister := NewModelLister()
	req := ModelRequest{Provider: "lmstudio", BaseURL: server.URL}
	for range 3 {
		if _, err := lister.List(context.Background(), req); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Errorf("calls = %d, want 1 (cached)", calls.Load())
	}
	for key := range lister.cache {
		if strings.Contains(key, "lmstudio") || strings.Contains(key, server.URL) {
			t.Errorf("cache key leaks inputs: %s", key)
		}
	}
}
