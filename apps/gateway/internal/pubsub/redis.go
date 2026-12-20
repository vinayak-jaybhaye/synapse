// Package pubsub handles the bridge between API events (transported via Redis Pub/Sub)
// and the local Gateway Hub. It listens to global events and updates local subscriptions or dispatches messages.
package pubsub

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/synapse/gateway/internal/presence"
	"github.com/synapse/gateway/internal/websocket"
)

// Subscriber listens to Redis Pub/Sub using pattern subscriptions and fan-outs
// all events to connected WebSocket clients via the Hub.
type eventHub interface {
	ReconcileAll(context.Context)
	ReconcileGuild(context.Context, int64)
	ReconcileUsers(context.Context, int64, []int64)
	BroadcastToChannel(context.Context, int64, []byte)
	BroadcastToGuild(context.Context, int64, []byte)
	BroadcastToUser(context.Context, int64, []byte)
	ReconcileSessions(context.Context, int64)
	BroadcastMemberPresence(context.Context, int64, int64)
}

type Subscriber struct {
	hub          eventHub
	pubsub       *redis.PubSub
	isUserOnline func(context.Context, int64) (bool, error)
}

// New creates a new Redis Pub/Sub subscriber that listens to all channel and
// guild events using pattern subscriptions. This ensures events for newly
// created channels (e.g. DMs, voice channels) are received without requiring
// dynamic subscribe/unsubscribe calls on the Redis connection.
func New(rdb *redis.Client, hub *websocket.Hub) *Subscriber {
	// Use PSubscribe with glob patterns so we receive ALL channel:*, guild:*, user:*, and notification:*
	// messages globally. The Hub's internal maps handle per-client filtering.
	ps := rdb.PSubscribe(context.Background(), "channel:*", "guild:*", "user:*", "notification:*")

	s := &Subscriber{
		hub:    hub,
		pubsub: ps,
		isUserOnline: func(ctx context.Context, userID int64) (bool, error) {
			return presence.IsUserOnline(ctx, rdb, userID)
		},
	}

	return s
}

// Run blocks and continuously reads from the active Redis subscriptions.
func (s *Subscriber) Run(ctx context.Context) {
	slog.Info("gateway: Redis Pub/Sub subscriber started (pattern mode: channel:*, guild:*, user:*)")

	defer s.pubsub.Close()
	ch := s.pubsub.ChannelWithSubscriptions()

	for {
		select {
		case <-ctx.Done():
			return
		case item, ok := <-ch:
			if !ok {
				return
			}
			switch event := item.(type) {
			case *redis.Subscription:
				// The first subscription acknowledgement also arrives on reconnect.
				// Re-read permissions before delivering events from the restored stream.
				if event.Kind == "psubscribe" && event.Count == 1 {
					s.hub.ReconcileAll(ctx)
				}
			case *redis.Message:
				s.handleMessage(ctx, event)
			}
		}
	}
}

// Permission events are invalidation signals. Reconciliation always reads the
// current database state, including when events are duplicated or reordered.
func (s *Subscriber) handleMessage(ctx context.Context, msg *redis.Message) {
	parts := strings.Split(msg.Channel, ":")
	if len(parts) != 2 {
		return
	}
	aggregateID, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || aggregateID <= 0 {
		return
	}

	payload := []byte(msg.Payload)
	var env struct {
		Type string          `json:"t"`
		Data json.RawMessage `json:"d"`
	}
	if err := json.Unmarshal(payload, &env); err != nil {
		return
	}

	switch parts[0] {
	case "channel":
		if env.Type == "CHANNEL_PERMISSIONS_UPDATE" {
			var data struct {
				GuildID int64 `json:"guild_id,string"`
			}
			if err := json.Unmarshal(env.Data, &data); err != nil || data.GuildID <= 0 {
				s.hub.ReconcileAll(ctx)
			} else {
				s.hub.ReconcileGuild(ctx, data.GuildID)
			}
			return
		}
		s.hub.BroadcastToChannel(ctx, aggregateID, payload)
	case "guild":
		switch env.Type {
		case "GUILD_ROLE_CREATE", "GUILD_ROLE_UPDATE", "GUILD_ROLE_DELETE", "GUILD_UPDATE":
			s.hub.ReconcileGuild(ctx, aggregateID)
		case "GUILD_MEMBER_UPDATE", "GUILD_MEMBER_ADD", "GUILD_MEMBER_REMOVE", "GUILD_BAN_ADD":
			var data struct {
				UserID int64 `json:"user_id,string"`
			}
			if err := json.Unmarshal(env.Data, &data); err != nil || data.UserID <= 0 {
				s.hub.ReconcileGuild(ctx, aggregateID)
			} else {
				s.hub.ReconcileUsers(ctx, aggregateID, []int64{data.UserID})
				if env.Type == "GUILD_MEMBER_ADD" {
					s.announceOnlineMember(ctx, aggregateID, data.UserID)
				}
			}
		case "CHANNEL_CREATE", "CHANNEL_UPDATE", "CHANNEL_DELETE":
			s.hub.ReconcileGuild(ctx, aggregateID)
			// Only clients authorized for this channel may receive its metadata.
			// Lost access and deletions are conveyed by the subscription snapshot.
			if env.Type != "CHANNEL_DELETE" {
				var data struct {
					ID int64 `json:"id,string"`
				}
				if err := json.Unmarshal(env.Data, &data); err == nil && data.ID > 0 {
					s.hub.BroadcastToChannel(ctx, data.ID, payload)
				}
			}
			return
		case "VOICE_STATE_UPDATE":
			var data struct {
				State struct {
					ChannelID int64 `json:"channel_id,string"`
				} `json:"state"`
			}
			if err := json.Unmarshal(env.Data, &data); err == nil && data.State.ChannelID > 0 {
				s.hub.BroadcastToChannel(ctx, data.State.ChannelID, payload)
			}
			return
		}
		s.hub.BroadcastToGuild(ctx, aggregateID, payload)
	case "user":
		if env.Type == "USER_SESSIONS_INVALIDATED" {
			s.hub.ReconcileSessions(ctx, aggregateID)
			return
		}
		if env.Type == "USER_DM_CREATE" {
			var data struct {
				ChannelID int64 `json:"channel_id,string"`
				User1ID   int64 `json:"user1_id,string"`
				User2ID   int64 `json:"user2_id,string"`
			}
			if err := json.Unmarshal(env.Data, &data); err == nil && data.ChannelID > 0 && data.User1ID > 0 && data.User2ID > 0 {
				s.hub.ReconcileUsers(ctx, 0, []int64{data.User1ID, data.User2ID})
				s.hub.BroadcastToChannel(ctx, data.ChannelID, payload)
			}
			return
		}
		s.hub.BroadcastToUser(ctx, aggregateID, payload)
	case "notification":
		s.hub.BroadcastToUser(ctx, aggregateID, payload)
	}
}

func (s *Subscriber) announceOnlineMember(ctx context.Context, guildID, userID int64) {
	queryCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	online, err := s.isUserOnline(queryCtx, userID)
	if err != nil {
		slog.Warn("gateway: failed to read joined member presence", "userID", userID, "err", err)
		return
	}
	if online {
		// Each gateway sends to its local subscribers exactly once, using the
		// shared presence state even when the joining user lives on another node.
		s.hub.BroadcastMemberPresence(ctx, guildID, userID)
	}
}
