package websocket

import (
	"context"
	"database/sql"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/synapse/permissions"
)

// Scoped messages are checked again before the writer sends them, so queued
// channel or guild events cannot survive a subscription revocation.
type outboundFrame struct {
	payload   []byte
	channelID int64
	guildID   int64
}

type Hub struct {
	clients        map[*Client]bool
	channelClients map[int64]map[*Client]bool
	guildClients   map[int64]map[*Client]bool
	revalidating   map[*Client]chan struct{}
	DB             *sql.DB

	mu sync.RWMutex
	// Serialize initial registration and event reconciliation so a connection
	// cannot register an older snapshot while a permission event is processed.
	subscriptionMu sync.RWMutex
}

func NewHub(db *sql.DB) *Hub {
	return &Hub{
		clients:        make(map[*Client]bool),
		channelClients: make(map[int64]map[*Client]bool),
		guildClients:   make(map[int64]map[*Client]bool),
		revalidating:   make(map[*Client]chan struct{}),
		DB:             db,
	}
}

func (h *Hub) register(ctx context.Context, client *Client, userID int64) error {
	h.subscriptionMu.RLock()
	defer h.subscriptionMu.RUnlock()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	channels, guilds, err := ResolveInitialSubscriptions(ctx, h.DB, userID)
	if err != nil {
		return err
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	client.userID = userID
	h.clients[client] = true
	h.attachLocked(client, subscriptionSnapshot{channelIDs: channels, guildIDs: guilds})
	h.sendLocked(client, outboundFrame{payload: mustMarshal(map[string]any{
		"op": "DISPATCH", "t": "READY",
		"d": map[string]any{"user_id": userID, "channels": channels, "guilds": guilds},
	})})
	if h.clients[client] {
		h.sendSnapshotLocked(client, 0)
	}
	return nil
}

// attachLocked installs a complete authorization snapshot. The caller holds mu.
func (h *Hub) attachLocked(client *Client, snapshot subscriptionSnapshot) {
	client.channelIDs = snapshot.channelIDs
	client.guildIDs = snapshot.guildIDs
	for _, id := range snapshot.channelIDs {
		if h.channelClients[id] == nil {
			h.channelClients[id] = make(map[*Client]bool)
		}
		h.channelClients[id][client] = true
	}
	for _, id := range snapshot.guildIDs {
		if h.guildClients[id] == nil {
			h.guildClients[id] = make(map[*Client]bool)
		}
		h.guildClients[id][client] = true
	}
	h.finishRevalidationLocked(client)
}

func (h *Hub) finishRevalidationLocked(client *Client) {
	if done := h.revalidating[client]; done != nil {
		close(done)
		delete(h.revalidating, client)
	}
}

// detachLocked suspends routing without discarding the client's last snapshot.
func (h *Hub) detachLocked(client *Client) {
	for _, id := range client.channelIDs {
		delete(h.channelClients[id], client)
		if len(h.channelClients[id]) == 0 {
			delete(h.channelClients, id)
		}
	}
	for _, id := range client.guildIDs {
		delete(h.guildClients[id], client)
		if len(h.guildClients[id]) == 0 {
			delete(h.guildClients, id)
		}
	}
}

func (h *Hub) unregister(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.disconnectLocked(client)
}

func (h *Hub) disconnectLocked(client *Client) {
	if h.clients[client] {
		h.detachLocked(client)
		delete(h.clients, client)
	}
	h.finishRevalidationLocked(client)
	client.close()
}

func (h *Hub) sendLocked(client *Client, frame outboundFrame) {
	if !client.enqueue(frame) {
		h.disconnectLocked(client)
	}
}

func (h *Hub) BroadcastToUser(userID int64, payload []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for client := range h.clients {
		if client.userID == userID {
			h.sendLocked(client, outboundFrame{payload: payload})
		}
	}
}

func (h *Hub) BroadcastToChannel(ctx context.Context, channelID int64, payload []byte) {
	h.broadcastScoped(ctx, outboundFrame{payload: payload, channelID: channelID})
}

func (h *Hub) BroadcastToGuild(ctx context.Context, guildID int64, payload []byte) {
	h.broadcastScoped(ctx, outboundFrame{payload: payload, guildID: guildID})
}

// BroadcastMemberPresence announces an already-online member to local guild
// subscribers. An old join event must not expose the presence of a former member.
func (h *Hub) BroadcastMemberPresence(ctx context.Context, guildID, userID int64) {
	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	access, err := resolveGuildAccess(queryCtx, h.DB, []int64{userID}, guildID)
	if err != nil || !access[userID] {
		return
	}
	h.BroadcastToGuild(ctx, guildID, mustMarshal(map[string]any{
		"op": "DISPATCH", "t": "PRESENCE_UPDATE",
		"d": map[string]string{"user_id": strconv.FormatInt(userID, 10), "status": "online"},
	}))
}

// A permission mutation and its invalidation event may race with a message on
// a different relay partition. Check current access in one database snapshot
// for the candidate users before enqueuing any scoped event.
func (h *Hub) broadcastScoped(ctx context.Context, frame outboundFrame) {
	h.subscriptionMu.Lock()
	defer h.subscriptionMu.Unlock()

	h.mu.RLock()
	routes := h.guildClients[frame.guildID]
	if frame.channelID != 0 {
		routes = h.channelClients[frame.channelID]
	}
	var clients []*Client
	var userIDs []int64
	seen := make(map[int64]bool)
	for client := range routes {
		clients = append(clients, client)
		if !seen[client.userID] {
			userIDs = append(userIDs, client.userID)
			seen[client.userID] = true
		}
	}
	h.mu.RUnlock()
	if len(clients) == 0 {
		return
	}
	slices.Sort(userIDs)

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	allowed, err := h.resolveFrameAccess(queryCtx, frame, userIDs)
	if err != nil {
		slog.Error("gateway: scoped event authorization failed", "channelID", frame.channelID, "guildID", frame.guildID, "err", err)
		h.mu.Lock()
		for _, client := range clients {
			h.disconnectLocked(client)
		}
		h.mu.Unlock()
		return
	}

	var revoked []int64
	for _, userID := range userIDs {
		if !allowed[userID] {
			revoked = append(revoked, userID)
		}
	}
	// Repair stale routes immediately, without waiting for an invalidation event.
	if len(revoked) > 0 {
		h.reconcileLocked(ctx, frame.guildID, revoked, true)
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	for _, client := range clients {
		if allowed[client.userID] && h.clients[client] {
			h.sendLocked(client, frame)
		}
	}
}

func (h *Hub) resolveFrameAccess(ctx context.Context, frame outboundFrame, userIDs []int64) (map[int64]bool, error) {
	if frame.channelID == 0 {
		return resolveGuildAccess(ctx, h.DB, userIDs, frame.guildID)
	}
	masks, err := ResolveChannelAccessBatch(ctx, h.DB, userIDs, frame.channelID)
	if err != nil {
		return nil, err
	}
	allowed := make(map[int64]bool, len(masks))
	for userID, mask := range masks {
		allowed[userID] = permissions.HasPermission(mask, permissions.VIEW_CHANNEL)
	}
	return allowed, nil
}

func (h *Hub) canDeliver(client *Client, frame outboundFrame) bool {
	if frame.channelID == 0 && frame.guildID == 0 {
		return true
	}
	for {
		h.mu.RLock()
		pending := h.revalidating[client]
		if pending == nil {
			allowed := h.guildClients[frame.guildID][client]
			if frame.channelID != 0 {
				allowed = h.channelClients[frame.channelID][client]
			}
			h.mu.RUnlock()
			return allowed
		}
		h.mu.RUnlock()
		// Hold buffered scoped messages until the replacement snapshot is known.
		select {
		case <-pending:
		case <-client.done:
			return false
		}
	}
}

// hasChannelSubscription checks the active route without waiting for a pending
// reconciliation. Ephemeral inbound events can be dropped during a refresh.
func (h *Hub) hasChannelSubscription(client *Client, channelID int64) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.channelClients[channelID][client]
}

func (h *Hub) subscriptions(client *Client) subscriptionSnapshot {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return subscriptionSnapshot{channelIDs: slices.Clone(client.channelIDs), guildIDs: slices.Clone(client.guildIDs)}
}

// ReconcileGuild invalidates the authorization state of every connected member
// when a guild-wide role or channel mutation is received.
func (h *Hub) ReconcileGuild(ctx context.Context, guildID int64) {
	h.reconcile(ctx, guildID, nil, true)
}

// ReconcileAll refreshes authorization after a Redis subscription reconnects.
func (h *Hub) ReconcileAll(ctx context.Context) {
	h.reconcile(ctx, 0, nil, true)
}

// RunPeriodicReconciliation recovers grants and revocations missed by Redis.
// Unchanged routes need no new snapshot on a periodic check.
func (h *Hub) RunPeriodicReconciliation(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.reconcile(ctx, 0, nil, false)
		}
	}
}

