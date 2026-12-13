<script setup lang="ts">
import { NButton, NForm, NFormItem, NInput, NInputNumber, NSelect } from 'naive-ui';
import { computed, shallowReactive, shallowRef, watch } from 'vue';

import { listModels } from '@/api/config';

import type { AppConfig, LlmConfigUpdate, ModelInfo } from '@/types/config';
import type { DeepReadonly } from 'vue';

const props = defineProps<{
  /** Read-only view: useLlmConfig() exposes its state through readonly(). */
  config: DeepReadonly<AppConfig>;
  /** True while the parent's save request is in flight. */
  saving: boolean;
}>();

const emit = defineEmits<{
  save: [update: LlmConfigUpdate];
}>();

/** Local draft of the editable fields. The API key is write-only: the draft starts empty and
 * is only sent when the user types a new one. */
const draft = shallowReactive({
  provider: '',
  model: '',
  base_url: '',
  timeout_seconds: 30,
  max_retries: 2,
  max_tool_calls_per_turn: 15,
  max_llm_roundtrips: 5,
  reasoning_language: 'de',
});
const apiKey = shallowRef('');

watch(
  () => props.config,
  (config) => {
    Object.assign(draft, {
      provider: config.llm.provider,
      model: config.llm.model,
      base_url: config.llm.base_url,
      timeout_seconds: config.llm.timeout_seconds,
      max_retries: config.llm.max_retries,
      max_tool_calls_per_turn: config.llm.max_tool_calls_per_turn,
      max_llm_roundtrips: config.llm.max_llm_roundtrips,
      reasoning_language: config.llm.reasoning_language,
    });
    apiKey.value = '';
  },
  { immediate: true },
);

const providerOptions = computed(() =>
  props.config.providers.map((provider) => ({ label: provider.label, value: provider.id })),
);

/** Live models of the selected provider (docs/adr/0031). Never required: the field stays free text. */
const liveModels = shallowRef<ModelInfo[]>([]);
const modelsLoading = shallowRef(false);
const modelsError = shallowRef<string | null>(null);
let modelsRequestId = 0;

/** The stored model stays selectable even when the live list does not name it. */
const modelOptions = computed(() => {
  const options = liveModels.value.map((model) => ({ label: model.label, value: model.id }));
  if (draft.model && !options.some((option) => option.value === draft.model)) {
    options.unshift({ label: draft.model, value: draft.model });
  }
  return options;
});

/** Asks the backend with the form's current provider, Base URL and a not yet saved key. Failures
 * only set a message. A response for an outdated request is dropped. */
async function loadModels() {
  const requestId = ++modelsRequestId;
  modelsLoading.value = true;
  modelsError.value = null;
  try {
    const trimmedKey = apiKey.value.trim();
    const trimmedUrl = draft.base_url.trim();
    const response = await listModels({
      provider: draft.provider,
      ...(trimmedKey ? { api_key: trimmedKey } : {}),
      ...(trimmedUrl ? { base_url: trimmedUrl } : {}),
    });
    if (requestId !== modelsRequestId) {
      return;
    }
    liveModels.value = response.models;
    modelsError.value = response.error;
  } catch (cause) {
    if (requestId !== modelsRequestId) {
      return;
    }
    liveModels.value = [];
    modelsError.value = cause instanceof Error ? cause.message : 'Unbekannter Fehler';
  } finally {
    if (requestId === modelsRequestId) {
      modelsLoading.value = false;
    }
  }
}

/** Loads once when the field is first focused; "Modelle laden" reloads (e.g. after typing a key). */
function handleModelFocus() {
  if (liveModels.value.length === 0 && !modelsLoading.value && modelsError.value === null) {
    void loadModels();
  }
}

watch(
  () => draft.provider,
  () => {
    modelsRequestId++;
    liveModels.value = [];
    modelsError.value = null;
    modelsLoading.value = false;
  },
);

const apiKeyPlaceholder = computed(() =>
  props.config.llm.api_key_configured
    ? 'Gespeichert – leer lassen, um den Key zu behalten'
    : 'Noch kein API-Key gesetzt',
);

