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

## Live subscription reconciliation

The same snapshot query supports initialization and batches of up to 128 affected users during live reconciliation. It considers every active channel in each guild, including those without explicit overrides, and verifies direct-conversation participants.

The hub suspends routing while a new snapshot is being resolved. It installs the new subscriptions atomically and sends the client `SUBSCRIPTIONS_UPDATE`. Database failures close affected connections so they must authenticate and resolve their subscriptions again. A periodic refresh every 30 seconds repairs subscriptions if an invalidation event is missed.

`ResolveChannelAccessBatch` and `ResolveChannelAccess` use the same permission query with a single-channel filter. Every scoped channel broadcast checks the candidate recipients against PostgreSQL, including when a permission invalidation is delayed. Guild broadcasts use a membership query. The writer rechecks the local routing state for queued frames. A revocation committed before a message is published is therefore enforced even if its invalidation is still pending. The fresh fan-out check adds database work proportional to active recipient users, and a frame already authorized and being written may arrive after a concurrent revocation.
