# Permissions Engine

The API and Gateway share permission definitions and calculation rules in `packages/permissions`. The Gateway's database lookups live in `apps/gateway/internal/websocket/permissions.go`.

## Bitwise Evaluation Hierarchy

Synapse uses a standard Discord-style bitwise permission system. Every permission (e.g., `VIEW_CHANNEL`, `SEND_MESSAGES`) is represented as a single bit in a 64-bit integer.

The Gateway computes the "effective permissions" for a user in a specific channel using the following hierarchy:

1. **Base Guild Owner** — The guild owner receives all defined permissions in each resolution path.
2. **Base Guild Roles**: Combine the bitmasks of all roles the user holds in the guild (including the default `@everyone` role).
3. **Administrator Wildcard**: If the combined base roles include the `ADMINISTRATOR` flag (bit 3), the evaluation stops. The user has total access to all channels, overriding any specific channel denials.
4. **Channel Overrides (Role-only)**: If the user is not an Administrator, the engine evaluates channel-specific role overrides in this exact order:
   - Apply `DENY` flags from the default (`@everyone`) role override.
   - Apply `ALLOW` flags from the default (`@everyone`) role override.
   - Apply `DENY` flags aggregated across all other custom roles the user holds.
   - Apply `ALLOW` flags aggregated across all other custom roles the user holds.

*Allow flags take precedence over deny flags at the same level. Channel overrides cannot grant the guild-level `ADMINISTRATOR` flag. Synapse implements role-based channel overrides.*

## Initial Subscriptions (`ResolveInitialSubscriptions`)

When a client identifies, the Gateway fetches active guild memberships, role permissions, channel overrides and participant DMs in a single PostgreSQL query. The shared `ApplyRoleOverrides` function evaluates the aggregated bitmasks before the connection is registered.

## Batch Resolution (`ResolveChannelAccessBatch`)

When a role is updated globally (`GUILD_ROLE_UPDATE`), the Gateway must determine if any connected users lost access to any restricted channels. 

Doing a full SQL evaluation for every connected user independently would overwhelm PostgreSQL. Instead, `ResolveChannelAccessBatch` groups users using the PostgreSQL `ANY(...)` array operator.

The implementation performs the following SQL queries (issued as separate decoupled operations):
1. **Channel Resolution** — Identifies the channel's active guild or verifies DM participants.
2. **Owner Resolution** — Grants the owner their full permissions.
3. **Membership Verification** — Confirms the remaining users are guild members.
4. **Default Role Fetch** — Retrieves the base permissions and ID for the `@everyone` role.
5. **Custom Roles Fetch** — Fetches roles within the same guild for the batch of users using `ANY($2)`.
6. **Channel Overrides** — Loads overrides for non-administrator members as a lookup indexed by role ID.

The shared engine calculates effective permissions for the entire batch. `ResolveChannelAccess` delegates to the same batch resolver for a single user. Query and scan errors propagate to the caller.

## Interception Logic

This engine is hooked directly into the `Hub`. When the Redis Subscriber intercepts a `CHANNEL_PERMISSIONS_UPDATE` event, it calls the `Hub.HandleChannelPermissionsUpdate` method.
The Hub uses the Permission Engine to evaluate every connected client in that channel. If a client's effective permissions no longer contain `VIEW_CHANNEL`, the Hub silently evicts them from the `h.channelClients` map and pushes a synthetic `CHANNEL_DELETE` event to their socket to remove the channel from their UI.
