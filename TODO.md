# Synapse development roadmap

Work through the phases in order of priority. Each phase has independently actionable tasks. Check off tasks once the implementation and relevant verification are complete.

## P0 — Security and authorization

- [x] Fix initial WebSocket channel subscriptions to enforce `VIEW_CHANNEL` and direct-message membership. Verify private-channel authorization at connection time and after reconnecting. See `apps/gateway/internal/websocket/manager.go` and `permissions.go`.
- [x] Use a shared Go permission engine across the API and gateway for permission definitions, role aggregation, owner and administrator privileges, and channel override precedence.
- [x] Recalculate or remove gateway subscriptions whenever channel overrides, roles, roles assigned to members, membership or channels change. Publish role mutations transactionally and reconcile authorized subscriptions on every gateway instance.
- [x] Enforce channel authorization for inbound typing and other real-time events.
- [x] Make frontend logout revoke the server-side session and clear sensitive React Query and Zustand state.
- [x] Invalidate existing WebSocket connections when their session or device expires or is revoked. Reject repeated identification on an established connection.
- [x] Move browser authentication to secure HTTP-only cookies where practical. Restrict WebSocket origins and remove query-string session tokens. Add CSRF protection where needed.
- [x] Remove session tokens, login responses and private message payloads from production logs.
- [x] Add access checks to voice participant listing, voice joins and moderation operations. Verify channel type and visibility before granting LiveKit access.
- [x] Validate message and attachment authorization, including `VIEW_CHANNEL`, `ATTACH_FILES`, upload ownership, category, channel scope and expiry.
- [x] Verify uploaded objects in S3 before marking uploads complete. Enforce actual file sizes and content types and handle expired or missing objects.
- [x] Add rate limits and request-size limits for authentication, messaging, invites, typing events, user search and media uploads. See `docs/architecture/rate-limits.md`.
- [x] Review development credentials, remove exposed samples and credential fallbacks, rotate local PostgreSQL and LiveKit credentials, and require TCP password authentication for PostgreSQL.
- [ ] Manual follow-up: revoke the previously committed LiveKit Cloud API key in the LiveKit dashboard, or confirm that the key or cloud project has already been deleted.
- [x] Add authorization regression tests for private channels, blocked users, role changes, session revocation and non-member access. Run PostgreSQL-backed API and gateway coverage with `make test-authorization`.
- [x] Reconcile active LiveKit access when channel permissions or membership change. Track issued credentials, enforce current authorization at self-hosted signaling, revoke Cloud credentials, and configure local signed webhooks.
- [ ] Manual deployment follow-up: configure and verify the signed LiveKit Cloud webhook if the Cloud project is still in use. See the voice deployment instructions in `README.md`.

## P1 — UI and UX redesign

- [x] Define Synapse's visual identity and a consistent design system for typography, colors, spacing, icons and component states. See `docs/apps/web-ui.md`.
- [x] Redesign the server sidebar, channel navigation, chat header, member list, composer and message presentation.
- [x] Improve the landing page, authentication screens and empty server experience. Add actionable entry points for creating, joining and messaging.
- [ ] Design guided onboarding for new accounts and communities.
- [x] Create shared buttons, icon buttons, inputs, avatars, dialogs, confirmation dialogs, menus, notices, empty states and toasts.
- [ ] Complete tooltip and screen-reader accessibility review across all interactive surfaces.
- [ ] Add shareable URLs for servers, channels, conversations and messages, with browser navigation support.
- [ ] Add a command palette and useful keyboard shortcuts.
- [ ] Improve loading, empty, disconnected, permissions-denied and error states.
- [x] Improve mobile workspace, navigation drawers, conversation and call layouts, settings, and popover sizing.
- [ ] Verify remaining settings and moderation flows on small screens and touch devices.
- [ ] Audit keyboard navigation, focus management, screen-reader labels, contrast and reduced-motion support.
- [x] Redesign the voice and video call interface and floating call controls. Include shared connection and media-operation states, responsive call layout and device settings, and audio continuity while navigating.

## P1 — Real-time and data reliability

- [ ] Define event delivery, ordering and retry guarantees for persistent and ephemeral events.
- [ ] Add event IDs and deduplication to the gateway and web client. Ensure duplicate reactions and message events cannot corrupt UI state.
- [ ] Implement reconnect synchronization and recovery of missed message, role, channel, membership and notification events. Compare replay with a REST catch-up mechanism before choosing a design.
- [ ] Evaluate Redis Streams for durable event delivery. Keep typing and other ephemeral events on lightweight fan-out where appropriate.
- [ ] Add client-generated idempotency keys for message creation and safely retried requests.
- [ ] Improve gateway connection management, backpressure, slow-client eviction and synchronization of hub state. Verify with the Go race detector.
- [ ] Add bounded relay retries with backoff, dead-letter inspection/replay, and cleanup of processed outbox rows. Monitor queue age and backlog.
- [ ] Ensure the relay handles sustained backlogs and that configured worker counts match event partitioning.
- [ ] Move notification generation onto durable events so a process failure after message commit cannot lose notifications. Store notification state and associated outbox events atomically.
- [ ] Validate mentions against permitted channel participants and respect notification scope, blocking and deduplication.
- [ ] Persist channel read state, prevent read positions from moving backward during concurrent device updates, and restore unread state after Redis loss.
- [ ] Make invite expiry, usage limits and membership insertion atomic under concurrent joins.
- [ ] Reconcile voice presence with LiveKit when webhooks are delayed, duplicated or missed. Clean up stale presence and voice records.
- [x] Make profile and guild media assignment atomic with pending-upload consumption.
- [ ] Persist and retry deletion of replaced profile and guild media objects.
- [ ] Configure S3 lifecycle expiration for the private `pending-uploads/` prefix to reclaim late uploads after database cleanup.
- [ ] Review audit log durability and ensure important moderation actions have a reliable audit trail.