const selectedProvider = computed(() =>
  props.config.providers.find((provider) => provider.id === draft.provider),
);

const baseUrlLabel = computed(() =>
  selectedProvider.value?.requires_base_url ? 'Base URL' : 'Base URL (optional)',
);

/** The provider's typical endpoint (LM Studio, OpenCode); Claude falls back to Anthropic's. */
const baseUrlPlaceholder = computed(
  () => selectedProvider.value?.default_base_url || 'https://api.anthropic.com',
);

const apiKeyLabel = computed(() =>
  selectedProvider.value?.requires_api_key === false ? 'API-Key (optional)' : 'API-Key',
);

/** Mirrors the backend rule (internal/llm validate): a provider without a built-in
 * endpoint needs a Base URL. */
const canSave = computed(
  () =>
    draft.provider !== '' &&
    draft.model.trim() !== '' &&
    (!selectedProvider.value?.requires_base_url || draft.base_url.trim() !== ''),
);

function submit() {
  if (!canSave.value || props.saving) {
    return;
  }
  const update: LlmConfigUpdate = { ...draft };
  const trimmedKey = apiKey.value.trim();
  if (trimmedKey) {
    update.api_key = trimmedKey;
  }
  emit('save', update);
}
</script>

<template>
  <NForm class="llm-config-form" label-placement="top" @submit.prevent="submit">
    <NFormItem label="Provider">
      <NSelect v-model:value="draft.provider" :options="providerOptions" />
    </NFormItem>

    <NFormItem label="Modell">
      <div class="llm-config-form__model">
        <NSelect
          v-model:value="draft.model"
          :options="modelOptions"
          :loading="modelsLoading"
          filterable
          tag
          placeholder="Modell wählen oder eigene ID eingeben"
          @focus="handleModelFocus"
        />
        <NButton :loading="modelsLoading" @click="loadModels">Modelle laden</NButton>
      </div>
      <p v-if="modelsError" class="llm-config-form__hint">
        Liste nicht verfügbar: {{ modelsError }} – Modell-ID kann trotzdem von Hand eingetragen
        werden.
      </p>
    </NFormItem>

    <NFormItem :label="apiKeyLabel">
      <NInput
        v-model:value="apiKey"
        type="password"
        show-password-on="click"
        autocomplete="off"
        :placeholder="apiKeyPlaceholder"
      />
    </NFormItem>

    <NFormItem :label="baseUrlLabel">
      <NInput v-model:value="draft.base_url" :placeholder="baseUrlPlaceholder" clearable />
    </NFormItem>

    <NFormItem label="Timeout (Sekunden)">
      <NInputNumber v-model:value="draft.timeout_seconds" :min="1" :max="600" />
    </NFormItem>

    <NFormItem label="Max. Wiederholungen bei Parse-Fehlern">
      <NInputNumber v-model:value="draft.max_retries" :min="0" :max="10" />
    </NFormItem>

    <NFormItem label="Max. Tool-Aufrufe pro Turn">
      <NInputNumber v-model:value="draft.max_tool_calls_per_turn" :min="1" :max="100" />
    </NFormItem>

    <NFormItem label="Max. LLM-Roundtrips pro Turn">
      <NInputNumber v-model:value="draft.max_llm_roundtrips" :min="1" :max="50" />
    </NFormItem>

    <NFormItem label="Antwortsprache (Chat und Bewertungen)">
      <NInput v-model:value="draft.reasoning_language" placeholder="de" />
    </NFormItem>

    <NButton type="primary" attr-type="submit" :disabled="!canSave" :loading="saving">
      Speichern
    </NButton>
  </NForm>
</template>

<style scoped>
.llm-config-form {
  max-width: 480px;
}

.llm-config-form__model {
  display: flex;
  gap: 8px;
  width: 100%;
}

.llm-config-form__hint {
  margin: 4px 0 0;
  font-size: 12px;
  opacity: 0.8;
}
</style>
