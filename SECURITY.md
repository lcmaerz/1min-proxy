# Security Policy

## Reporting a Vulnerability

If you discover a security vulnerability in this project, please report it responsibly.

**Do not open a public GitHub issue for security vulnerabilities.**

Instead, please email the maintainer directly or use GitHub's private vulnerability reporting feature under the Security tab of this repository.

Include:
- A description of the vulnerability
- Steps to reproduce
- Potential impact
- Suggested fix (if any)

You should receive an acknowledgment within 48 hours.

## Scope

This proxy handles API keys in transit (from client to 1min.ai). The following security measures are in place:

- **No secrets stored on disk** -- API keys are extracted from request headers and forwarded upstream; they are never logged or persisted.
- **SSRF protection** -- URL-based image inputs are validated against private and internal IP ranges before any fetch is made (`internal/safenet`).
- **No default credentials** -- The proxy requires a valid 1min.ai API key in every request.
- **Minimal container image** -- The Docker image uses `distroless/static` with a `nonroot` user; no shell, no package manager.
- **Dependency hygiene** -- Only three external Go modules (tiktoken-go, regexp2, uuid). Dependencies are pinned in `go.sum`.

## Best Practices for Operators

- Run behind a TLS-terminating reverse proxy (nginx, Caddy, Envoy, Traefik).
- Set `CORS_ORIGIN` to your specific domain(s); do not use `*` in production.
- Apply rate limiting at the edge.
- Do not expose the proxy directly to the public internet without authentication at the ingress layer.
- Use `ALLOWED_MODELS` to restrict which models are available if needed.
- Review `LOG_LEVEL` -- at `debug` level, request bodies may appear in logs.