## P1 — Messaging experience

- [ ] Add optimistic message creation with sending, sent, failed and retry states.
- [ ] Fix draft and attachment recovery when sending fails. Preserve the user's original text and uploads.
- [ ] Implement channel and server message search using PostgreSQL full-text search with permission filtering.
- [ ] Add durable unread indicators, last-read markers, mention counts and a jump-to-unread action.
- [ ] Support jumping to a specific message from a link, reply, search result or notification.
- [ ] Add pinned messages and permission checks for pinning.
- [ ] Add safe Markdown rendering, code blocks and syntax highlighting.
- [ ] Virtualize long message lists and improve scroll anchoring while loading older history or receiving new messages.
- [ ] Add threads and group DMs after the core messaging flow is reliable.

## P2 — Product features

### Accounts and social

- [ ] Add email verification, password reset and multi-factor authentication.
- [ ] Add friends and friend requests, with notification integration.
- [ ] Add DM privacy controls and improve blocking behavior across chat and notifications.
- [ ] Add account deletion and appropriate account data management.
- [ ] Add custom user statuses and synchronize user preferences across devices.

### Communities and moderation

- [ ] Implement leaving a guild, ownership transfer and guild deletion with confirmation and data cleanup.
- [ ] Improve channel organization with categories, ordering and channel management.
- [ ] Add user and message reporting, temporary moderation timeouts and spam controls.
- [ ] Improve moderation history, audit logs and administrative workflows.
- [ ] Add custom emojis and community personalization.

### Notifications and calls

- [ ] Add desktop notifications, configurable sounds and refined mention/mute preferences.
- [ ] Add or polish screen sharing, microphone/camera selection and call connection-quality indicators.
- [ ] Improve call recovery, device changes and moderator actions.

## P2 — Codebase maintainability

- [ ] Extract shared authorization, session and event-contract logic where the API and gateway duplicate behavior.
- [ ] Keep the OpenAPI specification aligned with actual endpoints and generate TypeScript API types.
- [ ] Define and validate a stable event envelope and payload schemas across the API, relay, gateway and web client.
- [ ] Standardize transaction handling, API error responses and structured logging.
- [ ] Refactor large React components and the gateway hub into focused responsibilities.
- [ ] Consolidate frontend state ownership between React Query and Zustand. Ensure account-specific caches are cleared on session changes.
- [ ] Remove obsolete entry points, unused code and the tracked compiled binary at `apps/api/main`.
- [ ] Review dependency versions, lockfiles and image/build reproducibility. Pin the migration tooling currently invoked with `@latest`.

## P2 — Testing and developer experience

- [ ] Add CI to run all Go tests, `go vet`, frontend type checking, ESLint and production builds.
- [ ] Add integration tests using PostgreSQL, Redis, LocalStack and representative LiveKit flows.
- [ ] Add WebSocket protocol tests covering identification, reconnects, permissions, replay and multiple gateway instances.
- [ ] Add Playwright end-to-end tests for authentication, guild creation, invites, messages, attachments and voice flows.
- [ ] Run the Go race detector in CI for concurrency-sensitive packages.
- [ ] Make local startup predictable with one documented workflow for infrastructure, LiveKit, migrations, env validation and applications.
- [ ] Ensure all services consume consistent shared configuration and report missing dependencies clearly.
- [ ] Provide development seed data for testing different roles, channels, communities and UI states.

## P3 — Deployment, observability and scale

- [ ] Add separate liveness and dependency-readiness checks for application services.
- [ ] Implement graceful API and gateway shutdown with connection draining and cancellation of background work.
- [ ] Add Prometheus metrics and Grafana dashboards for active connections, message latency, outbox backlog, retries, database pools and error rates.
- [ ] Add request and event correlation IDs, structured logs and tracing across the API, relay and gateway.
- [ ] Define database and object-storage backup, restore and retention procedures, and exercise recovery.
- [ ] Review production container networking, TLS, secret management, image pinning and health-based startup dependencies.
- [ ] Benchmark concurrent WebSocket connections, message throughput, permission resolution and long-history queries using representative workloads.
- [ ] Optimize database indexes, queries, connection pools and gateway fan-out based on benchmark results.
- [ ] Define unique Snowflake node ID allocation before horizontally scaling the API.
- [ ] Establish performance targets and regression tests before introducing additional distributed infrastructure.

## Product direction

- [ ] Decide the primary audience and use case for Synapse, including a potential focus on lightweight, self-hostable and developer-friendly communication.
- [ ] Define the minimum feature set for the next release and which features can wait.
- [ ] Establish usability and reliability targets for core chat and voice workflows.

## Review baseline

- API, gateway, relay and shared permission unit tests passed.
- Frontend TypeScript and ESLint checks passed.
- The API and gateway permission resolvers passed matching PostgreSQL fixture checks using temporary tables.
- The repository review was source-based, with no complete end-to-end or load test performed.
