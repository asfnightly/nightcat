# Security policy

Nightcat is a small reverse proxy and should be placed behind a firewall and an edge TLS terminator such as Caddy, nginx, or a cloud load balancer. Please report vulnerabilities privately through GitHub's **Report a vulnerability** feature for this repository. Do not publish an exploit before a fix is available.

## Origin IP privacy

A reverse proxy can keep the application origin address out of ordinary client-facing DNS and response headers. It cannot make an origin private if the origin remains reachable directly. For meaningful protection:

1. Put the proxy on a public edge with HTTPS.
2. Bind the application to a private network or private address.
3. Firewall the origin so only the proxy can connect to it. For cloud hosting, allow only the proxy's fixed egress addresses or use a private network/tunnel.
4. Remove old DNS records and check historical DNS, application redirects, error pages, and response headers for origin leaks.
5. If an origin was already public, consider rotating its address.

The Compose example publishes Nightcat only on `127.0.0.1` and puts the sample app on an internal Docker network. It is a local starting point, not a complete internet deployment.

## Proxy safety

- Routes are explicit configuration entries; clients cannot choose arbitrary upstreams.
- Private and special-use upstream addresses are rejected by default. Enable `allow_private_targets` only when every configured upstream is trusted and the proxy is isolated. This option is required by the local Compose example.
- `forward_client_ip` is off by default. Enabling it reveals client addresses to the upstream.
- `trust_proxy_headers` does not trust client-supplied forwarded values; Nightcat derives protocol from its own TLS connection. Terminate TLS upstream of Nightcat and configure HTTPS at the edge as documented.
- Health checks can be protected by setting a SHA-256 hex digest in `health_token`. Keep the original token secret.
- Do not expose the health route publicly without a token or network restriction.

## Deployment checklist

- Use HTTPS for all public traffic.
- Restrict origin ingress to Nightcat only.
- Keep upstreams and base images updated; review Dependabot alerts and release notes.
- Store secrets in the deployment platform, never in the repository or image.
- Apply resource limits, request limits at the edge, monitoring, and backups appropriate to your environment.
