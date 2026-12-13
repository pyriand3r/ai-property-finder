package api

import (
	"net/http"
	"propertyfinder/internal/config"
	"propertyfinder/internal/domain"
	"propertyfinder/internal/llm"
	"strings"
)

// configResponse is the GET/PATCH /api/config body. APIKey is deliberately
// not echoed back — api_key_configured reports whether one is set without
// ever exposing the value over HTTP. providers is the backend-owned list of
// selectable providers; the Settings UI renders its picker from it. Models
// come live from POST /api/config/models (docs/adr/0031).
type configResponse struct {
	LLM       llmConfigResponse  `json:"llm"`
	Providers []llm.ProviderInfo `json:"providers"`
}

type llmConfigResponse struct {
	Provider            string `json:"provider"`
	BaseURL             string `json:"base_url"`
	Model               string `json:"model"`
	TimeoutSeconds      int    `json:"timeout_seconds"`
	MaxRetries          int    `json:"max_retries"`
	MaxToolCallsPerTurn int    `json:"max_tool_calls_per_turn"`
	MaxLLMRoundtrips    int    `json:"max_llm_roundtrips"`
	ReasoningLanguage   string `json:"reasoning_language"`
	APIKeyConfigured    bool   `json:"api_key_configured"`
}

// ConfigHandler serves and edits the live Tier-2 LLM configuration.
type ConfigHandler struct {
	runtime *llm.Runtime
	models  *llm.ModelLister
}

// modelsResponse is the body of /api/config/models. A failure is not an HTTP
// error: models is empty, error holds a German reason, and the model field
// stays free text.
type modelsResponse struct {
	Models []llm.ModelInfo `json:"models"`
	Error  *string         `json:"error"`
}

// listModels fetches the live model list. GET uses the stored key and Base
// URL of the provider. POST takes provider, api_key, base_url from the body
// for this one request (a not yet saved form value); the key is never
// stored, logged or returned. Stored credentials are only used for the
// stored provider, so they cannot be sent to a different provider's URL.
func (handler *ConfigHandler) listModels(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Provider string  `json:"provider"`
		APIKey   *string `json:"api_key"`
		BaseURL  *string `json:"base_url"`
	}
	if request.Method == http.MethodPost {
		if !decodeJSON(writer, request, &body) {
			return
		}
	} else {
		body.Provider = request.URL.Query().Get("provider")
	}
	if _, ok := llm.FindProvider(body.Provider); !ok {
		writeError(writer, &domain.ValidationError{Field: "provider", Message: "Unbekannter Provider"})
		return
	}
	stored := handler.runtime.Config()
	modelRequest := llm.ModelRequest{Provider: body.Provider}
	if strings.EqualFold(strings.TrimSpace(stored.Provider), strings.TrimSpace(body.Provider)) {
		modelRequest.APIKey, modelRequest.BaseURL = stored.APIKey, stored.BaseURL
	}
	if body.APIKey != nil && strings.TrimSpace(*body.APIKey) != "" {
		modelRequest.APIKey = *body.APIKey
	}
	if body.BaseURL != nil && strings.TrimSpace(*body.BaseURL) != "" {
		modelRequest.BaseURL = *body.BaseURL
	}
	response := modelsResponse{Models: []llm.ModelInfo{}}
	models, err := handler.models.List(request.Context(), modelRequest)
	if err != nil {
		message := err.Error()
		response.Error = &message
	} else {
		response.Models = models
	}
	writeJSON(writer, http.StatusOK, response)
}

func (handler *ConfigHandler) get(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, newConfigResponse(handler.runtime.Config()))
}

// patch applies a partial llm.* update (docs/spec 00-03 "Config"): the
// request fields are all optional, api_key is write-only, and the change is
// live for the next chat turn / evaluation without a restart.
func (handler *ConfigHandler) patch(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		LLM llm.Update `json:"llm"`
	}
	if !decodeJSON(writer, request, &body) {
		return
	}
	updated, err := handler.runtime.Apply(request.Context(), body.LLM)
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, newConfigResponse(updated))
}

func newConfigResponse(cfg config.LLM) configResponse {
	return configResponse{
		LLM: llmConfigResponse{
			Provider:            cfg.Provider,
			BaseURL:             cfg.BaseURL,
			Model:               cfg.Model,
			TimeoutSeconds:      cfg.TimeoutSeconds,
			MaxRetries:          cfg.MaxRetries,
			MaxToolCallsPerTurn: cfg.MaxToolCallsPerTurn,
			MaxLLMRoundtrips:    cfg.MaxLLMRoundtrips,
			ReasoningLanguage:   cfg.ReasoningLanguage,
			APIKeyConfigured:    cfg.APIKey != "",
		},
		Providers: llm.Providers(),
	}
}
