# Request limits

The API and gateway use an atomic Redis allowance keyed by operation and identity. Requests against different replicas spend the same allowance. Keys contain hashes of identities and expire when the full allowance has replenished. Each policy has an initial burst and replenishes one request at a time.

## API defaults

| Operation | Identity | Burst | Refill interval |
|---|---|---:|---:|
| General API traffic | IP | 300 | 20 ms |
| Authenticated API traffic | User | 200 | 50 ms |
| Login | IP | 20 | 3 s |
| Login | Normalized email | 5 | 12 s |
| Registration | IP | 10 | 12 s |
| Registration | Normalized email | 2 | 5 min |
| Send, edit, delete and react to messages | User | 12 | 500 ms |
| Message history | User | 60 | 250 ms |
| Read markers | User | 30 | 1 s |
| Invite creation, lookup, join and deletion | User | 10 | 3 s |
| User search | User | 12 | 500 ms |
| Media upload URL issuance | User | 12 | 3 s |
| Media completion and cancellation | User | 30 | 1 s |
| Profile and guild settings | User | 10 | 1 s |
| Attachment downloads | User | 120 | 100 ms |

The API returns HTTP 429 with `Retry-After` in seconds when an allowance is exhausted. Dedicated limits return 503 if Redis cannot enforce them. General traffic guards allow requests during Redis outages, preserving ordinary session recovery and logout. The health check is independent of the limiter.

Authentication JSON is capped at 8 KiB, other authenticated bodies at 64 KiB and signed LiveKit webhooks at 1 MiB. API request URIs are capped at 4096 bytes. Both HTTP servers use a 32 KiB header limit and a five-second header read timeout. Messages accept up to 10 attachments and 100 mention identifiers, and user searches up to 100 characters. The upload URL signs the declared content length and `If-None-Match: *`, restricting successful writes to the initial staging object. S3 completion still verifies the actual stored object. The storage CORS policy must permit `If-None-Match` for browser uploads.

## Gateway defaults

| Operation | Identity | Burst | Refill interval |
|---|---|---:|---:|
| WebSocket upgrade | IP | 30 | 1 s |
| Inbound messages and ping/pong frames | Connection | 30 | 50 ms |
| Typing | User | 4 | 1 s |
| Typing | User and channel | 1 | 3 s |
| Guild presence requests | User | 12 | 1 s |

The gateway retains the 8 KiB WebSocket message limit and requires identification within 10 seconds. Excessive inbound traffic closes the connection with close code 1008. Rate-limited typing and presence requests are dropped. Redis errors also prevent these ephemeral events from triggering authorization queries or broadcasts.

## Trusted proxies

API IP limits use the immediate client address by default. Set `API_TRUSTED_PROXY_CIDRS` to a comma-separated list of CIDRs belonging to trusted reverse proxies if the API is behind one. Gin uses forwarded client addresses only through trusted proxies. The bundled nginx sets `X-Real-IP` from the connection address for gateway upgrades. The gateway trusts only `127.0.0.1/32,::1/128` by default, configurable with `GATEWAY_TRUSTED_PROXY_CIDRS`. Setting the latter to an empty value disables proxy trust. Only trust proxies that replace incoming client-IP headers. IPv6 addresses are grouped by /64.

Policies are declared in `apps/api/internal/limits/limits.go` and `apps/gateway/internal/websocket/manager.go`. The shared implementation is in `packages/ratelimit`.
