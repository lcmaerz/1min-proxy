# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- STT (`/v1/audio/transcriptions`): forward `language`, `prompt`, and `temperature` to the upstream 1min.ai API.
- Image generation now submits async upstream jobs and polls `/api/results/{uuid}`, avoiding gateway timeouts (524) on slow models. New `IMAGE_ASYNC_TIMEOUT` setting (default `5m`).
- Speech-to-text now submits async upstream jobs and polls `/api/results/{uuid}`. Transcription time scales ~0.18× realtime, so long audio exceeded the 120s upstream timeout and could fail at the gateway; new `STT_ASYNC_TIMEOUT` setting (default `15m`).
- Native tool calling: text-only chat requests with `tools` are routed to 1min.ai's OpenAI-compatible `/openai/v1/chat/completions`, returning real `tool_calls` (streaming and non-streaming). New `CHAT_BACKEND` setting (`auto`/`native`/`openai`, default `auto`).

### Changed

- Repository moved to `github.com/lcmaerz/1min-proxy`; Go module path updated accordingly.
- Default image model is now `black-forest-labs/flux-dev`; upstream disabled `black-forest-labs/flux-schnell`.

### Fixed

- `/v1/models` now omits models that 1min.ai marks as non-`ACTIVE` (e.g. `black-forest-labs/flux-schnell`), so clients no longer see models the feature API rejects.

### Docs

- Corrected sampling-parameter claims: `temperature`/`top_p`/`max_tokens` are accepted but silently ignored by the upstream native chat API.

[Unreleased]: https://github.com/lcmaerz/1min-proxy/compare/v0.1.3...HEAD

## [0.1.3] - 2026-03-30

### Added

- Manual GitHub Actions workflow **Release (manual)** (`.github/workflows/release-manual.yml`) to cross-compile linux amd64/arm64, darwin arm64, and windows amd64 with embedded tag version and upload assets to a GitHub Release.

### Fixed

- CORS: include `User-Agent` in `Access-Control-Allow-Headers` so browser preflight succeeds when the client lists that header (many browsers require this for compatibility with cross-origin fetches to the proxy).

[0.1.3]: https://github.com/lcmaerz/1min-proxy/releases/tag/v0.1.3

## [0.1.2] - 2026-03-30

### Fixed

- `internal/onemin/types.go`: apply `gofmt` to `ModelEntry` so golangci-lint `gofmt` check passes in CI.

[0.1.2]: https://github.com/lcmaerz/1min-proxy/releases/tag/v0.1.2

## [0.1.1] - 2026-03-30

### Fixed

- Model catalog fetch no longer fails JSON decode when 1min.ai returns heterogeneous `creditMetadata` (strings, nested objects, etc.); the field is preserved as raw JSON and is not used by the proxy.

[0.1.1]: https://github.com/lcmaerz/1min-proxy/releases/tag/v0.1.1

## [0.1.0] - 2026-03-29

### Added

- OpenAI-compatible proxy for 1min.ai with full request/response translation.
- `POST /v1/chat/completions` with streaming (SSE) and non-streaming support.
- `POST /v1/images/generations` for image generation via 1min.ai.
- `POST /v1/audio/speech` (text-to-speech) and `POST /v1/audio/transcriptions` (speech-to-text).
- `GET /v1/models` with dynamic model catalog fetched from 1min.ai, cached per configurable TTL.
- `GET /v1/models/{model}` for individual model retrieval.
- `POST /v1/completions` and `POST /v1/embeddings` as informative stubs.
- `GET /healthz` and `GET /readyz` health check endpoints.
- Strict model validation returning `model_not_found` with actionable error messages.
- Emulated tool/function calling via prompt injection and response parsing.
- Vision support (base64 and URL images) with automatic asset upload.
- File attachment support (`input_file` content parts).
- Approximate token counting via tiktoken-go (cl100k_base).
- `ALLOWED_MODELS` environment variable to restrict exposed models.
- SSRF protection for URL-based image inputs (`internal/safenet`).
- CORS support with configurable origin.
- Conversation threading via `X-Conversation-ID` and `X-Create-Conversation` headers.
- `stream_options.include_usage` support with real token counts.
- OpenAI-compatible error envelope on all error paths.
- Graceful streaming error termination (error event + `data: [DONE]`).
- Graceful shutdown on SIGINT/SIGTERM with 10-second drain.
- Configurable request logging with log levels (debug, info, warn, error).
- 69 tests across 9 packages (unit, handler, golden, router integration).
- End-to-end smoke test script (`test/smoke.sh`).
- GitHub Actions CI pipeline with golangci-lint, go vet, test, and build.
- Multi-stage Dockerfile producing a ~3 MB distroless image.
- Makefile with cross-compilation targets (linux/amd64, linux/arm64, darwin/arm64, windows/amd64).
- Comprehensive README with feature matrix, usage examples, and comparison with 1min-relay.

[0.1.0]: https://github.com/lcmaerz/1min-proxy/releases/tag/v0.1.0
