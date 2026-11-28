# Nightcat

**An independent, lightweight reverse proxy for routing HTTP traffic to configured applications.**

Nightcat is an early, community-built project inspired by the idea of a friendlier, faster-moving alternative for small deployments. It is not part of, endorsed by, or affiliated with the Apache Software Foundation or Apache Tomcat.

> **Status: early development.** Review the security notes before exposing a deployment to the internet.

## Features

- Explicit path-based routes to configured HTTP or HTTPS upstreams
- Safe defaults: loopback listener, bounded header size, request header timeout, and hidden server headers
- Rejects private, loopback, link-local, and special-use upstream addresses by default
- Does not forward client IP or client-provided forwarding headers unless configured
- Read-only, non-root container with dropped Linux capabilities
- Health endpoint, graceful shutdown, weekly dependency update checks, and multi-architecture container publishing

## Quick start

Requires Go 1.27 or newer.

```sh
cp nightcat.example.json nightcat.json
```

Edit `nightcat.json` and set the route target to your application. When running directly on your computer, bind to `127.0.0.1:8080`. For a public upstream, set `allow_private_targets` to `false` (the secure default when omitted). The supplied JSON example targets the private `app` service from Compose and is intended for the Compose instructions below.

```sh
go run ./cmd/nightcat -config nightcat.json
```

Nightcat listens on `127.0.0.1:8080` by default, which is only reachable from the same machine. Test with `curl http://127.0.0.1:8080/`.

The supplied example is for local Docker networking and deliberately sets `allow_private_targets` to `true` so the proxy can reach the private `app` service. Use that setting only with trusted routes and an isolated network. The example listens on all interfaces inside its container; Compose publishes it on host loopback only.

The built-in status and welcome page is always available at [`/nightcat`](http://127.0.0.1:8080/nightcat), regardless of upstream routes.

## Docker Compose

```sh
Copy-Item nightcat.example.json nightcat.json
docker compose up --build -d
```

The sample Compose file binds Nightcat to localhost, serves the no-design Hello World page from `docs/hello-world`, and keeps the app on an internal Docker network. Replace the sample app with your own service and keep it off public ports. The deployment guide explains Cloudflare Tunnel and direct router port forwarding with HTTPS through Caddy.

## Configuration

See [`nightcat.example.json`](nightcat.example.json) for all options. `routes` are ordered Go `ServeMux` path patterns such as `/api/` or `/`; their `target` is fixed by the operator and cannot be supplied by a client. A target may include a base path.

| Setting | Default | Purpose |
| --- | --- | --- |
| `listen` | `127.0.0.1:8080` | Address Nightcat binds to |
| `read_header_timeout` | `5s` | Maximum time to receive request headers |
| `idle_timeout` | `60s` | Keep-alive connection idle timeout |
| `max_header_bytes` | `1048576` | Maximum request header size |
| `hide_server_header` | `true` | Remove the proxy server identity header |
| `forward_client_ip` | `false` | Send the direct peer IP as `X-Real-IP` upstream |
| `allow_private_targets` | `false` | Permit private/special-use upstream addresses |
| `health_token` | empty | Optional SHA-256 hex digest required as a Bearer token at `/healthz` |

Durations use Go duration syntax. Health tokens must be 64 hexadecimal characters; store the original token in your secret manager and put only its SHA-256 digest in config. An empty token leaves `/healthz` unauthenticated, so restrict that endpoint at the network edge if it is exposed. `/nightcat` is reserved for the built-in page and cannot be used as an upstream route.

## Origin privacy and security

Nightcat can avoid exposing an application's address in client-facing responses and can route public traffic through a proxy. A reverse proxy alone **cannot hide an origin that is still directly reachable**. Keep the application on a private network and configure its firewall/security group to accept traffic only from Nightcat. See [`SECURITY.md`](SECURITY.md) and the deployment guide in [`docs/deployment.md`](docs/deployment.md).

Nightcat does not provide TLS termination, authentication, a web application firewall, rate limiting, or automatic certificate management. Use a maintained edge proxy or load balancer for those functions. Do not treat header hiding as a substitute for firewall rules.

## Deploying

The repository includes CI and a GitHub Actions workflow that publishes `ghcr.io/asfnightly/nightcat` as a multi-architecture container when a `vX.Y.Z` tag is pushed. Follow [`docs/deployment.md`](docs/deployment.md) for Cloudflare Tunnel, router port forwarding, and host deployment instructions. Publishing a container does not provision a server: choose a host, configure DNS/TLS, and restrict origin ingress there.

For a quick public demo, Cloudflare's temporary Quick Tunnel can point at `http://localhost:8080`; for a stable hostname, use the included `cloudflared` Compose profile and a remotely managed tunnel token. The exact steps are in the deployment guide.

## Development

```sh
go run ./cmd/nightcat -config nightcat.json
go vet ./...
go build ./...
```

Please read [`CONTRIBUTING.md`](CONTRIBUTING.md) before opening a pull request. Security reports should follow [`SECURITY.md`](SECURITY.md).

## License

Nightcat is licensed under the MIT License. See [`LICENSE`](LICENSE).
