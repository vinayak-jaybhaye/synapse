# Hub In-Memory Routing

The `Hub` (`internal/websocket/hub.go`) is the central routing engine of the Gateway. It is responsible for tracking all connected clients and efficiently fanning out incoming messages to the correct sockets.

## The State Maps

The Gateway is stateless with regards to persistence, but highly stateful regarding network connections. It uses three primary `map` structures to track connections:

1. **`clients map[*Client]bool`**
   - **Purpose**: A master registry of every active WebSocket connection on this specific Gateway node.
   - **Usage**: Used for tracking total load, broadcasting system-wide alerts, and targeting specific users (`BroadcastToUser`).

2. **`channelClients map[int64]map[*Client]bool`**
   - **Purpose**: Maps a specific `channel_id` to a set of `Client` pointers.
   - **Usage**: Identifies candidate recipients of channel events (`MESSAGE_CREATE`). PostgreSQL verifies their access before fan-out.

3. **`guildClients map[int64]map[*Client]bool`**
   - **Purpose**: Maps a specific `guild_id` (server ID) to a set of `Client` pointers.
   - **Usage**: Used to fan-out server-wide events (e.g., `GUILD_MEMBER_ADD`, `PRESENCE_UPDATE`) to all users connected to that server.

*Note: In Go, a `map[*Client]bool` is the idiomatic way to implement a unique "Set", providing O(1) additions, removals, and lookups without expensive array shifting.*

## Connection and broadcast lifecycle

The Hub uses a shared mutex to protect client and subscription maps. Registration resolves the client's current authorization snapshot and installs its routes synchronously. Unregistration detaches the routes and closes the connection through an idempotent close signal.

Channel and guild broadcasts check current PostgreSQL permissions for candidate users in a single query before enqueuing outbound frames. A denied user triggers immediate subscription reconciliation. A failed authorization query disconnects the affected connections. A full client queue also disconnects that client. The writer checks the current routing state again before sending a queued frame.

```mermaid
flowchart TD
    Redis[Redis subscriber] --> Hub[Hub routing maps]
    Hub --> Database[Verify candidate access in PostgreSQL]
    Database --> Queue[Per-client outbound queue]
    Queue --> Check[Check current subscription]
    Check --> Socket[WebSocket writer]
    Mutation[Permission event or periodic check] --> Refresh[Reconcile subscriptions]
    Refresh --> Hub
    Refresh --> Snapshot[SUBSCRIPTIONS_UPDATE]
```

## Subscription reconciliation

A permission event suspends routing for the affected connections while PostgreSQL resolves fresh snapshots for batches of users. Registration and reconciliation are coordinated using a separate subscription lock. A client disconnected during a query cannot be re-registered by that query.

A successful reconciliation installs the replacement snapshot and sends `SUBSCRIPTIONS_UPDATE` with the client's authorized channel and guild IDs. Every gateway also reconciles all active subscriptions every 30 seconds, notifying clients whose subscription lists changed. On database failure, affected connections are closed so their next connection authenticates against fresh state. Queued scoped messages wait for revalidation and are dropped when their destination is no longer authorized.

Direct user events use the master client map. Guild events and channel events use the corresponding subscription maps.
