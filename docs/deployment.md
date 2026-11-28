# Deployment guide

This guide describes the boundary between Nightcat and your application. It does not provision cloud infrastructure for you.

## 1. Choose an edge

For internet-facing traffic, use a maintained TLS edge such as Caddy, nginx, or a cloud load balancer. The edge owns public ports 80/443 and obtains/renews certificates. Bind Nightcat to a private interface or loopback and permit only the edge to reach it. A common same-host layout is:

```text
Internet -- HTTPS --> TLS edge -- private HTTP --> Nightcat -- private network --> application
```

Configure Nightcat routes to point at the application's private DNS name/address. Set `allow_private_targets` to `true` only if all configured targets are trusted and the proxy has network-level egress restrictions. Never expose a generic proxy that accepts destinations from users.

## 2. Create a config

Copy `nightcat.example.json` to `nightcat.json`, which is excluded from the Docker build context. Set a loopback or private listener, fixed upstream routes, and the smallest set of enabled forwarding headers. Keep `forward_client_ip` disabled unless the application needs the direct client address.

If the health endpoint can be reached by untrusted users, generate a random token and store its SHA-256 digest in the config. For example, on a machine with OpenSSL:

```sh
openssl rand -hex 32
```

Hash the token with SHA-256 and set that digest as `health_token`. Send the original value in `Authorization: Bearer <token>`. Prefer keeping the health endpoint on a private management network.

## 3. Container deployment

Build and run with Compose:

```sh
cp nightcat.example.json nightcat.json
docker compose up --build -d
docker compose logs -f nightcat
```

Before production, replace the sample `app` service, define resource limits and log handling, pin images to reviewed versions/digests, and place the TLS edge on the same private network. The included sample publishes Nightcat on host loopback only. Do not change it to `0.0.0.0:8080` unless a firewall restricts access.

## 4. Keep the origin private

DNS for the public hostname should point to the TLS edge, never to the application origin. On the origin host or cloud network:

- Block inbound application ports from the public internet.
- Allow application traffic only from Nightcat's private address/network.
- Allow Nightcat traffic only from the trusted TLS edge where practical.
- Keep management ports private and use key-based, restricted administration.
- Remove stale DNS records; inspect redirects, error pages, certificate transparency records, and application-generated links for accidental origin disclosure.

If the application was previously exposed, rotate its public IP where possible. A proxy cannot conceal an origin IP that clients can still connect to directly.

## 5. Release container

The GitHub Actions workflow publishes `ghcr.io/uwudiller/nightcat:<tag>` for `linux/amd64` and `linux/arm64` when a version tag like `v1.0.0` is pushed. It uses the repository's `GITHUB_TOKEN`; no registry password is stored in the repository. Review CI and the image before deploying. Pull by version tag or immutable digest, not `latest`, for repeatable deployments.

This workflow publishes an image to GitHub Container Registry. It does not log into a server or deploy to a hosting provider. A live deployment also needs a host, DNS, TLS, firewall rules, and platform credentials. Add a provider-specific deployment workflow only after choosing that infrastructure, keeping credentials in GitHub Actions secrets or the provider's secret manager.

## 6. Verify after deployment

- Confirm HTTPS works and HTTP redirects to HTTPS at the edge.
- Confirm the application is unreachable through its origin address from an external network.
- Confirm only configured paths reach the intended upstream.
- Confirm response headers and redirects do not disclose internal addresses or software versions.
- Confirm `/healthz` is private or token-protected.
- Review logs and alerts, and keep Go, container base images, Nightcat, the edge, and application dependencies updated.
