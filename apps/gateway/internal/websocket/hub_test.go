package websocket

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	gtwauth "github.com/synapse/gateway/internal/auth"
	"github.com/synapse/permissions"
	"github.com/synapse/ratelimit"
)

type allowTestLimiter struct{}

func (allowTestLimiter) Allow(context.Context, string, string, ratelimit.Policy) (ratelimit.Decision, error) {
	return ratelimit.Decision{Allowed: true}, nil
}

func testClient(hub *Hub, userID int64, channels, guilds []int64) *Client {
	client := &Client{hub: hub, userID: userID, limiter: allowTestLimiter{}, send: make(chan outboundFrame, 16), done: make(chan struct{})}
	session := testSession(userID)
	client.session.Store(&session)
	hub.mu.Lock()
	hub.clients[client] = true
	hub.attachLocked(client, subscriptionSnapshot{channelIDs: channels, guildIDs: guilds})
	hub.mu.Unlock()
	return client
}

func testSession(id int64) gtwauth.Session {
	return gtwauth.Session{ID: id, UserID: id, DeviceID: id, ExpiresAt: time.Now().Add(time.Hour)}
}

func activeSessionRows(sessions ...gtwauth.Session) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"id", "user_id", "device_id", "expires_at"})
	for _, session := range sessions {
		rows.AddRow(session.ID, session.UserID, session.DeviceID, session.ExpiresAt)
	}
	return rows
}

func expectActiveSessions(mock sqlmock.Sqlmock, ids ...int64) {
	var stringsIDs []string
	var sessions []gtwauth.Session
	for _, id := range ids {
		stringsIDs = append(stringsIDs, strconv.FormatInt(id, 10))
		sessions = append(sessions, testSession(id))
	}
	mock.ExpectQuery("SELECT s.id, s.user_id, s.device_id, s.expires_at").WithArgs("{" + strings.Join(stringsIDs, ",") + "}").WillReturnRows(activeSessionRows(sessions...))
}

func snapshotRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"user_id", "guild_id", "channel_id", "is_owner", "base", "everyone_allow", "everyone_deny", "roles_allow", "roles_deny"})
}

func assertSnapshot(t *testing.T, client *Client, channels, guilds []string) {
	t.Helper()
	select {
	case frame := <-client.send:
		var msg struct {
			Type string `json:"t"`
			Data struct {
				Channels []string `json:"channels"`
				Guilds   []string `json:"guilds"`
			} `json:"d"`
		}
		if err := json.Unmarshal(frame.payload, &msg); err != nil {
			t.Fatal(err)
		}
		slices.Sort(msg.Data.Channels)
		slices.Sort(msg.Data.Guilds)
		if msg.Type != "SUBSCRIPTIONS_UPDATE" || !slices.Equal(msg.Data.Channels, channels) || !slices.Equal(msg.Data.Guilds, guilds) {
			t.Fatalf("unexpected snapshot %s", frame.payload)
		}
	default:
		t.Fatal("expected subscription snapshot")
	}
}

func TestHubChannelRefCounting(t *testing.T) {
	hub := NewHub(nil)
	c1 := testClient(hub, 1, []int64{100}, nil)
	c2 := testClient(hub, 2, []int64{100}, nil)
	if len(hub.channelClients[100]) != 2 {
		t.Fatal("expected two subscribers")
	}
	hub.unregister(c1)
	if len(hub.channelClients[100]) != 1 {
		t.Fatal("expected one subscriber")
	}
	hub.unregister(c2)
	if _, ok := hub.channelClients[100]; ok {
		t.Fatal("expected empty channel mapping to be removed")
	}
}