// ReconcileUsers also finds connections that are not yet subscribed to a guild,
// which is necessary when a user joins or creates a guild or a DM.
func (h *Hub) ReconcileUsers(ctx context.Context, guildID int64, userIDs []int64) {
	if len(userIDs) > 0 {
		h.reconcile(ctx, guildID, userIDs, true)
	}
}

func (h *Hub) reconcile(ctx context.Context, guildID int64, userIDs []int64, notifyUnchanged bool) {
	h.subscriptionMu.Lock()
	defer h.subscriptionMu.Unlock()
	h.reconcileLocked(ctx, guildID, userIDs, notifyUnchanged)
}

// The caller holds subscriptionMu exclusively.
func (h *Hub) reconcileLocked(ctx context.Context, guildID int64, userIDs []int64, notifyUnchanged bool) {
	requested := make(map[int64]bool, len(userIDs))
	for _, userID := range userIDs {
		requested[userID] = true
	}

	// Suspend affected routing before querying PostgreSQL. A disconnect during
	// the query can remove a client without allowing reconciliation to revive it.
	h.mu.Lock()
	var affected []*Client
	var ids []int64
	seen := make(map[int64]bool)
	for client := range h.clients {
		selected := requested[client.userID]
		if userIDs == nil {
			selected = guildID == 0 || h.guildClients[guildID][client]
		}
		if !selected {
			continue
		}
		affected = append(affected, client)
		if !seen[client.userID] {
			ids = append(ids, client.userID)
			seen[client.userID] = true
		}
		h.revalidating[client] = make(chan struct{})
		h.detachLocked(client)
	}
	h.mu.Unlock()
	if len(ids) == 0 {
		return
	}
	slices.Sort(ids)

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	snapshots := make(map[int64]subscriptionSnapshot, len(ids))
	var resolveErr error
	// Bound the size of each database lookup while still batching users.
	for start := 0; start < len(ids); start += 128 {
		batch, err := resolveSubscriptions(ctx, h.DB, ids[start:min(start+128, len(ids))])
		if err != nil {
			resolveErr = err
			break
		}
		for userID, snapshot := range batch {
			snapshots[userID] = snapshot
		}
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if resolveErr != nil {
		slog.Error("gateway: subscription reconciliation failed", "guildID", guildID, "err", resolveErr)
		// A reconnect must authenticate and resolve fresh permissions.
		for _, client := range affected {
			h.disconnectLocked(client)
		}
		return
	}
	for _, client := range affected {
		if !h.clients[client] {
			continue
		}
		snapshot := snapshots[client.userID]
		changed := !slices.Equal(client.channelIDs, snapshot.channelIDs) || !slices.Equal(client.guildIDs, snapshot.guildIDs)
		h.attachLocked(client, snapshot)
		if changed || notifyUnchanged {
			h.sendSnapshotLocked(client, guildID)
		}
	}
}

// A full list of string IDs lets the client immediately evict inaccessible
// cached channels, including after reconnect or a missed earlier event.
func (h *Hub) sendSnapshotLocked(client *Client, guildID int64) {
	data := map[string]any{
		"channels": stringIDs(client.channelIDs),
		"guilds":   stringIDs(client.guildIDs),
	}
	if guildID != 0 {
		data["guild_id"] = strconv.FormatInt(guildID, 10)
	}
	h.sendLocked(client, outboundFrame{payload: mustMarshal(map[string]any{
		"op": "DISPATCH", "t": "SUBSCRIPTIONS_UPDATE", "d": data,
	})})
}

func stringIDs(ids []int64) []string {
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		result = append(result, strconv.FormatInt(id, 10))
	}
	return result
}
