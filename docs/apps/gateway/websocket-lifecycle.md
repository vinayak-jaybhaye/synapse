# WebSocket Lifecycle & Connections

The Gateway manages raw TCP/WebSocket connections, handling HTTP upgrades, session verification, heartbeats, and client state tracking. The implementation is primarily located in `internal/websocket/manager.go`.

## Connection Upgrade (`ServeWS`)
When a client hits the `/ws` endpoint, the HTTP request is upgraded to a WebSocket connection using the `gorilla/websocket` library.

1. **Token Extraction**: The server checks for a session token in the HTTP cookie defined by `SESSION_COOKIE_NAME`. If absent, it falls back to the `?token=` query parameter.
2. **Initial Handshake (`HELLO`)**: A `HELLO` frame is immediately sent down the wire informing the client of the expected `heartbeat_interval` (45000ms).
3. **Pumps Setup**: Two goroutines are spawned for each client: `writePump()` and `readPump()`.

## Authentication (`IDENTIFY`)
Clients authenticate by sending an `IDENTIFY` payload. 

```mermaid
stateDiagram-v2
    [*] --> Connected: TCP Connect (gorilla/websocket)
    
    Connected --> Identifying: Client sends IDENTIFY
    
    Identifying --> Ready: Valid Token + Fetched Channels/Guilds
    Identifying --> Disconnected: Invalid Token (INVALID_SESSION op)
    
    Ready --> Ready: Client sends HEARTBEAT
    Ready --> Disconnected: pongWait (60s) Deadline Exceeded
    Ready --> Disconnected: Client Closes Connection
    
    Disconnected --> [*]: Hub unregister & Presence Offline
```

1. **Validation**: The payload token (or cached cookie token) is validated against the PostgreSQL `sessions` table via `auth.ValidateSession`. This checks for token validity, expiration, and revoked devices.
2. **Initial State Fetch**: Once authenticated, the Gateway calls `ResolveInitialSubscriptions` to load guild membership and effective channel permissions in one PostgreSQL query. It includes visible guild channels and active direct conversations belonging to the user. If authorization fails, it closes the connection before registering with the Hub.
3. **Hub Registration**: The Hub installs the authorized channel and guild snapshot synchronously while coordinating with live reconciliation.
4. **Ready Frame**: The client receives a `READY` dispatch followed by `SUBSCRIPTIONS_UPDATE`, which uses string IDs for its complete authorized channel and guild arrays.
5. **Presence Trigger**: The user's online status is registered in Redis (`presence.MarkOnline`), and a `PRESENCE_UPDATE` is fanned out to all their guilds and channels.

## Heartbeats & Timers
To ensure connections are alive and prevent stale file descriptors, the Gateway enforces strict timeouts:
- **`writeWait` (10s)**: Maximum time allowed to write a message to the client.
- **`pongWait` (60s)**: Maximum time allowed to read the next pong message from the client.
- **`pingPeriod` (50s)**: The frequency at which the Gateway sends `PingMessage` frames to the client.

Clients must also send application-level `HEARTBEAT` payloads. The Gateway responds with `HEARTBEAT_ACK` and refreshes the user's presence TTL in Redis.

## Inbound Client Events
The `readPump` parses incoming payloads and routes them via `handleMessage(raw []byte)`:
- `HEARTBEAT`: Responds with `HEARTBEAT_ACK` immediately and resets the `pongWait` read deadline. If the user is authenticated, calls `presence.MarkOnline()`, which purges expired connections in their ZSET, refreshes the TTL, and broadcasts `PRESENCE_UPDATE (online)` if they transitioned from zero connections.
- `IDENTIFY`: Authenticates and initializes session state. Invalid credentials close the socket with application code `4001`. A session database failure closes the connection for retry without signaling an invalid session.
- `TYPING_START`: Requires an authenticated connection subscribed to the requested channel, then verifies current sender access in PostgreSQL before publishing to the Redis `channel:<channel_id>` stream. Guild text channels require `VIEW_CHANNEL` and `SEND_MESSAGES`. DMs require conversation membership and no block in either direction. Typing requests are rate-limited to one authorization attempt per 250ms per connection and one per 3s per channel. Requests during subscription reconciliation are dropped.
- `REQUEST_GUILD_PRESENCE`: Requires an authenticated guild subscriber and current membership or ownership in PostgreSQL. Rate-limited (5s per guild), it queries the member list, performs a pipelined Redis `ZCOUNT` across members and returns a `GUILD_PRESENCE_BULK` payload.

## Disconnection Flow
When a connection is lost (or closed unexpectedly), the `defer` block in `readPump()` cleans up the state:
1. **Unregister**: The Hub removes the client from all in-memory routing maps and signals the writer to stop.
2. **Socket Close**: The underlying TCP socket is closed.
3. **Presence Cleanup**: `presence.MarkOffline` is called. If this was the user's last active device, a 20-second grace timer is started. If the user does not reconnect within 20 seconds, a `PRESENCE_UPDATE` ("offline") event is fanned out.
