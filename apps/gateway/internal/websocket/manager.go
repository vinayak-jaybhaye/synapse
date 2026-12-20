// Package websocket manages WebSocket client connections, upgrades, read/write pumps,
// and inbound client event parsing.
package websocket

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
	gtwauth "github.com/synapse/gateway/internal/auth"
	"github.com/synapse/gateway/internal/presence"
)

// WebSocket Timing and Size Limits
const (
	writeWait                = 10 * time.Second // Write timeout
	pongWait                 = 60 * time.Second // Pong timeout
	pingPeriod               = 50 * time.Second // Must be less than pongWait
	maxMessageSize           = 8192             // Maximum frame size 8KB
	typingChannelInterval    = 3 * time.Second
	typingConnectionInterval = 250 * time.Millisecond
	closeInvalidSession      = 4001 // Application close code for invalid credentials.
)

// MessageType mirrors the event type discriminator used on the wire.
type MessageType string

const (
	Ping             MessageType = "PING"
	Pong             MessageType = "PONG"
	Identify         MessageType = "IDENTIFY"
	Ready            MessageType = "READY"
	SubscribeGuild   MessageType = "SUBSCRIBE_GUILD"
	ChatMessage      MessageType = "CHAT_MESSAGE"
	VoiceStateUpdate MessageType = "VOICE_STATE_UPDATE"
)

// InboundMessage is a typed envelope for messages received from clients.
type InboundMessage struct {
	Type MessageType     `json:"type"`
	Data json.RawMessage `json:"data,omitempty"`
}

// OutboundMessage is a typed envelope for messages sent to clients.
type OutboundMessage struct {
	Type MessageType `json:"type"`
	Data any         `json:"data,omitempty"`
}

// Client represents a single active WebSocket client connection.
// It maintains connection state, subscription lists, and write channels.
type Client struct {
	hub               *Hub               // Reference to the central connection Hub.
	conn              *websocket.Conn    // Underlying WebSocket connection.
	send              chan outboundFrame // Buffered outbound frames with authorization scope.
	done              chan struct{}
	closeOnce         sync.Once
	session           atomic.Pointer[gtwauth.Session]
	lastHeartbeat     time.Time
	userID            int64         // Authenticated user ID (0 if unauthorized).
	connID            string        // Unique random UUID for this specific connection.
	channelIDs        []int64       // List of channel IDs the user is currently subscribed to.
	guildIDs          []int64       // List of guild IDs the user is currently subscribed to.
	db                *sql.DB       // Postgres connection pool.
	rdb               *redis.Client // Redis connection pool.
	cookieToken       string        // Session cookie captured at upgrade.
	browserClient     bool
	lastTyping        map[int64]time.Time // Throttling tracker for typing events per channel.
	lastTypingAttempt time.Time           // Bounds authorization lookups across channels.
	lastPresenceReq   map[int64]time.Time // Throttling tracker for REQUEST_GUILD_PRESENCE per guild.
}

// ServeWS upgrades an HTTP connection to WebSocket and starts read/write pumps.
// Browsers always supply an Origin; origin-less native clients can authenticate
// using explicit credentials in IDENTIFY.
func ServeWS(hub *Hub, db *sql.DB, rdb *redis.Client, cookieName string, allowedOrigins map[string]bool, w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			return origin == "" || (origin != "null" && allowedOrigins[origin])
		},
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Error("gateway: websocket upgrade failed", "err", err)
		return
	}

	var cookieToken string
	if cookie, err := r.Cookie(cookieName); err == nil {
		cookieToken = cookie.Value
	}

	client := &Client{
		hub:             hub,
		conn:            conn,
		send:            make(chan outboundFrame, 256),
		done:            make(chan struct{}),
		db:              db,
		rdb:             rdb,
		cookieToken:     cookieToken,
		browserClient:   origin != "",
		connID:          uuid.NewString(),
		lastTyping:      make(map[int64]time.Time),
		lastPresenceReq: make(map[int64]time.Time),
	}

	// Send HELLO immediately per the protocol
	client.sendControl(mustMarshal(map[string]any{
		"op": "HELLO",
		"d": map[string]any{
			"heartbeat_interval": 45000,
		},
	}))

	go client.writePump()
	go client.readPump()
}

