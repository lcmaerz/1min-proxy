# 1min-proxy

A lightweight, high-performance OpenAI-compatible API proxy for [1min.ai](https://1min.ai). Point any application that speaks the OpenAI API at this proxy, provide your 1min.ai API key, and get access to 100+ models from OpenAI, Anthropic, Google, Meta, Mistral, and others through a single unified interface.

Written in Go with zero runtime dependencies beyond the standard library and [tiktoken-go](https://github.com/pkoukk/tiktoken-go). Single static binary. ~3 MB container image.

## Why

1min.ai provides a single subscription that gives access to models from every major provider, but its API uses a proprietary schema. This proxy translates the standard OpenAI API format into 1min.ai's REST API, so tools like [LM Studio](https://lmstudio.ai), [Continue.dev](https://continue.dev), [Open WebUI](https://openwebui.com), [Cursor](https://cursor.sh), and any OpenAI SDK-based application work out of the box.

## Feature Matrix

### Supported Endpoints

| Endpoint | Method | Status |
|---|---|---|
| `/v1/chat/completions` | `POST` | **Full** -- text, vision, file attachments, streaming, tool use (emulated) |
| `/v1/images/generations` | `POST` | **Full** -- returns URL to generated image |
| `/v1/audio/speech` | `POST` | **Full** -- text-to-speech, multiple voices and formats |
| `/v1/audio/transcriptions` | `POST` | **Full** -- speech-to-text from uploaded audio |
| `/v1/models` | `GET` | **Full** -- dynamic list from upstream, cached with configurable TTL |
| `/v1/models/{model}` | `GET` | **Full** -- retrieve individual model details |
| `/v1/completions` | `POST` | Stub -- returns informative "not supported" error |
| `/v1/embeddings` | `POST` | Stub -- returns informative "not supported" error |
| `/healthz` | `GET` | **Full** -- liveness probe |
| `/readyz` | `GET` | **Full** -- readiness probe |

### Chat Completions Field Support

| Field | Status | Notes |
|---|---|---|
| `model` | **Forwarded** | Resolved and validated; rejects unknown models with `model_not_found` |
| `messages` | **Forwarded** | All roles (system, user, assistant, tool) with text, image_url, and file parts |
| `stream` | **Forwarded** | Full SSE translation with proper chunk sequencing |
| `temperature` | **Accepted** | Parsed and forwarded, but 1min.ai's native chat API silently ignores it (verified live) |
| `top_p` | **Accepted** | Parsed and forwarded, but silently ignored upstream |
| `max_tokens` | **Accepted** | Parsed and forwarded, but silently ignored upstream |
| `tools` | **Native or emulated** | Routed to 1min.ai's OpenAI-compatible endpoint (real tool calls) when the request is text-only; emulated on the native path when attachments or conversation headers are present |
| `stream_options` | **Supported** | `include_usage: true` emits a final usage chunk with token counts |
| `tool_choice` | **Native or ignored** | Forwarded on the compat path; ignored on the native path |
| `frequency_penalty` | Accepted | Silently ignored |
| `presence_penalty` | Accepted | Silently ignored |
| `logit_bias` | Accepted | Silently ignored |
| `logprobs` / `top_logprobs` | Accepted | Silently ignored |
| `n` | Accepted | Always produces 1 completion |
| `response_format` | **Native or ignored** | Forwarded when `CHAT_BACKEND=openai`; silently ignored on the native path |
| `seed` | Accepted | Silently ignored |
| `stop` | Accepted | Silently ignored |
| `user` | Accepted | Silently ignored |

"Accepted" fields are parsed without error so clients that send them don't break. They are not forwarded to the upstream API.

### Image Generation Field Support

| Field | Status | Notes |
|---|---|---|
| `model` | **Forwarded** | Validated; rejects `dall-e-*` (re-routed to default). Accepts `flux*`, `*midjourney*`, `stable-diffusion*`, `leonardo*`, `black-forest-labs/*` |
| `prompt` | **Forwarded** | Required |
| `n` | **Forwarded** | Number of images; values `<= 0` are normalized to 1 |
| `size` | **Forwarded** | `WxH` string (e.g. `1024x1024`); defaults to `1024x1024` |
| `response_format` | Accepted | Silently ignored; the proxy always returns `url` |
| `quality` | Accepted | Silently ignored |
| `style` | Accepted | Silently ignored |
| `user` | Accepted | Silently ignored |

Upstream image responses are always asset paths; the proxy resolves them to URLs of the form `https://api.1min.ai/<path>` (or returns the upstream `temporaryUrl` if present). To honor `response_format: b64_json` would require a separate fetch+base64 step that the proxy does not currently perform.

### Text-to-Speech Field Support (`/v1/audio/speech`)

| Field | Status | Notes |
|---|---|---|
| `model` | **Forwarded** | Validated; only `tts-1` and `tts-1-hd` are accepted |
| `input` | **Forwarded** | Required (max 4096 chars per upstream) |
| `voice` | **Forwarded** | Defaults to `alloy` if omitted |
| `response_format` | **Forwarded** | Defaults to `mp3`; see [Supported Audio Formats](#supported-audio-formats) |
| `speed` | **Forwarded** | 0.25 to 4.0; default 1.0 |
| `instructions` | Accepted | Silently ignored (not supported by upstream TTS model) |
| `seed` | Accepted | Silently ignored |

The response body is the raw audio bytes; the `Content-Type` header is set according to `response_format`.

### Speech-to-Text Field Support (`/v1/audio/transcriptions`)

| Field | Status | Notes |
|---|---|---|
| `model` | **Forwarded** | Validated; only `whisper-*` models are accepted; defaults to `whisper-1` |
| `file` | **Forwarded** | Required; multipart upload. See [Supported Audio Formats](#supported-audio-formats) for accepted MIME types |
| `response_format` | **Forwarded** | Defaults to `text`; one of `text`, `json`, `srt`, `vtt`, `verbose_json` (1min.ai) |
| `language` | **Forwarded** | Optional ISO-639-1 code (e.g. `en`, `fr`, `de`); auto-detected if omitted |
| `prompt` | **Forwarded** | Optional text prompt to guide transcription style |
| `temperature` | **Forwarded** | Optional 0–1 sampling temperature |
| `timestamp_granularities` | Accepted | Silently ignored; upstream has no segment-vs-word granularity control |

The proxy uploads the audio to 1min.ai's asset endpoint, then issues the STT request with the returned asset path. Maximum body size is `MAX_UPLOAD_BYTES` (default 50 MB).

### Supported Audio Formats

**STT input** (the `file` part's `Content-Type` must match one of these):

| Extension | `Content-Type` |
|---|---|
| `.mp3` | `audio/mpeg` |
| `.wav` | `audio/wav`, `audio/x-wav`, `audio/wave` |
| `.m4a` / `.mp4` | `audio/mp4` |
| `.webm` | `audio/webm` |

Unknown MIME types are rejected with 400. Browsers sending `application/octet-stream` (e.g. when the multipart part has no explicit type) will be rejected; configure the client to send a proper audio MIME type.

**TTS output** (the `Content-Type` of the response body):

| `response_format` | Response `Content-Type` |
|---|---|
| `mp3` (default) | `audio/mpeg` |
| `wav` | `audio/wav` |
| `aac` | `audio/aac` |
| `flac` | `audio/flac` |
| `opus` | `audio/opus` |
| `pcm` | `audio/L16` |

### Additional Capabilities

| Capability | Details |
|---|---|
| **Token counting** | Approximate `prompt_tokens` / `completion_tokens` / `total_tokens` via cl100k_base (tiktoken-go) |
| **Dynamic model catalog** | Fetched from 1min.ai's model enumeration API, cached per TTL, deduplicated across features |
| **Async media jobs** | Image generation and speech-to-text submit `async: true` upstream and poll `GET /api/results/{uuid}` internally, avoiding 1min.ai's gateway timeouts on slow jobs; clients still get a synchronous response. Timeouts via `IMAGE_ASYNC_TIMEOUT` / `STT_ASYNC_TIMEOUT` |
| **Native tool calling** | Text-only requests with `tools` are routed through 1min.ai's OpenAI-compatible `/openai/v1/chat/completions`, giving real `tool_calls` and streaming deltas; the native path keeps prompt-injection emulation for attachment requests |
| **Model allowlist** | `ALLOWED_MODELS` env var to restrict which models are exposed |
| **Strict model validation** | Unknown models return `404` with `model_not_found` code and actionable error message |
| **SSRF protection** | URL-based image inputs validated against private/internal IP ranges |
| **Conversation threading** | `X-Conversation-ID` and `X-Create-Conversation` headers for stateful chat |
| **CORS** | Configurable origin; see [CORS](#cors) for allowed and exposed headers |
| **Structured error responses** | All errors follow OpenAI's `{ "error": { "message", "type", "code", "param" } }` format |
| **Graceful streaming errors** | Error paths always terminate with an error event + `data: [DONE]` |
| **Request logging** | Configurable log levels: `debug`, `info`, `warn`, `error` |
| **Health probes** | `/healthz` (always 200) and `/readyz` (TCP-dials upstream with 2s timeout) |
| **Graceful shutdown** | SIGINT/SIGTERM with 10s drain |

## Quick Start

### Prerequisites

- Go 1.22+ (for building from source)
- A [1min.ai](https://1min.ai) API key

### Build and Run

```bash
# Clone
git clone https://github.com/lcmaerz/1min-proxy.git
cd 1min-proxy

# Build
make build

# Run
./bin/1min-proxy
```

The proxy starts on `http://localhost:8080` by default.

### Configure Your Client

Set your OpenAI-compatible client to:

| Setting | Value |
|---|---|
| Base URL | `http://localhost:8080/v1` |
| API Key | Your 1min.ai API key |

The proxy translates `Authorization: Bearer <key>` into 1min.ai's `API-KEY: <key>` header automatically.

### Docker

```bash
# Build image
docker build -t 1min-proxy .

# Run
docker run -p 8080:8080 1min-proxy
```

The image is based on `distroless/static` and contains only the static binary (~3 MB).

### Cross-Platform Binaries

```bash
make build-all
# Outputs to dist/:
#   1min-proxy-linux-amd64
#   1min-proxy-linux-arm64
#   1min-proxy-darwin-arm64
#   1min-proxy-windows-amd64.exe
```

### GitHub release (manual one-shot)

To publish the same four binaries to a **GitHub Release** (with `main.version` set to the tag): push an annotated or lightweight tag, then run **Actions → Release (manual) → Run workflow** and enter that tag (e.g. `v0.1.2`). The job runs `go vet`, `go test`, `make build-all VERSION=<tag>`, then creates or updates the release and uploads the binaries plus `checksums-sha256.txt`. The workflow sets `permissions: contents: write` so `GITHUB_TOKEN` can manage releases—see the comment block at the top of `.github/workflows/release-manual.yml` if uploads fail with 403.

## Configuration

All configuration is through environment variables. No config files required.

| Variable | Default | Description |
|---|---|---|
| `LISTEN_ADDR` | `:8080` | Address and port to listen on |
| `UPSTREAM_BASE_URL` | `https://api.1min.ai` | 1min.ai API base URL |
| `REQUEST_TIMEOUT` | `120s` | Timeout for upstream requests (Go duration: `30s`, `2m`, `1h30m`, …) |
| `MAX_UPLOAD_BYTES` | `52428800` | Maximum upload size in bytes (default 50 MB). Used for chat image bodies, TTS, and STT multipart |
| `CORS_ORIGIN` | `*` | CORS `Access-Control-Allow-Origin` value |
| `LOG_LEVEL` | `info` | Log verbosity: `debug`, `info`, `warn`, `error` |
| `DEFAULT_CHAT_MODEL` | `gpt-4o-mini` | Model used when `model` field is omitted from chat requests |
| `DEFAULT_IMAGE_MODEL` | `black-forest-labs/flux-dev` | Model used when `model` field is omitted from image requests |
| `MODEL_CACHE_TTL` | `5m` | Duration to cache the dynamic model catalog |
| `CHAT_BACKEND` | `auto` | `auto` routes text-only `tools` requests to `/openai/v1`; `native` always uses the native chat API (emulated tools); `openai` always uses `/openai/v1` when there are no attachments |
| `IMAGE_ASYNC_TIMEOUT` | `5m` | Max time to wait for an async image job to finish before returning 504 |
| `STT_ASYNC_TIMEOUT` | `15m` | Max time to wait for an async transcription job to finish before returning 504 |
| `ALLOWED_MODELS` | *(empty)* | Comma-separated model IDs to expose; all others are hidden |
| `TIKTOKEN_CACHE_DIR` | *(OS temp)* | Directory for cached tokenizer data files |

Invalid `REQUEST_TIMEOUT`, `MODEL_CACHE_TTL`, `IMAGE_ASYNC_TIMEOUT`, or `STT_ASYNC_TIMEOUT` values cause the proxy to exit at startup. `MAX_UPLOAD_BYTES` must be a positive integer.

### CORS

Preflight (`OPTIONS`) responses include `Access-Control-Allow-Methods: GET, POST, OPTIONS` and `Access-Control-Max-Age: 86400`. Allowed request headers (`Access-Control-Allow-Headers`) are exactly: `Authorization`, `Content-Type`, `X-Conversation-ID`, `X-Create-Conversation`, `User-Agent` — `User-Agent` is included so browsers that advertise it on cross-origin requests do not fail preflight. Exposed response headers (`Access-Control-Expose-Headers`): `X-Conversation-ID` only.

## Usage Examples

### cURL

```bash
# Chat completion
curl http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer YOUR_1MIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-4o-mini",
    "messages": [{"role": "user", "content": "Hello!"}]
  }'

# Streaming
curl http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer YOUR_1MIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "claude-3-sonnet",
    "stream": true,
    "messages": [{"role": "user", "content": "Write a haiku about proxies"}]
  }'

# Vision: image URL
curl http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer YOUR_1MIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-4o-mini",
    "messages": [{
      "role": "user",
      "content": [
        {"type": "text", "text": "What is in this image?"},
        {"type": "image_url", "image_url": {"url": "https://example.com/cat.jpg"}}
      ]
    }]
  }'

# Tool calling (emulated)
curl http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer YOUR_1MIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-4o-mini",
    "messages": [{"role": "user", "content": "What is the weather in Paris?"}],
    "tools": [{
      "type": "function",
      "function": {
        "name": "get_weather",
        "description": "Get the current weather for a city",
        "parameters": {
          "type": "object",
          "properties": {"city": {"type": "string"}},
          "required": ["city"]
        }
      }
    }]
  }'

# Image generation
curl http://localhost:8080/v1/images/generations \
  -H "Authorization: Bearer YOUR_1MIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "black-forest-labs/flux-dev",
    "prompt": "A cat wearing a space helmet"
  }'

# Text-to-speech
curl http://localhost:8080/v1/audio/speech \
  -H "Authorization: Bearer YOUR_1MIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "tts-1",
    "input": "Hello, world!",
    "voice": "alloy",
    "response_format": "mp3"
  }' \
  --output speech.mp3

# Speech-to-text (with language and prompt hints)
curl http://localhost:8080/v1/audio/transcriptions \
  -H "Authorization: Bearer YOUR_1MIN_API_KEY" \
  -F file=@recording.mp3 \
  -F model=whisper-1 \
  -F language=en \
  -F prompt="Technical discussion about distributed systems." \
  -F temperature=0 \
  -F response_format=verbose_json

# List models
curl http://localhost:8080/v1/models
```

### Python (OpenAI SDK)

```python
from openai import OpenAI

client = OpenAI(
    base_url="http://localhost:8080/v1",
    api_key="YOUR_1MIN_API_KEY",
)

response = client.chat.completions.create(
    model="gpt-4o-mini",
    messages=[{"role": "user", "content": "Hello!"}],
)
print(response.choices[0].message.content)

# Streaming
stream = client.chat.completions.create(
    model="claude-3-sonnet",
    stream=True,
    messages=[{"role": "user", "content": "Write a haiku about proxies"}],
)
for chunk in stream:
    if chunk.choices[0].delta.content:
        print(chunk.choices[0].delta.content, end="")
print()

# Speech-to-text with language hint
with open("recording.mp3", "rb") as f:
    transcript = client.audio.transcriptions.create(
        model="whisper-1",
        file=f,
        language="en",
        prompt="Technical discussion about distributed systems.",
    )
print(transcript.text)
```

### JavaScript/TypeScript (OpenAI SDK)

```typescript
import OpenAI from "openai";
import fs from "fs";

const client = new OpenAI({
  baseURL: "http://localhost:8080/v1",
  apiKey: "YOUR_1MIN_API_KEY",
});

const response = await client.chat.completions.create({
  model: "claude-3-sonnet",
  messages: [{ role: "user", content: "Hello!" }],
});
console.log(response.choices[0].message.content);

// Speech-to-text
const transcription = await client.audio.transcriptions.create({
  file: fs.createReadStream("recording.mp3"),
  model: "whisper-1",
  language: "en",
});
console.log(transcription.text);
```

## How It Works

```
┌──────────────┐     OpenAI API      ┌─────────────┐     1min.ai API     ┌─────────────┐
│  Your App /  │ ──────────────────> │  1min-proxy  │ ─────────────────> │   1min.ai   │
│  LM Studio / │ <────────────────── │              │ <───────────────── │   Upstream  │
│  Any Client  │   OpenAI Response   │  :8080       │   Proprietary SSE  │             │
└──────────────┘                     └─────────────┘                     └─────────────┘
```

**Request path (chat):**

1. Client sends a standard OpenAI API request
2. Proxy validates auth (`Authorization: Bearer …`), model, and request body
3. Messages are flattened into 1min.ai's prompt format (with role labels)
4. Image/file attachments are uploaded to 1min.ai's asset API
5. Request is forwarded to `/api/chat-with-ai` with `type: UNIFY_CHAT_WITH_AI`
6. Response (SSE or JSON) is translated back to OpenAI format
7. Token counts are computed (cl100k_base) and included in the `usage` field

**Streaming translation:**

| 1min.ai SSE Event | OpenAI Chunk |
|---|---|
| *(first)* | `delta.role: "assistant"` |
| `event: content` | `delta.content: "..."` |
| `event: result` | `delta.content: "..."` |
| `event: error` | Error envelope + `data: [DONE]` |
| `event: done` | `finish_reason: "stop"` + `data: [DONE]` |

When `tools` is set in the request, the proxy buffers all upstream chunks and emits a single tool-call chunk at the end (after attempting JSON extraction from the full text). 1min.ai does not stream tool calls incrementally.

### Error response format

All errors use the OpenAI error envelope shape so OpenAI client SDKs can parse them unchanged:

```json
{
  "error": {
    "message": "The model `gpt-99` does not exist or you do not have access to it. Use GET /v1/models to list available models.",
    "type": "invalid_request_error",
    "param": "model",
    "code": "model_not_found"
  }
}
```

Common `code` values: `model_not_found` (404), `endpoint_not_found` (404, for the `/v1/completions` and `/v1/embeddings` stubs), `authentication_error` (401, for missing/invalid Bearer), `invalid_request_error` (400, default), `rate_limit_error` (429, mapped from upstream 429), `api_error` (5xx, mapped from upstream 5xx). Streaming errors always terminate with an error event followed by `data: [DONE]`.

## Comparison with 1min-relay

[1min-relay](https://github.com/kokofixcomputers/1min-relay) is a Python/Flask-based relay for the same purpose. Here is a detailed comparison:

| Capability | 1min-proxy (this project) | 1min-relay |
|---|---|---|
| **Language** | Go 1.22 | Python 3 (Flask + Waitress) |
| **Binary size** | ~3 MB static binary | Requires Python runtime + pip deps |
| **Endpoints** | 10 routes (chat, images, audio/speech, audio/transcriptions, models, models/{id}, completions stub, embeddings stub, healthz, readyz) | 3 routes (chat, images, models) |
| **Audio TTS** | Yes | No |
| **Audio STT** | Yes (with `language`/`prompt`/`temperature` forward) | No |
| **Model list** | Dynamic from `GET /models?feature=...` with TTL cache | Hardcoded ~34 models |
| **Model retrieve** | `GET /v1/models/{id}` | No |
| **Model validation** | Strict -- rejects unknown models with `model_not_found` | Passes any string to upstream |
| **Model allowlist** | `ALLOWED_MODELS` env var | No |
| **1min.ai API version** | Modern `UNIFY_CHAT_WITH_AI` via `/api/chat-with-ai` | Deprecated `CHAT_WITH_AI` / `CHAT_WITH_IMAGE` via `/api/features` |
| **SSE streaming** | Full structured parser (content/result/done/error events) | `iter_content(chunk_size=1024)` raw byte splitting |
| **Stream role chunk** | Yes (`delta.role: "assistant"` as first chunk) | No |
| **Stream finish_reason** | `"stop"` or `"tool_calls"` | Not emitted |
| **Stream `[DONE]`** | Always emitted, including on error paths | Not emitted |
| **Stream `include_usage`** | Yes, with real token counts | No |
| **Vision (images in chat)** | Yes, via asset upload (base64 + URL) | Yes, via base64 upload |
| **File attachments** | Yes (`input_file` / `file` content parts) | No |
| **Tool / function calling** | Emulated (prompt injection + response parsing) | No |
| **Token counting** | Approximate via tiktoken cl100k_base | Approximate via tiktoken |
| **Conversation threading** | `X-Conversation-ID` / `X-Create-Conversation` headers | No |
| **SSRF protection** | Yes (`internal/safenet` blocks private IPs) | No |
| **CORS** | Configurable origin, proper preflight handling | Basic `*` |
| **Error format** | Full OpenAI error envelope (`message`, `type`, `code`, `param`) | Partial |
| **Auth** | `Bearer` to `API-KEY` translation | `Bearer` to `API-KEY` translation |
| **Configuration** | 11 env vars, all with sensible defaults | 2 env vars |
| **Health checks** | `/healthz`, `/readyz` | No |
| **Test suite** | 170+ tests across 13 packages (unit, handler, golden, router integration) | No tests |
| **CI** | GitHub Actions (vet + test + build) | No |
| **Container** | Multi-stage Dockerfile, distroless base | Dockerfile with Python base |
| **Cross-compilation** | `make build-all` (linux/amd64, linux/arm64, darwin/arm64, windows/amd64) | N/A |
| **Rate limiting** | Not built in (designed for edge/reverse proxy) | Memcached-based |

### When to use which

- **Use 1min-proxy** if you want broad endpoint coverage (chat, images, TTS, STT), proper streaming semantics, strict model validation, tool calling, a production-grade deployment story, or need to point sophisticated OpenAI-compatible applications at it.
- **Use 1min-relay** if you need a quick Python prototype with Memcached rate limiting and don't need audio endpoints or streaming fidelity.

## Model Behavior

- `GET /v1/models` returns all models available from 1min.ai, fetched dynamically and cached per `MODEL_CACHETTL`.
- If `model` is omitted from a request, the configured default is used.
- If an explicit `model` is provided but not recognized, the proxy returns a `404` with `code: "model_not_found"`, the requested model name, and a hint to use `GET /v1/models`.
- The proxy never silently falls back to a default when an explicit model is given.
- When `ALLOWED_MODELS` is set, only listed models appear in the catalog and are accepted by requests.
- Static model allowlists per endpoint (evaluated after the catalog check):
  - **Chat**: any model matching a known prefix (`gpt-`, `o1-`/`o3-`/`o4-`, `claude-`, `gemini-`, `llama-`, `mistral-`/`codestral-`, `deepseek-`, `qwen`, `command-`, `phi-`, `nova-`, `jamba-`, `dbrx`) or containing `/`. The OpenAI `code-` prefix is stripped.
  - **Image**: `flux*`, `*midjourney*`, `stable-diffusion*`, `leonardo*`, `black-forest-labs/*`. `dall-e-*` is rejected.
  - **TTS**: only `tts-1` and `tts-1-hd`.
  - **STT**: only `whisper-*` (defaults to `whisper-1`).

## Conversation Threading

The proxy is stateless by default. For multi-turn conversations using 1min.ai's conversation memory:

```bash
# Create a conversation and get the ID back
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer YOUR_KEY" \
  -H "X-Create-Conversation: true" \
  -H "Content-Type: application/json" \
  -d '{"model":"gpt-4o-mini","messages":[{"role":"user","content":"Hi"}]}'
# Response header: X-Conversation-ID: conv-abc123

# Continue the conversation
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer YOUR_KEY" \
  -H "X-Conversation-ID: conv-abc123" \
  -H "Content-Type: application/json" \
  -d '{"model":"gpt-4o-mini","messages":[{"role":"user","content":"What did I just say?"}]}'
```

`X-Create-Conversation` accepts `1`, `true`, `yes`, or `on` (case-insensitive). The new conversation id is returned in the `X-Conversation-ID` response header.

## Testing

```bash
# Unit and integration tests (170+ tests across 13 packages)
make test

# Static analysis
make vet

# Smoke tests against a running proxy (requires curl + jq)
export API_KEY=your_1min_ai_key
bash test/smoke.sh
```

The test suite includes:
- **Unit tests** for token counting, model resolution, SSE parsing, error formatting, SSRF validation, UUID generation, env-driven config loading, asset URL helpers
- **Handler tests** for each endpoint (non-streaming, streaming, vision, file attachments, conversation creation, auth rejection, model rejection, STT field forwarding, audio format detection)
- **Golden tests** validating exact OpenAI response shapes (JSON structure, field presence, streaming chunk sequence)
- **Router integration tests** exercising the full middleware stack (CORS, logging, auth, routing)
- **Smoke tests** for end-to-end verification against a live proxy

## Project Structure

```
cmd/proxy/              Entry point (process wiring, signal handling)
internal/
  assets/               Image/file upload to 1min.ai asset API
  auth/                 Bearer token extraction
  catalog/              Dynamic model catalog with TTL caching and allowlist
  config/               Environment variable configuration
  errors/               OpenAI-compatible error response helpers (package alias: apierrors)
  handlers/             HTTP handler functions for each endpoint
  http/                 Router, CORS middleware, request logger (package alias: proxyhttp)
  onemin/               1min.ai API client (chat, assets, conversations, models)
  openai/               OpenAI request/response type definitions
  safenet/              SSRF protection for URL-based inputs
  stream/               SSE consumer and OpenAI chunk writer
  tokens/               Approximate token counting (tiktoken-go)
  transform/            Message flattening, model resolution, tool call extraction
  util/                 UUID generation
test/
  smoke.sh              End-to-end smoke test script
```

Each `internal/` package has an architecture note in its `codemap.md` (see `codemap.md` at the repo root for the directory map).

## Production Deployment

- Run behind a reverse proxy (nginx, Caddy, Envoy, Traefik) for TLS termination
- Pin `CORS_ORIGIN` to trusted origins (do not leave `*` on public deployments)
- Apply rate limits and request size limits at the edge
- Use `/healthz` and `/readyz` for container orchestration probes
- Set `LOG_LEVEL=warn` or `LOG_LEVEL=error` for production to reduce log volume
- Set `TIKTOKEN_CACHE_DIR` to a persistent volume to avoid re-downloading tokenizer data on restarts
- Set `MAX_UPLOAD_BYTES` to match the largest audio file your clients upload (default 50 MB)

## Known Limitations

- **Tool calling depends on the backend** -- text-only requests with `tools` go through 1min.ai's OpenAI-compatible endpoint and get native tool calls. Requests with image/file attachments or conversation headers stay on the native path, where tool definitions are injected into the prompt and responses are parsed for JSON tool call structures (best-effort). Streaming tool calls on the native path are buffered before emission.
- **Token counts are approximate** -- the cl100k_base encoding is used for all models regardless of provider. Counts will be close for OpenAI models and approximate for others. Real token counts and `*_tokens_details` (cached/reasoning) are not available because 1min.ai does not return usage metadata.
- **No native function calling on the native path** -- 1min.ai's native chat API (`/api/chat-with-ai`) does not expose tool calling; the proxy uses its OpenAI-compatible endpoint (`/openai/v1`) for that when possible (see `CHAT_BACKEND`).
- **Single completion only** -- the `n` parameter is accepted but always produces exactly 1 completion.
- **No system fingerprint** -- OpenAI's `system_fingerprint` field is omitted from responses because 1min.ai does not emit one.
- **Image `b64_json` response format not supported** -- 1min.ai always returns asset paths; the proxy always returns `url`.
- **TTS does not support `instructions` or `seed`** -- 1min.ai's OpenAI TTS model only accepts `text`/`voice`/`response_format`/`speed`. The ElevenLabs and Qwen3 TTS models on 1min.ai are not exposed by this proxy.
- **Sampling parameters are ignored upstream** -- `temperature`, `top_p`, and `max_tokens` are parsed and forwarded, but 1min.ai's native chat API discards them (verified live: `temperature: 99, top_p: 99, max_tokens: 1` returns the full completion). They are accepted so OpenAI clients do not break.
- **STT does not support `timestamp_granularities`** -- silently ignored. Use `response_format=verbose_json` to receive per-segment timestamps.

## License

MIT