func TestReconcileGuildRevokesAndGrantsAllChannels(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	first := testClient(hub, 1, []int64{100}, []int64{456})
	secondSession := testClient(hub, 1, []int64{100}, []int64{456})
	other := testClient(hub, 2, nil, []int64{456})
	outsider := testClient(hub, 3, []int64{900}, []int64{999})
	view := int64(permissions.VIEW_CHANNEL)
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(100)).WillReturnRows(snapshotRows().AddRow(1, 456, 100, false, view, 0, 0, 0, 0))
	expectActiveSessions(mock, 1)
	hub.BroadcastToChannel(context.Background(), 100, []byte("queued private message"))
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1,2}", int64(0)).WillReturnRows(snapshotRows().
		AddRow(1, 456, 100, false, 0, 0, 0, 0, 0).
		AddRow(1, 456, 101, false, view, 0, 0, 0, 0).
		AddRow(2, 456, 100, false, view, 0, 0, 0, 0))
	expectActiveSessions(mock, 1, 2)
	hub.ReconcileGuild(context.Background(), 456)
	for _, client := range []*Client{first, secondSession} {
		queued := <-client.send
		if hub.canDeliver(client, queued) || hub.channelClients[100][client] || !hub.channelClients[101][client] {
			t.Fatal("revoked channel remained accessible")
		}
		assertSnapshot(t, client, []string{"101"}, []string{"456"})
	}
	if !hub.channelClients[100][other] || !hub.channelClients[900][outsider] {
		t.Fatal("new access or unaffected subscription was lost")
	}
	assertSnapshot(t, other, []string{"100"}, []string{"456"})
	mock.ExpectQuery("WITH memberships AS").WithArgs("{2}", int64(100)).WillReturnRows(snapshotRows().AddRow(2, 456, 100, false, view, 0, 0, 0, 0))
	expectActiveSessions(mock, 2)
	hub.BroadcastToChannel(context.Background(), 100, []byte("new message"))
	if len(first.send) != 0 || len(secondSession.send) != 0 || len(other.send) != 1 || len(outsider.send) != 0 {
		t.Fatal("message routed to incorrect recipients")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileMembershipAndDM(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	client := testClient(hub, 1, nil, nil)
	view := int64(permissions.VIEW_CHANNEL)
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillReturnRows(snapshotRows().
		AddRow(1, 456, 100, false, view, 0, 0, 0, 0).
		AddRow(1, nil, 200, false, 0, 0, 0, 0, 0))
	expectActiveSessions(mock, 1)
	hub.ReconcileUsers(context.Background(), 456, []int64{1})
	assertSnapshot(t, client, []string{"100", "200"}, []string{"456"})
	if !hub.guildClients[456][client] || !hub.channelClients[100][client] || !hub.channelClients[200][client] {
		t.Fatal("membership and DM were not registered")
	}
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillReturnRows(snapshotRows().
		AddRow(1, nil, 200, false, 0, 0, 0, 0, 0))
	expectActiveSessions(mock, 1)
	hub.ReconcileUsers(context.Background(), 456, []int64{1})
	assertSnapshot(t, client, []string{"200"}, nil)
	if hub.guildClients[456][client] || hub.channelClients[100][client] || !hub.channelClients[200][client] {
		t.Fatal("guild removal failed or unrelated DM was removed")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileFailsClosed(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	client := testClient(hub, 1, []int64{100}, []int64{456})
	unaffected := testClient(hub, 2, []int64{200}, []int64{789})
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillReturnError(errors.New("database unavailable"))
	hub.ReconcileGuild(context.Background(), 456)
	select {
	case <-client.done:
	default:
		t.Fatal("expected failed authorization to disconnect client")
	}
	if hub.clients[client] || hub.channelClients[100][client] || hub.guildClients[456][client] || !hub.clients[unaffected] {
		t.Fatal("failed reconciliation left stale routing or disconnected an unrelated user")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileDoesNotReviveDisconnectedClient(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	client := testClient(hub, 1, []int64{100}, []int64{456})
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillDelayFor(100 * time.Millisecond).WillReturnRows(snapshotRows().
		AddRow(1, 456, 100, false, int64(permissions.VIEW_CHANNEL), 0, 0, 0, 0))
	finished := make(chan struct{})
	go func() { hub.ReconcileGuild(context.Background(), 456); close(finished) }()
	deadline := time.After(time.Second)
	for {
		hub.mu.RLock()
		pending := hub.revalidating[client] != nil
		hub.mu.RUnlock()
		if pending {
			break
		}
		select {
		case <-deadline:
			t.Fatal("reconciliation did not start")
		case <-time.After(time.Millisecond):
		}
	}
	hub.unregister(client)
	<-finished
	if hub.clients[client] || hub.channelClients[100][client] || hub.guildClients[456][client] {
		t.Fatal("disconnected client was registered again")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRegistrationAndPermissionUpdateAreSerialized(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	client := &Client{hub: hub, send: make(chan outboundFrame, 16), done: make(chan struct{})}
	view := int64(permissions.VIEW_CHANNEL)
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillDelayFor(100 * time.Millisecond).
		WillReturnRows(snapshotRows().AddRow(1, 456, 100, false, view, 0, 0, 0, 0))
	expectActiveSessions(mock, 1)
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).
		WillReturnRows(snapshotRows().AddRow(1, 456, 100, false, 0, 0, 0, 0, 0))
	expectActiveSessions(mock, 1)

	registered := make(chan error, 1)
	go func() { registered <- hub.register(context.Background(), client, testSession(1)) }()
	// Wait until the registration holds the subscription read lock while
	// resolving its initial snapshot, then start the revocation concurrently.
	deadline := time.After(time.Second)
	for hub.subscriptionMu.TryLock() {
		hub.subscriptionMu.Unlock()
		select {
		case <-deadline:
			t.Fatal("registration did not start")
		case <-time.After(time.Millisecond):
		}
	}
	reconciled := make(chan struct{})
	go func() { hub.ReconcileGuild(context.Background(), 456); close(reconciled) }()
	if err := <-registered; err != nil {
		t.Fatal(err)
	}
	<-reconciled
	<-client.send // READY
	assertSnapshot(t, client, []string{"100"}, []string{"456"})
	assertSnapshot(t, client, nil, []string{"456"})
	if hub.channelClients[100][client] {
		t.Fatal("concurrent registration restored a revoked subscription")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestChannelBroadcastRejectsRevocationBeforeInvalidation(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	first := testClient(hub, 1, []int64{100, 200}, []int64{456})
	secondSession := testClient(hub, 1, []int64{100, 200}, []int64{456})
	allowed := testClient(hub, 2, []int64{100}, []int64{456})
	view := int64(permissions.VIEW_CHANNEL)

	// Permission revocation committed, but its outbox event has not arrived.
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1,2}", int64(100)).WillReturnRows(snapshotRows().
		AddRow(1, 456, 100, false, view, 0, view, 0, 0).
		AddRow(2, 456, 100, false, view, 0, 0, 0, 0))
	expectActiveSessions(mock, 1, 2)
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillReturnRows(snapshotRows().
		AddRow(1, 456, 100, false, view, 0, view, 0, 0).
		AddRow(1, nil, 200, false, 0, 0, 0, 0, 0))
	expectActiveSessions(mock, 1)
	hub.BroadcastToChannel(context.Background(), 100, []byte("message after revocation"))
	for _, client := range []*Client{first, secondSession} {
		assertSnapshot(t, client, []string{"200"}, []string{"456"})
		if len(client.send) != 0 || hub.channelClients[100][client] {
			t.Fatal("revoked client received a message or retained the route")
		}
	}
	if frame := <-allowed.send; string(frame.payload) != "message after revocation" {
		t.Fatalf("allowed recipient got %q", frame.payload)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestGuildBroadcastRejectsRemovedMemberBeforeInvalidation(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	removed := testClient(hub, 1, []int64{100}, []int64{456})
	member := testClient(hub, 2, []int64{100}, []int64{456})
	mock.ExpectQuery("SELECT gm.user_id FROM guild_members").WithArgs(int64(456), "{1,2}").
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(2))
	expectActiveSessions(mock, 1, 2)
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillReturnRows(snapshotRows())
	expectActiveSessions(mock, 1)
	hub.BroadcastToGuild(context.Background(), 456, []byte("private guild event"))
	assertSnapshot(t, removed, nil, nil)
	if len(removed.send) != 0 || hub.channelClients[100][removed] || hub.guildClients[456][removed] {
		t.Fatal("removed member received a guild event or retained a route")
	}
	if len(member.send) != 1 {
		t.Fatal("active member did not receive the guild event")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestScopedBroadcastFailsClosed(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	client := testClient(hub, 1, []int64{100}, []int64{456})
	unaffected := testClient(hub, 2, []int64{200}, nil)
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(100)).WillReturnError(errors.New("database unavailable"))
	hub.BroadcastToChannel(context.Background(), 100, []byte("private message"))
	if len(client.send) != 0 || hub.clients[client] || !hub.clients[unaffected] {
		t.Fatal("failed access query let a message through or disconnected an unrelated client")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPeriodicReconciliationRecoversMissedEvent(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	client := testClient(hub, 1, []int64{100}, []int64{456})
	view := int64(permissions.VIEW_CHANNEL)
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillReturnRows(snapshotRows().
		AddRow(1, 456, 100, false, view, 0, 0, 0, 0))
	expectActiveSessions(mock, 1)
	hub.reconcile(context.Background(), 0, nil, false)
	if len(client.send) != 0 {
		t.Fatal("unchanged periodic snapshot caused a client refresh")
	}
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillReturnRows(snapshotRows().
		AddRow(1, 456, 100, false, 0, 0, 0, 0, 0).
		AddRow(1, 456, 101, false, view, 0, 0, 0, 0))
	expectActiveSessions(mock, 1)
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		hub.RunPeriodicReconciliation(ctx, 100*time.Millisecond)
		close(finished)
	}()
	var frame outboundFrame
	select {
	case frame = <-client.send:
	case <-time.After(2 * time.Second):
		cancel()
		<-finished
		t.Fatal("periodic reconciliation did not run")
	}
	cancel()
	<-finished
	client.send <- frame
	assertSnapshot(t, client, []string{"101"}, []string{"456"})
	if hub.channelClients[100][client] || !hub.channelClients[101][client] {
		t.Fatal("periodic reconciliation failed to repair subscriptions")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBroadcastMemberPresenceAcrossGateways(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	member := testClient(hub, 2, nil, []int64{456})
	// User 1 is online on another gateway, so only user 2 has a local socket.
	mock.ExpectQuery("SELECT gm.user_id FROM guild_members").WithArgs(int64(456), "{1}").
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(1))
	mock.ExpectQuery("SELECT gm.user_id FROM guild_members").WithArgs(int64(456), "{2}").
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(2))
	expectActiveSessions(mock, 2)
	hub.BroadcastMemberPresence(context.Background(), 456, 1)
	select {
	case frame := <-member.send:
		if frame.guildID != 456 || string(frame.payload) != `{"d":{"status":"online","user_id":"1"},"op":"DISPATCH","t":"PRESENCE_UPDATE"}` {
			t.Fatalf("unexpected presence frame %s", frame.payload)
		}
	default:
		t.Fatal("member did not receive online presence")
	}
	// A delayed join event after the user left must not announce their presence.
	mock.ExpectQuery("SELECT gm.user_id FROM guild_members").WithArgs(int64(456), "{1}").
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}))
	hub.BroadcastMemberPresence(context.Background(), 456, 1)
	if len(member.send) != 0 {
		t.Fatal("former member presence was exposed")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSessionRevocationIsolatedToAffectedConnections(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	revoked := testClient(hub, 1, []int64{100}, []int64{456})
	sameToken := testClient(hub, 1, []int64{100}, []int64{456})
	otherSession := testClient(hub, 1, []int64{100}, []int64{456})
	unrelated := testClient(hub, 2, []int64{100}, []int64{456})
	active := testSession(3)
	active.UserID = 1
	otherSession.session.Store(&active)
	// The same token can be open in several browser tabs. User 1's new
	// session survives even if an old revocation event is delivered twice.
	pending := outboundFrame{payload: []byte("queued private message"), channelID: 100}
	revoked.enqueue(pending)
	mock.ExpectQuery("SELECT s.id, s.user_id, s.device_id, s.expires_at").WithArgs("{1,3}").WillReturnRows(activeSessionRows(active))
	hub.ReconcileSessions(context.Background(), 1)
	for _, client := range []*Client{revoked, sameToken} {
		if client.isOpen() || hub.clients[client] || hub.channelClients[100][client] || hub.guildClients[456][client] || hub.canDeliver(client, pending) || hub.canDeliver(client, outboundFrame{}) {
			t.Fatal("revoked session retained access")
		}
	}
	mock.ExpectQuery("SELECT s.id, s.user_id, s.device_id, s.expires_at").WithArgs("{3}").WillReturnRows(activeSessionRows(active))
	hub.ReconcileSessions(context.Background(), 1)
	if !hub.clients[otherSession] || !hub.clients[unrelated] || !otherSession.isOpen() || !unrelated.isOpen() {
		t.Fatal("unaffected session was disconnected")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestUserBroadcastChecksRevocationBeforeInvalidation(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	client := testClient(hub, 1, nil, nil)
	mock.ExpectQuery("SELECT s.id, s.user_id, s.device_id, s.expires_at").WithArgs("{1}").WillReturnRows(activeSessionRows())
	hub.BroadcastToUser(context.Background(), 1, []byte("private notification"))
	if len(client.send) != 0 || client.isOpen() || hub.clients[client] {
		t.Fatal("revoked socket received user event")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRegistrationRejectsRevokedSession(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	client := &Client{hub: hub, send: make(chan outboundFrame, 16), done: make(chan struct{})}
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillReturnRows(snapshotRows())
	mock.ExpectQuery("SELECT s.id, s.user_id, s.device_id, s.expires_at").WithArgs("{1}").WillReturnRows(activeSessionRows())
	err = hub.register(context.Background(), client, testSession(1))
	if !errors.Is(err, gtwauth.ErrInvalidSession) || hub.clients[client] || len(client.send) != 0 {
		t.Fatalf("invalid session registered: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSessionReconciliationRecoversMissedRevocation(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	client := testClient(hub, 1, []int64{100}, []int64{456})
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillReturnRows(snapshotRows().AddRow(1, 456, 100, false, int64(permissions.VIEW_CHANNEL), 0, 0, 0, 0))
	mock.ExpectQuery("SELECT s.id, s.user_id, s.device_id, s.expires_at").WithArgs("{1}").WillReturnRows(activeSessionRows())
	hub.reconcile(context.Background(), 0, nil, false)
	if len(client.send) != 0 || client.isOpen() || hub.clients[client] {
		t.Fatal("periodic reconciliation retained revoked session")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSessionRevalidationHoldsQueuedFrames(t *testing.T) {
	for _, tc := range []struct {
		name  string
		valid bool
		fail  bool
	}{
		{"revoked", false, false},
		{"valid", true, false},
		{"database unavailable", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			started := make(chan struct{})
			release := make(chan struct{})
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherFunc(func(expected, actual string) error {
				close(started)
				<-release
				return sqlmock.QueryMatcherRegexp.Match(expected, actual)
			})))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			hub := NewHub(db)
			client := testClient(hub, 1, []int64{100}, []int64{456})
			other := testClient(hub, 2, []int64{100}, []int64{456})
			expectation := mock.ExpectQuery("SELECT s.id, s.user_id, s.device_id, s.expires_at").WithArgs("{1}")
			switch {
			case tc.fail:
				expectation.WillReturnError(errors.New("database unavailable"))
			case tc.valid:
				expectation.WillReturnRows(activeSessionRows(testSession(1)))
			default:
				expectation.WillReturnRows(activeSessionRows())
			}

			finished := make(chan struct{})
			go func() {
				hub.ReconcileSessions(context.Background(), 1)
				close(finished)
			}()
			select {
			case <-started:
			case <-time.After(time.Second):
				close(release)
				t.Fatal("session check did not start")
			}
			var checks []chan bool
			for _, frame := range []outboundFrame{
				{channelID: 100, payload: []byte("private message")},
				{guildID: 456, payload: []byte("guild event")},
				{payload: []byte("private notification")},
			} {
				if !hub.canDeliver(other, frame) {
					close(release)
					<-finished
					t.Fatal("unrelated connection was suspended")
				}
				result := make(chan bool, 1)
				checks = append(checks, result)
				go func() { result <- hub.canDeliver(client, frame) }()
			}
			// All three kinds of queued frames must wait for the database.
			for _, result := range checks {
				select {
				case allowed := <-result:
					close(release)
					<-finished
					t.Fatalf("delivery returned %v during session revalidation", allowed)
				case <-time.After(20 * time.Millisecond):
				}
			}
			close(release)
			<-finished
			for _, result := range checks {
				select {
				case allowed := <-result:
					if allowed != tc.valid {
						t.Fatalf("delivery = %v; want %v", allowed, tc.valid)
					}
				case <-time.After(time.Second):
					t.Fatal("delivery did not resume after revalidation")
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestOverlappingRevalidationDoesNotResumeDeliveryEarly(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hub := NewHub(db)
	client := testClient(hub, 1, []int64{100}, nil)
	hub.mu.Lock()
	hub.beginRevalidationLocked(client)
	hub.mu.Unlock()

	expectActiveSessions(mock, 1)
	hub.ReconcileSessions(context.Background(), 1)
	result := make(chan bool, 1)
	go func() { result <- hub.canDeliver(client, outboundFrame{payload: []byte("private notification")}) }()
	select {
	case allowed := <-result:
		t.Fatalf("delivery returned %v while another check was pending", allowed)
	case <-time.After(20 * time.Millisecond):
	}
	hub.mu.Lock()
	hub.finishRevalidationLocked(client)
	hub.mu.Unlock()
	select {
	case allowed := <-result:
		if !allowed {
			t.Fatal("valid connection did not resume")
		}
	case <-time.After(time.Second):
		t.Fatal("delivery did not resume")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
