---
type: adr
title: "The model list comes live from the provider"
project: property-finder-obs-style
status: accepted
created: 2026-12-13
tags:
  - property-finder-obs-style
  - adr
  - config
---

## Status

Accepted. It extends [[0022-live-llm-config-runtime]]. Issue #60.

## Context

ADR 0022 kept a model suggestion list per provider in `llm.Providers()`. Model IDs change faster than releases, so the list had to be edited by hand and was always behind.

## Decision

- The static `models` lists are removed from `llm.ProviderInfo` and from `GET /api/config`. `default_base_url` and `requires_*` stay.
- New endpoint `/api/config/models` (behind `RequireAuth`, inside the 60 s timeout group). Response: `{ "models": [{ "id", "label" }], "error": null | "<German reason>" }`.
  - `GET ?provider=<id>` uses the stored key and Base URL.
  - `POST {provider, api_key?, base_url?}` uses those values for this one request, so a key typed in the form but not saved works. The key is never stored, logged or returned. Stored credentials are used only when the requested provider is the stored one, so a stored key is never sent to another provider's URL.
- `llm.ModelLister` implements it with plain `net/http` (no SDK): Claude `GET {base}/v1/models` (`x-api-key`, paginated by `after_id`, at most 5 pages); LM Studio and OpenCode `GET {base_url}/models` (Bearer only when a key is set). A new provider adds a branch in `ModelLister.List`; without one, the list is empty and the field is free text.
- A failure (no key, network error, 401, 10 s timeout, no list endpoint) is HTTP 200 with `models: []` and a German `error`. It is never a 5xx and never blocks saving. Error texts contain neither URL nor key.
- Successful lists are cached in memory for 5 minutes. The cache key is a SHA-256 of provider, Base URL and key.
- The model field in `LlmConfigForm.vue` stays free text (`NSelect filterable tag`) and has a "Modelle laden" button; it also loads on first focus.

## Alternatives considered

- **Keep static suggestions as a fallback.** Rejected: stale data the user cannot tell from live data.
- **GET only, saved key only.** Rejected: the user would have to save a key before seeing models.
- **Anthropic SDK `Models.List`.** Not used: a plain request keeps the SDK confined to the two existing packages and shares one code path with the OpenAI-compatible providers.

## Consequences

- The list is a suggestion: Anthropic may list models the account cannot use.
- The form's key goes to our backend and on to the provider (same trust space as `PATCH /api/config`).
