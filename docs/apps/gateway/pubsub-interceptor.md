# Pub/Sub Interceptor

The Gateway bridges events from the backend (API/Relay) to connected WebSocket clients using Redis Pub/Sub. The logic for listening and intercepting these events is contained in `internal/pubsub/redis.go`.

## Subscriptions and Patterns

When the Gateway starts, the `Subscriber` creates a single Redis `PSubscribe` connection listening to the following wildcard patterns:

- `channel:*`: Messages, typing indicators, and channel permission updates.
- `guild:*`: Member joins, role updates, and server-wide settings changes.
- `user:*`: Direct message creation, blocks, and personal profile updates.
- `notification:*`: System alerts and push notifications.

When a message is published matching one of these patterns (e.g., `PUBLISH channel:100 {"t":"MESSAGE_CREATE"}`), the `Subscriber` picks it up and routes it to `handleMessage`.

## Interception and state synchronization

Role mutations and member role assignments write guild events into the transactional outbox. Guild creation also publishes an event for the new owner's membership. Every gateway instance consumes these events and uses them as invalidation signals, resolving the current permissions from PostgreSQL.

| Event | Reconciliation scope |
|---|---|
| `GUILD_ROLE_CREATE`, `GUILD_ROLE_UPDATE`, `GUILD_ROLE_DELETE`, `GUILD_UPDATE` | All connected members of the guild |
| `GUILD_MEMBER_ADD`, `GUILD_MEMBER_UPDATE`, `GUILD_MEMBER_REMOVE`, `GUILD_BAN_ADD` | All connections of the affected user |
| `CHANNEL_CREATE`, `CHANNEL_UPDATE`, `CHANNEL_DELETE`, `CHANNEL_PERMISSIONS_UPDATE` | All connected members of the guild |
| `USER_DM_CREATE` | Both DM participants |
| Redis subscription acknowledgement after reconnect | All active connections |
| Periodic check (30 seconds) | All active connections, with snapshots sent on subscription changes |

Channel and voice metadata is routed to authorized channel subscribers. Scoped broadcasts query current access before delivering events, so a delayed invalidation cannot allow a subsequent message through a stale subscription. `SUBSCRIPTIONS_UPDATE` gives affected clients the current authorized channel and guild lists, including the loss of a deleted channel or membership. On a member join, each gateway checks shared Redis presence and announces online status to its local guild subscribers if the user remains a member.

The gateway reads current database state for invalidations. Repeated or reordered events converge on current authorization, and the periodic check recovers missed subscription changes. Newly granted access becomes routable on reconciliation. Redis Pub/Sub delivery remains asynchronous, and durable event replay is tracked separately.
