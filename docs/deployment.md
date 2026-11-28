# Deployment guide

This guide describes the boundary between Nightcat and your application. It does not provision cloud infrastructure for you.

## Try the Hello World site

The sample Compose app serves [`docs/hello-world/index.html`](hello-world/index.html), a plain HTML page with no styling:

```html
<!doctype html>
<html>
<head>
  <meta charset="utf-8">
  <title>Hello world</title>
</head>
<body>
  <h1>Hello, world!</h1>
</body>
</html>
```

Start Nightcat and the sample app, then visit `http://127.0.0.1:8080/` for the site and `http://127.0.0.1:8080/nightcat` for Nightcat's built-in page:

```sh
cp nightcat.example.json nightcat.json
docker compose up --build -d
```

`/nightcat` is reserved and is served directly by Nightcat, even when `/` routes to your application.

## 1. Choose an edge

For internet-facing traffic, use a maintained TLS edge such as Caddy, nginx, Cloudflare Tunnel, or a cloud load balancer. With Tunnel, no inbound port-forwarding rule is needed: `cloudflared` makes an outbound connection to Cloudflare and forwards requests to Nightcat on the private Compose network. A common layout is:

```text
Internet -- HTTPS --> Cloudflare edge -- outbound tunnel --> cloudflared -- private HTTP --> Nightcat -- private network --> application
```

Configure Nightcat routes to point at the application's private DNS name/address. Set `allow_private_targets` to `true` only if all configured targets are trusted and the proxy has network-level egress restrictions. Never expose a generic proxy that accepts destinations from users.

### Cloudflare Tunnel with Compose

This uses a remotely managed tunnel, which Cloudflare recommends for Docker. Cloudflare's [setup guide](https://developers.cloudflare.com/tunnel/get-started/) explains how to create a tunnel and add a published application route.

1. In Cloudflare, open **Networking → Tunnels**, create a tunnel, choose Docker, and copy its token. Keep the token private.
2. Copy `.env.example` to `.env` in the Nightcat folder and replace the placeholder with your tunnel token. `.env` is ignored by Git.
3. In the tunnel dashboard, add a **Published application** route. Set a hostname such as `hello.example.com` and Service URL to `http://nightcat:8080`.
4. Start the profile:

   ```sh
   docker compose --profile cloudflare up --build -d
   docker compose logs -f cloudflared
   ```

5. Visit the public hostname. Cloudflare terminates public HTTPS; tunnel traffic to Nightcat stays on the private Docker network. Do not add public router port-forwarding rules for the app or Nightcat when using this setup.

The tunnel container has no published host ports. To stop it while leaving the local app running, use `docker compose --profile cloudflare stop cloudflared`.

For a temporary development link without a named tunnel, start the local Compose stack, install `cloudflared`, then run `cloudflared tunnel --url http://localhost:8080`. Anyone with the temporary `trycloudflare.com` URL can access it, and the URL changes when restarted. Cloudflare documents [Quick Tunnels](https://developers.cloudflare.com/tunnel/get-started/quick-tunnels/) as for testing and development only.

### Router port forwarding with HTTPS

Use this when you want your router to send internet traffic directly to your home server. This exposes your home's public IP through DNS. If keeping that IP out of public DNS is important, use Cloudflare Tunnel instead.

The included Caddy profile provides HTTPS in front of Nightcat. Caddy obtains and renews certificates automatically when the domain points to your public IP and it can reach ports 80 and 443; see [Caddy's HTTPS quick-start](https://caddyserver.com/docs/quick-starts/https).

1. You need a domain name and a public IP address. Create an `A` record for the hostname pointing to your router's public IPv4 address. If using IPv6, configure an `AAAA` record and the router's IPv6 firewall too. If your ISP uses CGNAT or blocks inbound ports, direct port forwarding won't work; use a tunnel or ask the ISP for a public address.
2. Give the computer running Docker a reserved LAN address in your router's DHCP settings.
3. Copy `.env.example` to `.env` and set `NIGHTCAT_DOMAIN` to your real hostname. `CLOUDFLARE_TUNNEL_TOKEN` can remain blank for this method.
4. In the router, forward **TCP 80** and **TCP 443** from the internet to the Docker computer's LAN address on the same ports. Optionally forward **UDP 443** for HTTP/3. Allow these ports through the computer's firewall. Do not forward port 8080 or the app's port.
5. Start Caddy and Nightcat:

   ```sh
   cp nightcat.example.json nightcat.json
   docker compose --profile port-forward up --build -d
   docker compose logs -f caddy
   ```

6. When Caddy reports a certificate is ready, visit `https://your-hostname/` and `https://your-hostname/nightcat` from a device outside your home network (for example, using mobile data).

If ports 80/443 are already used, don't start this profile. Put your existing HTTPS edge on the `edge` Docker network and configure it to send requests to `nightcat:8080`.

## 2. Create a config

Copy `nightcat.example.json` to `nightcat.json`, which is excluded from the Docker build context. For a native run, set `listen` to `127.0.0.1:8080`; for Compose, keep `0.0.0.0:8080` inside the container (Compose publishes the port only on host loopback). Use fixed upstream routes and the smallest set of enabled forwarding headers. Keep `forward_client_ip` disabled unless the application needs the direct peer address.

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

Before production, replace the sample `app` service, define resource limits and log handling, pin images to reviewed versions/digests, and use one TLS edge on the same private network. The sample publishes Nightcat on host loopback only while letting `cloudflared` or Caddy reach it on a private Docker network. Do not change the host binding to `0.0.0.0:8080` unless a firewall restricts access.

## 4. Keep the origin private

DNS for the public hostname should point to the TLS edge, never to the application origin. On the origin host or cloud network:

- Block inbound application ports from the public internet.
- Allow application traffic only from Nightcat's private address/network.
- Allow Nightcat traffic only from the trusted TLS edge where practical.
- Keep management ports private and use key-based, restricted administration.
- Remove stale DNS records; inspect redirects, error pages, certificate transparency records, and application-generated links for accidental origin disclosure.

If the application was previously exposed, rotate its public IP where possible. A proxy cannot conceal an origin IP that clients can still connect to directly.

## 5. Release container

The GitHub Actions workflow publishes `ghcr.io/asfnightly/nightcat:<tag>` for `linux/amd64` and `linux/arm64` when a version tag like `v1.0.0` is pushed. It uses the repository's `GITHUB_TOKEN`; no registry password is stored in the repository. Review CI and the image before deploying. Pull by version tag or immutable digest, not `latest`, for repeatable deployments.

This workflow publishes an image to GitHub Container Registry. It does not log into a server or deploy to a hosting provider. A live deployment also needs a host, DNS, TLS, firewall rules, and platform credentials. Add a provider-specific deployment workflow only after choosing that infrastructure, keeping credentials in GitHub Actions secrets or the provider's secret manager.

## 6. Verify after deployment

- Confirm HTTPS works and HTTP redirects to HTTPS at the edge.
- Confirm the application is unreachable through its origin address from an external network.
- Confirm only configured paths reach the intended upstream.
- Confirm response headers and redirects do not disclose internal addresses or software versions.
- Confirm `/healthz` is private or token-protected.
- Review logs and alerts, and keep Go, container base images, Nightcat, the edge, and application dependencies updated.
