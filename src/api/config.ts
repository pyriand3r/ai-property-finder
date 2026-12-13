import { http } from '@/api/http';

import type {
  AppConfig,
  LlmConfigUpdate,
  ModelListRequest,
  ModelListResponse,
} from '@/types/config';

export function getConfig() {
  return http.get<AppConfig>('/api/config');
}

/** Partial update of the LLM settings; takes effect for the next chat turn / evaluation. */
export function updateLlmConfig(update: LlmConfigUpdate) {
  return http.patch<AppConfig>('/api/config', { llm: update });
}

/** Live model list of a provider. Unsaved form values (key, Base URL) are used for this call only. */
export function listModels(request: ModelListRequest) {
  return http.post<ModelListResponse>('/api/config/models', request);
}
