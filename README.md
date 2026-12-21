# Synapse

Synapse is a scalable real-time communication platform supporting authentication, guilds, channels, messaging, and presence.

## Features

- **Guilds & Channels** — Create servers with text and voice channels, manage members and invites
- **Messaging** — Real-time chat with message history, edits, deletes, and emoji reactions
- **Voice & Video** — Voice channel joining/leaving via [LiveKit](https://livekit.io/) WebRTC, with moderator mute/deafen/disconnect controls
- **Roles & Permissions** — Bitwise permission system with guild-level roles and per-channel overrides
- **Real-Time Presence** — Multi-device online/offline tracking via Redis Sorted Sets with graceful offline detection
- **Direct Messages** — 1-to-1 DM conversations
- **Media Uploads** — File and image uploads via S3-compatible storage (LocalStack in dev)
- **Audit Logs** — Administrative action history per guild
- **User Blocking** — Block and unblock other users

## Architecture

| Service | Stack | Role |
| :--- | :--- | :--- |
| `api` | Go, Gin | REST API for all state mutations and historical reads |
| `gateway` | Go, Gorilla WebSocket | WebSocket server for real-time event fan-out |
| `relay` | Go | Outbox worker — bridges PostgreSQL events to Redis Pub/Sub |
| `web` | Next.js | Web client |
| PostgreSQL | — | Primary datastore |
| Redis | — | Pub/Sub and presence tracking |
| LocalStack (S3) | — | File storage (media uploads) |

## Folder Structure
- `apps/api/` — Go REST API
- `apps/gateway/` — Go WebSocket Gateway
- `apps/relay/` — Go Outbox Relay worker
- `apps/web/` — Next.js web application
- `packages/permissions/` — Shared Go permission types and resolution engine
- `packages/httpauth/` — Shared browser origin and session header configuration
- `docs/` — Architecture and service documentation

## Development Workflow

Before starting, copy `.env.example` to `.env` and configure the local environment. Generate a unique `POSTGRES_PASSWORD` and `LIVEKIT_API_SECRET` with `openssl rand -hex 32`, and generate `LIVEKIT_API_KEY` with `openssl rand -hex 16`. Use the generated values in `.env` and keep this file private. The S3 `test` credentials are reserved for the local LocalStack emulator. Set real storage credentials for deployments using external storage.

Run `make check-env` to verify the required settings. If you already have a PostgreSQL volume, change the existing database role's password before updating `.env`; changing the environment variable alone does not change the password stored in PostgreSQL. For volumes initialized before TCP password authentication was required, update the existing `pg_hba.conf` host rules to use `scram-sha-256` and reload PostgreSQL. The initialization setting in Compose applies to new volumes. Restart the application services and recreate the LiveKit container after a credential rotation.

**1. Start infrastructure** (PostgreSQL, Redis, LocalStack, and local LiveKit):
```sh
make db-up
```

**2. Run migrations:**
```sh
make db-migrate
```

**3. Run all services concurrently:**
```sh
make dev
```

Or run each service individually:
```sh
make api       # REST API
make gateway   # WebSocket Gateway
make relay     # Outbox Relay
make web       # Next.js web client
```

## Browser authentication

The web client uses a host-only HTTP-only session cookie. Keep the API and gateway on the frontend's hostname (different ports are supported in development). In production, terminate HTTPS on that hostname and route `/api/v1/*` to the API and `/ws` to the WebSocket gateway, including WebSocket upgrade headers.

Set `ALLOWED_ORIGINS` to the exact frontend origin or comma-separated origins on every API and gateway instance. For LAN development, set `HOST_IP` to the LAN address and use the matching frontend origin. Use `SESSION_COOKIE_SECURE=false` only for local HTTP development. Production requires `SESSION_COOKIE_SECURE=true`.

Native API clients can continue using bearer tokens without setting a browser cookie. Browser requests use the cookie and a public `X-Session-ID` binding header. Browser login and registration send `X-Session-Mode: cookie` and receive no bearer token. Existing browser installations remove legacy stored tokens on startup and recover through a valid session cookie, or require sign-in again. Browser login and registration revoke the previous cookie session atomically. Logout revokes the authenticated session and leaves the now-invalid cookie until expiry or the next login, avoiding delayed logout responses that could delete a newer login cookie.

## Other Commands
```sh
make fmt        # Format all Go and web code
make lint       # Lint all Go and web code
make test       # Run all tests
```

### PostgreSQL authorization regression tests

Set `TEST_AUTHORIZATION_POSTGRES_DSN` to a connection string for a test PostgreSQL database with schema creation privileges and run `make test-authorization`. The API suite applies migrations in an isolated schema and drops that schema on completion. The gateway and voice credential registry suites use connection-local temporary tables. They also run as part of `make test` when the test connection string is set.

### Voice authorization and LiveKit deployment

Run `make db-migrate` before starting the API to create the voice credential registry. Development uses `LIVEKIT_MODE=self-hosted`. Docker Compose binds LiveKit signaling to loopback and configures signed webhooks at `/api/v1/voice/webhook`. The API returns a public `/livekit` signaling URL, derived from `NEXT_PUBLIC_API_URL` or explicitly configured with `LIVEKIT_SIGNAL_URL`. LiveKit server-management traffic uses the private `LIVEKIT_URL`. For local LAN development, set `LIVEKIT_URL=ws://127.0.0.1:7880` and use `HOST_IP` for the public signaling URL. Keep the raw signaling listener accessible only to the backend in self-hosted deployments. The WebRTC media ports still need to be reachable by clients. If deploying behind a reverse proxy, route `/livekit/*` to the API with WebSocket upgrades enabled and avoid logging credential-bearing query strings.

For LiveKit Cloud set `LIVEKIT_MODE=cloud` and configure `LIVEKIT_URL`, `LIVEKIT_API_KEY`, and `LIVEKIT_API_SECRET` for the project. In the [LiveKit dashboard](https://cloud.livekit.io/), configure a webhook pointing to the deployed API's `/api/v1/voice/webhook` endpoint and select the same signing key. Verify delivery after deployment. Cloud participant removals use an explicit token revocation cutoff. A speaking permission downgrade in Cloud disconnects the participant if a prior token could still publish audio, allowing them to obtain a new listener token. Self-hosted signaling checks current permissions and the credential generation before allowing the initial connection or reconnection. Backend reconciliation also checks LiveKit participants and outstanding credentials after permission changes and periodically every 15 seconds. Revocations are persisted before attempting removal so failed disconnects are retried and old credentials remain invalid after access is restored. Older credentials from before the registry are invalidated during rollout.

LiveKit Cloud handles token revocation at the service. Self-hosted LiveKit cannot revoke signed tokens itself, so the private signaling listener and Synapse proxy are required for access enforcement. Webhooks are an additional line of defense and occur after media connection. Deployments must keep the webhook destination reachable and use the configured signing key. See [LiveKit token revocation](https://docs.livekit.io/frontends/reference/tokens-grants/#token-revocation) and [webhook configuration](https://docs.livekit.io/intro/basics/rooms-participants-tracks/webhooks-events/).

To exercise a disposable self-hosted LiveKit instance, use the test signing key expected by `TestLiveKitSignalingAndWebhook` in `apps/api/internal/voice/signaling_integration_test.go`. Configure the instance's webhook destination at `http://127.0.0.1:<test-port>/api/v1/voice/webhook`, set `TEST_VOICE_LIVEKIT_URL` and `TEST_VOICE_WEBHOOK_ADDR` to the server URL and webhook listener address, and run `go test ./internal/voice -run TestLiveKitSignalingAndWebhook` from `apps/api`. Set `TEST_VOICE_REDIS_ADDR` to a disposable Redis instance to exercise permission invalidation delivery as well.
