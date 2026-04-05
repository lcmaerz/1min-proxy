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
| `temperature` | **Forwarded** | Passed to upstream |
| `top_p` | **Forwarded** | Passed to upstream |
| `max_tokens` | **Forwarded** | Passed to upstream |
| `tools` | **Emulated** | Definitions injected into prompt; responses parsed for tool calls |
| `stream_options` | **Supported** | `include_usage: true` emits a final usage chunk with token counts |
| `tool_choice` | Accepted | Silently ignored (no upstream equivalent) |
| `frequency_penalty` | Accepted | Silently ignored |
| `presence_penalty` | Accepted | Silently ignored |
| `logit_bias` | Accepted | Silently ignored |
| `logprobs` / `top_logprobs` | Accepted | Silently ignored |
| `n` | Accepted | Always produces 1 completion |
| `response_format` | Accepted | Silently ignored |
| `seed` | Accepted | Silently ignored |
| `stop` | Accepted | Silently ignored |
| `user` | Accepted | Silently ignored |

"Accepted" fields are parsed without error so clients that send them don't break. They are not forwarded to the upstream API.

### Additional Capabilities

| Capability | Details |
|---|---|
| **Token counting** | Approximate `prompt_tokens` / `completion_tokens` / `total_tokens` via cl100k_base (tiktoken-go) |
| **Dynamic model catalog** | Fetched from 1min.ai's model enumeration API, cached per TTL, deduplicated across features |
| **Model allowlist** | `ALLOWED_MODELS` env var to restrict which models are exposed |
| **Strict model validation** | Unknown models return `404` with `model_not_found` code and actionable error message |
| **SSRF protection** | URL-based image inputs validated against private/internal IP ranges |
| **Conversation threading** | `X-Conversation-ID` and `X-Create-Conversation` headers for stateful chat |
| **CORS** | Configurable origin; see [Configuration](#configuration) for allowed and exposed headers |
| **Structured error responses** | All errors follow OpenAI's `{ "error": { "message", "type", "code", "param" } }` format |
| **Graceful streaming errors** | Error paths always terminate with an error event + `data: [DONE]` |
| **Request logging** | Configurable log levels: `debug`, `info`, `warn`, `error` |

## Quick Start

### Prerequisites

- Go 1.22+ (for building from source)
- A [1min.ai](https://1min.ai) API key

### Build and Run

```bash
# Clone
git clone https://github.com/maerzlc/1min-proxy.git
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
| `REQUEST_TIMEOUT` | `120s` | Timeout for upstream requests |
| `MAX_UPLOAD_BYTES` | `52428800` | Maximum upload size (default 50 MB) |
| `CORS_ORIGIN` | `*` | CORS `Access-Control-Allow-Origin` value |
| `LOG_LEVEL` | `info` | Log verbosity: `debug`, `info`, `warn`, `error` |

**CORS headers (browser clients):** preflight (`OPTIONS`) responses include `Access-Control-Allow-Methods: GET, POST, OPTIONS` and `Access-Control-Max-Age: 86400`. Allowed request headers (`Access-Control-Allow-Headers`) are exactly: `Authorization`, `Content-Type`, `X-Conversation-ID`, `X-Create-Conversation`, `User-Agent` — `User-Agent` is included so browsers that advertise it on cross-origin requests do not fail preflight. Exposed response headers (`Access-Control-Expose-Headers`): `X-Conversation-ID` only.
| `DEFAULT_CHAT_MODEL` | `gpt-4o-mini` | Model used when `model` field is omitted from chat requests |
| `DEFAULT_IMAGE_MODEL` | `black-forest-labs/flux-schnell` | Model used when `model` field is omitted from image requests |
| `MODEL_CACHE_TTL` | `5m` | Duration to cache the dynamic model catalog |
| `ALLOWED_MODELS` | *(empty)* | Comma-separated model IDs to expose; all others are hidden |
| `TIKTOKEN_CACHE_DIR` | *(OS temp)* | Directory for cached tokenizer data files |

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

# List models
curl http://localhost:8080/v1/models

# Generate image
curl http://localhost:8080/v1/images/generations \
  -H "Authorization: Bearer YOUR_1MIN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "black-forest-labs/flux-schnell",
    "prompt": "A cat wearing a space helmet"
  }'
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
```

### JavaScript/TypeScript (OpenAI SDK)

```typescript
import OpenAI from "openai";

const client = new OpenAI({
  baseURL: "http://localhost:8080/v1",
  apiKey: "YOUR_1MIN_API_KEY",
});

const response = await client.chat.completions.create({
  model: "claude-3-sonnet",
  messages: [{ role: "user", content: "Hello!" }],
});
console.log(response.choices[0].message.content);
```

## How It Works

```
┌──────────────┐     OpenAI API      ┌─────────────┐     1min.ai API     ┌─────────────┐
│  Your App /  │ ──────────────────> │  1min-proxy  │ ─────────────────> │   1min.ai   │
│  LM Studio / │ <────────────────── │              │ <───────────────── │   Upstream  │
│  Any Client  │   OpenAI Response   │  :8080       │   Proprietary SSE  │             │
└──────────────┘                     └─────────────┘                     └─────────────┘
```

**Request path:**
1. Client sends a standard OpenAI API request
2. Proxy validates auth, model, and request body
3. Messages are flattened into 1min.ai's prompt format (with role labels)
4. Image/file attachments are uploaded to 1min.ai's asset API
5. Request is forwarded to `/api/chat-with-ai` with `type: UNIFY_CHAT_WITH_AI`
6. Response (SSE or JSON) is translated back to OpenAI format
7. Token counts are computed and included in the `usage` field

**Streaming translation:**

| 1min.ai SSE Event | OpenAI Chunk |
|---|---|
| *(first)* | `delta.role: "assistant"` |
| `event: content` | `delta.content: "..."` |
| `event: result` | `delta.content: "..."` |
| `event: error` | Error envelope + `data: [DONE]` |
| `event: done` | `finish_reason: "stop"` + `data: [DONE]` |

## Comparison with 1min-relay

[1min-relay](https://github.com/kokofixcomputers/1min-relay) is a Python/Flask-based relay for the same purpose. Here is a detailed comparison:

| Capability | 1min-proxy (this project) | 1min-relay |
|---|---|---|
| **Language** | Go 1.22 | Python 3 (Flask + Waitress) |
| **Binary size** | ~3 MB static binary | Requires Python runtime + pip deps |
| **Endpoints** | 10 routes (chat, images, audio/speech, audio/transcriptions, models, models/{id}, completions stub, embeddings stub, healthz, readyz) | 3 routes (chat, images, models) |
| **Audio TTS** | Yes | No |
| **Audio STT** | Yes | No |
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
| **Test suite** | 69 tests across 9 packages (unit, golden, integration, router) | No tests |
| **CI** | GitHub Actions (vet + test + build) | No |
| **Container** | Multi-stage Dockerfile, distroless base | Dockerfile with Python base |
| **Cross-compilation** | `make build-all` (linux/amd64, linux/arm64, darwin/arm64, windows/amd64) | N/A |
| **Rate limiting** | Not built in (designed for edge/reverse proxy) | Memcached-based |

### When to use which

- **Use 1min-proxy** if you want broad endpoint coverage (chat, images, TTS, STT), proper streaming semantics, strict model validation, tool calling, a production-grade deployment story, or need to point sophisticated OpenAI-compatible applications at it.
- **Use 1min-relay** if you need a quick Python prototype with Memcached rate limiting and don't need audio endpoints or streaming fidelity.

## Model Behavior

- `GET /v1/models` returns all models available from 1min.ai, fetched dynamically and cached per `MODEL_CACHE_TTL`.
- If `model` is omitted from a request, the configured default is used.
- If an explicit `model` is provided but not recognized, the proxy returns a `404` with `code: "model_not_found"`, the requested model name, and a hint to use `GET /v1/models`.
- The proxy never silently falls back to a default when an explicit model is given.
- When `ALLOWED_MODELS` is set, only listed models appear in the catalog and are accepted by requests.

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

## Testing

```bash
# Unit and integration tests (69 tests across 9 packages)
make test

# Static analysis
make vet

# Smoke tests against a running proxy (requires curl + jq)
export API_KEY=your_1min_ai_key
bash test/smoke.sh
```

The test suite includes:
- **Unit tests** for token counting, model resolution, SSE parsing, error formatting, SSRF validation
- **Handler tests** for each endpoint (non-streaming, streaming, vision, file attachments, conversation creation, auth rejection, model rejection)
- **Golden tests** validating exact OpenAI response shapes (JSON structure, field presence, streaming chunk sequence)
- **Router integration tests** exercising the full middleware stack (CORS, logging, auth, routing)
- **Smoke tests** for end-to-end verification against a live proxy

## Project Structure

```
cmd/proxy/              Entry point
internal/
  assets/               Image/file upload to 1min.ai asset API
  auth/                 Bearer token extraction
  catalog/              Dynamic model catalog with caching and allowlist
  config/               Environment variable configuration
  errors/               OpenAI-compatible error response helpers
  handlers/             HTTP handler functions for each endpoint
  http/                 Router, CORS middleware, request logger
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

## Production Deployment

- Run behind a reverse proxy (nginx, Caddy, Envoy, Traefik) for TLS termination
- Pin `CORS_ORIGIN` to trusted origins (do not leave `*` on public deployments)
- Apply rate limits and request size limits at the edge
- Use `/healthz` and `/readyz` for container orchestration probes
- Set `LOG_LEVEL=warn` or `LOG_LEVEL=error` for production to reduce log volume
- Set `TIKTOKEN_CACHE_DIR` to a persistent volume to avoid re-downloading tokenizer data on restarts

## Known Limitations

- **Tool calling is emulated** -- tool definitions are injected into the prompt and responses are parsed for JSON tool call structures. This is best-effort and depends on model cooperation.
- **Token counts are approximate** -- the cl100k_base encoding is used for all models regardless of provider. Counts will be close for OpenAI models and approximate for others.
- **No native function calling** -- 1min.ai's API does not expose native function/tool calling, so the proxy simulates it.
- **Single completion only** -- the `n` parameter is accepted but always produces exactly 1 completion.

## License

MIT
