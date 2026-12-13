import { mount } from '@vue/test-utils';
import { flushPromises } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { listModels } from '@/api/config';

import LlmConfigForm from './LlmConfigForm.vue';

import type { AppConfig } from '@/types/config';

function config(provider: string, base_url: string): AppConfig {
  return {
    llm: {
      provider,
      base_url,
      model: 'qwen3',
      timeout_seconds: 30,
      max_retries: 2,
      max_tool_calls_per_turn: 15,
      max_llm_roundtrips: 5,
      reasoning_language: 'de',
      api_key_configured: false,
    },
    providers: [
      {
        id: 'claude',
        label: 'Claude (Anthropic)',
        requires_base_url: false,
        default_base_url: '',
        requires_api_key: true,
      },
      {
        id: 'lmstudio',
        label: 'LM Studio (lokal)',
        requires_base_url: true,
        default_base_url: 'http://localhost:1234/v1',
        requires_api_key: false,
      },
    ],
  };
}

vi.mock('@/api/config', () => ({ listModels: vi.fn() }));

describe('LlmConfigForm', () => {
  beforeEach(() => {
    vi.mocked(listModels).mockReset();
  });

  it('sends the unsaved key with the model list request', async () => {
    vi.mocked(listModels).mockResolvedValue({ models: [{ id: 'm1', label: 'M1' }], error: null });
    const wrapper = mount(LlmConfigForm, {
      props: { config: config('claude', ''), saving: false },
    });
    await wrapper.find('input[type="password"]').setValue('sk-new');
    await wrapper
      .findAll('button')
      .find((b) => b.text() === 'Modelle laden')!
      .trigger('click');
    await flushPromises();

    expect(listModels).toHaveBeenCalledWith({ provider: 'claude', api_key: 'sk-new' });
    expect(wrapper.text()).not.toContain('Liste nicht verfügbar');
  });

  it('shows the reason on failure but keeps saving possible', async () => {
    vi.mocked(listModels).mockResolvedValue({ models: [], error: 'Kein API-Key gesetzt' });
    const wrapper = mount(LlmConfigForm, {
      props: { config: config('claude', ''), saving: false },
    });
    await wrapper
      .findAll('button')
      .find((b) => b.text() === 'Modelle laden')!
      .trigger('click');
    await flushPromises();

    expect(wrapper.text()).toContain('Liste nicht verfügbar: Kein API-Key gesetzt');
    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined();
  });

  it('blocks saving a provider without built-in endpoint until a Base URL is set', () => {
    const wrapper = mount(LlmConfigForm, {
      props: { config: config('lmstudio', ''), saving: false },
    });

    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeDefined();
    expect(wrapper.text()).toContain('API-Key (optional)');
  });

  it('allows saving a provider without Base URL when the backend does not require one', () => {
    const wrapper = mount(LlmConfigForm, {
      props: { config: config('claude', ''), saving: false },
    });

    expect(wrapper.find('button[type="submit"]').attributes('disabled')).toBeUndefined();
  });
});