// close stops the writer and closes the network connection exactly once. The
// send queue stays open so concurrent producers cannot panic on a closed channel.
func (c *Client) close() {
	c.closeWithCode(0, "")
}

func (c *Client) closeWithCode(code int, reason string) {
	c.closeOnce.Do(func() {
		if c.done != nil {
			close(c.done)
		}
		if c.conn != nil {
			if code == 0 {
				c.conn.Close()
			} else {
				// Stop the pumps immediately, while allowing the close frame
				// to reach the peer without holding the hub lock on network I/O.
				go func() {
					_ = c.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(time.Second))
					c.conn.Close()
				}()
			}
		}
	})
}

func (c *Client) isOpen() bool {
	select {
	case <-c.done:
		return false
	default:
	}
	if session := c.session.Load(); session != nil && !time.Now().Before(session.ExpiresAt) {
		c.closeWithCode(closeInvalidSession, "invalid session")
		return false
	}
	return true
}

func (c *Client) expireSession(session gtwauth.Session) {
	timer := time.NewTimer(time.Until(session.ExpiresAt))
	defer timer.Stop()
	select {
	case <-timer.C:
		c.closeWithCode(closeInvalidSession, "invalid session")
	case <-c.done:
	}
}

// Inbound authenticated actions use the same live session check as fan-out.
func (c *Client) validateSession(ctx context.Context) bool {
	if !c.isOpen() {
		return false
	}
	c.hub.validateClients(ctx, []*Client{c})
	return c.isOpen()
}

func (c *Client) enqueue(frame outboundFrame) bool {
	if !c.isOpen() {
		return false
	}
	select {
	case c.send <- frame:
		return true
	case <-c.done:
		return false
	default:
		return false
	}
}

func (c *Client) sendControl(payload []byte) {
	if !c.enqueue(outboundFrame{payload: payload}) {
		c.close()
	}
}

// readPump reads from the WebSocket and handles incoming messages.
func (c *Client) readPump() {
	// Executes after readPump terminates, cleanup happens regardless of how the pump exits.
	defer func() {
		c.hub.unregister(c)

		if c.userID != 0 {
			// If client was authenticated, remove user presence.
			wentOffline, _ := presence.MarkOffline(context.Background(), c.rdb, c.userID, c.connID)
			if wentOffline {
				// If no other clients for this user are online after 20s, broadcast offline status.
				time.AfterFunc(20*time.Second, func() {
					stillOnline, _ := presence.IsUserOnline(context.Background(), c.rdb, c.userID)
					if !stillOnline {
						c.fanoutPresence("offline")
					}
				})
			}
		}
	}()

	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, rawMsg, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				var closeErr *websocket.CloseError
				if errors.As(err, &closeErr) {
					slog.Warn("gateway: unexpected close", "userID", c.userID, "close_code", closeErr.Code)
				} else {
					slog.Warn("gateway: unexpected close", "userID", c.userID, "err", err)
				}
			}
			break
		}
		c.handleMessage(rawMsg)
		if !c.isOpen() {
			return
		}
	}
}

