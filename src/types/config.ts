/** Mirrors backend/internal/api/config_handler.go llmConfigResponse. The API key is
 * write-only: the backend only reports whether one is set. */
export interface LlmConfig {
  provider: string;
  base_url: string;
  model: string;
  timeout_seconds: number;
  max_retries: number;
  max_tool_calls_per_turn: number;
  max_llm_roundtrips: number;
  reasoning_language: string;
  api_key_configured: boolean;
}

/** Mirrors backend/internal/llm.ProviderInfo. Models come live from POST /api/config/models. */
export interface ProviderInfo {
  id: string;
  label: string;
  requires_base_url: boolean;
  /** Typical endpoint, shown as placeholder only — never applied automatically. */
  default_base_url: string;
  /** False for providers that run without a key (local LM Studio). */
  requires_api_key: boolean;
}

/** Mirrors GET/PATCH /api/config. */
export interface AppConfig {
  llm: LlmConfig;
  providers: ProviderInfo[];
}

/** Mirrors backend/internal/llm.Update: every field optional. `api_key` is only sent
 * when the user typed a new one — omitted means "keep the stored key". */
export interface LlmConfigUpdate {
  provider?: string;
  api_key?: string;
  base_url?: string;
  model?: string;
  timeout_seconds?: number;
  max_retries?: number;
  max_tool_calls_per_turn?: number;
  max_llm_roundtrips?: number;
  reasoning_language?: string;
}

/** Mirrors backend/internal/llm.ModelInfo. */
export interface ModelInfo {
  id: string;
  label: string;
}

/** Mirrors /api/config/models. A failure is not an HTTP error: `models` is empty and `error`
 * holds a German reason; the model field stays free text (docs/adr/0031). */
export interface ModelListResponse {
  models: ModelInfo[];
  error: string | null;
}

/** Body of POST /api/config/models. `api_key`/`base_url` are used for this request only. */
export interface ModelListRequest {
  provider: string;
  api_key?: string;
  base_url?: string;
}