// writePump drains the send channel and writes to the WebSocket.
func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.close()
	}()

	for {
		select {
		case <-c.done:
			return
		case frame := <-c.send:
			if !c.hub.canDeliver(c, frame) {
				continue
			}
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.TextMessage, frame.payload); err != nil {
				return
			}

		case <-ticker.C:
			if !c.isOpen() {
				return
			}
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// handleMessage routes inbound messages to the appropriate handler.
func (c *Client) handleMessage(raw []byte) {
	if !c.isOpen() {
		return
	}
	var msg struct {
		Op   string          `json:"op"`
		Data json.RawMessage `json:"d"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		return
	}

	switch msg.Op {
	case "HEARTBEAT":
		if c.userID != 0 && time.Since(c.lastHeartbeat) >= time.Second {
			c.lastHeartbeat = time.Now()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			valid := c.validateSession(ctx)
			cancel()
			if !valid {
				return
			}
			isOnline, _ := presence.MarkOnline(context.Background(), c.rdb, c.userID, c.connID)
			if isOnline {
				c.fanoutPresence("online")
			}
		}
		c.sendControl(mustMarshal(map[string]any{"op": "HEARTBEAT_ACK"}))
		c.conn.SetReadDeadline(time.Now().Add(pongWait))

	case "IDENTIFY":
		c.handleIdentify(msg.Data)

	case "TYPING_START":
		c.handleTypingStart(msg.Data)

	case "REQUEST_GUILD_PRESENCE":
		c.handleRequestGuildPresence(msg.Data)
	}
}

func (c *Client) handleIdentify(data json.RawMessage) {
	// An identified connection is bound to its original user and subscriptions.
	if c.userID != 0 {
		c.closeWithCode(websocket.ClosePolicyViolation, "already identified")
		return
	}

	var payload struct {
		Token     string `json:"token"`
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return
	}

	token := payload.Token
	if c.browserClient {
		if payload.Token != "" || payload.SessionID == "" {
			c.closeWithCode(websocket.ClosePolicyViolation, "cookie session identification required")
			return
		}
		token = c.cookieToken
	} else if token != "" && c.cookieToken != "" && c.cookieToken != token {
		c.closeWithCode(websocket.ClosePolicyViolation, "conflicting session credentials")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, err := gtwauth.ValidateSession(ctx, c.db, token)
	// An old tab can reconnect after a different login has replaced its cookie.
	// Keep the connection scoped to the public session ID that tab expects.
	if err == nil && payload.SessionID != "" && payload.SessionID != strconv.FormatInt(session.ID, 10) {
		err = gtwauth.ErrInvalidSession
	}
	if err == nil {
		// Resolve and register atomically with permission and session reconciliation.
		err = c.hub.register(ctx, c, session)
	}
	if err != nil {
		if errors.Is(err, gtwauth.ErrInvalidSession) {
			c.closeWithCode(closeInvalidSession, "invalid session")
		} else {
			slog.Error("gateway: identification failed", "err", err)
			c.close()
		}
		return
	}
	go c.expireSession(session)

	// Update presence after registration; a closed connection must not mark itself online.
	select {
	case <-c.done:
		return
	default:
	}
	isOnline, _ := presence.MarkOnline(context.Background(), c.rdb, c.userID, c.connID)
	if isOnline {
		c.fanoutPresence("online")
	}

}

func (c *Client) handleTypingStart(data json.RawMessage) {
	if c.userID == 0 {
		return
	}
	select {
	case <-c.done:
		return
	default:
	}
	var payload struct {
		ChannelID int64 `json:"channel_id,string"`
	}
	if err := json.Unmarshal(data, &payload); err != nil || payload.ChannelID <= 0 {
		return
	}

	now := time.Now()
	if now.Sub(c.lastTypingAttempt) < typingConnectionInterval {
		return
	}
	if now.Sub(c.lastTyping[payload.ChannelID]) < typingChannelInterval {
		return
	}

	// Reject arbitrary channel IDs before creating rate-limit entries or
	// querying the database. The snapshot alone cannot authorize a publish.
	if !c.hub.hasChannelSubscription(c, payload.ChannelID) {
		return
	}

	c.lastTypingAttempt = now
	for channelID, last := range c.lastTyping {
		if now.Sub(last) >= typingChannelInterval {
			delete(c.lastTyping, channelID)
		}
	}
	c.lastTyping[payload.ChannelID] = now

	// Typing is ephemeral. Recheck the current sender's access and DM blocks
	// even when the gateway has not received the permission invalidation yet.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if !c.validateSession(ctx) {
		return
	}
	allowed, err := resolveTypingAccess(ctx, c.db, c.userID, payload.ChannelID)
	if err != nil || !allowed || ctx.Err() != nil || !c.hub.hasChannelSubscription(c, payload.ChannelID) {
		return
	}
	select {
	case <-c.done:
		return
	default:
	}

	// Broadcast
	msg := map[string]any{
		"op": "DISPATCH",
		"t":  "TYPING_START",
		"d": map[string]any{
			"user_id":    strconv.FormatInt(c.userID, 10),
			"channel_id": strconv.FormatInt(payload.ChannelID, 10),
		},
	}
	b, _ := json.Marshal(msg)
	c.rdb.Publish(ctx, fmt.Sprintf("channel:%d", payload.ChannelID), string(b))
}

func (c *Client) fanoutPresence(status string) {
	msg := map[string]any{
		"op": "DISPATCH",
		"t":  "PRESENCE_UPDATE",
		"d": map[string]any{
			"user_id": strconv.FormatInt(c.userID, 10),
			"status":  status,
		},
	}
	b, _ := json.Marshal(msg)
	snapshot := c.hub.subscriptions(c)
	for _, gid := range snapshot.guildIDs {
		c.rdb.Publish(context.Background(), fmt.Sprintf("guild:%d", gid), string(b))
	}
	for _, cid := range snapshot.channelIDs {
		c.rdb.Publish(context.Background(), fmt.Sprintf("channel:%d", cid), string(b))
	}
}

func mustMarshal(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func (c *Client) handleRequestGuildPresence(data json.RawMessage) {
	if c.userID == 0 {
		return
	}
	var payload struct {
		GuildID int64 `json:"guild_id,string"`
	}
	if err := json.Unmarshal(data, &payload); err != nil || payload.GuildID <= 0 {
		return
	}

	if !c.hub.canDeliver(c, outboundFrame{guildID: payload.GuildID}) {
		return
	}

	// Rate limiting (per-connection, per-guild)
	now := time.Now()
	if last, ok := c.lastPresenceReq[payload.GuildID]; ok {
		if now.Sub(last) < 5*time.Second {
			return
		}
	}
	c.lastPresenceReq[payload.GuildID] = now

	// Check authorization in the same statement that reads the member list,
	// even when the gateway has not yet received a membership invalidation.
	query := `SELECT gm.user_id FROM guild_members gm
		JOIN guilds g ON g.id = gm.guild_id
		WHERE g.id = $1 AND g.deleted_at IS NULL AND (g.owner_id = $2 OR EXISTS (
			SELECT 1 FROM guild_members requester WHERE requester.guild_id = g.id AND requester.user_id = $2
		))`
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if !c.validateSession(ctx) {
		return
	}
	rows, err := c.db.QueryContext(ctx, query, payload.GuildID, c.userID)
	if err != nil {
		return
	}
	defer rows.Close()

	var memberIDs []int64
	for rows.Next() {
		var uid int64
		if err := rows.Scan(&uid); err == nil {
			memberIDs = append(memberIDs, uid)
		}
	}

	if len(memberIDs) == 0 {
		return
	}

	// Pipelined ZCOUNT for every member ID
	timeSlice, err := c.rdb.Time(context.Background()).Result()
	if err != nil {
		return
	}
	nowStr := fmt.Sprintf("%d", timeSlice.Unix())

	pipe := c.rdb.Pipeline()
	var cmds []*redis.IntCmd
	for _, uid := range memberIDs {
		cmds = append(cmds, pipe.ZCount(context.Background(), fmt.Sprintf("presence:%d", uid), nowStr, "+inf"))
	}
	_, _ = pipe.Exec(context.Background())

	type PresenceItem struct {
		UserID int64  `json:"user_id,string"`
		Status string `json:"status"`
	}
	presences := make([]PresenceItem, len(memberIDs))

	for i, cmd := range cmds {
		status := "offline"
		if count, err := cmd.Result(); err == nil && count > 0 {
			status = "online"
		}
		presences[i] = PresenceItem{
			UserID: memberIDs[i],
			Status: status,
		}
	}

	frame := outboundFrame{guildID: payload.GuildID, payload: mustMarshal(map[string]any{
		"op": "DISPATCH",
		"t":  "GUILD_PRESENCE_BULK",
		"d": map[string]any{
			"guild_id":  strconv.FormatInt(payload.GuildID, 10),
			"presences": presences,
		},
	})}
	if !c.enqueue(frame) {
		c.close()
	}
}
