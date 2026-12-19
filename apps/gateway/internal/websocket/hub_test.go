package websocket

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/synapse/permissions"
)

func testClient(hub *Hub, userID int64, channels, guilds []int64) *Client {
	client := &Client{hub: hub, userID: userID, send: make(chan outboundFrame, 16), done: make(chan struct{})}
	hub.mu.Lock()
	hub.clients[client] = true
	hub.attachLocked(client, subscriptionSnapshot{channelIDs: channels, guildIDs: guilds})
	hub.mu.Unlock()
	return client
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
	hub.BroadcastToChannel(context.Background(), 100, []byte("queued private message"))
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1,2}", int64(0)).WillReturnRows(snapshotRows().
		AddRow(1, 456, 100, false, 0, 0, 0, 0, 0).
		AddRow(1, 456, 101, false, view, 0, 0, 0, 0).
		AddRow(2, 456, 100, false, view, 0, 0, 0, 0))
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
	hub.ReconcileUsers(context.Background(), 456, []int64{1})
	assertSnapshot(t, client, []string{"100", "200"}, []string{"456"})
	if !hub.guildClients[456][client] || !hub.channelClients[100][client] || !hub.channelClients[200][client] {
		t.Fatal("membership and DM were not registered")
	}
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillReturnRows(snapshotRows().
		AddRow(1, nil, 200, false, 0, 0, 0, 0, 0))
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
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).
		WillReturnRows(snapshotRows().AddRow(1, 456, 100, false, 0, 0, 0, 0, 0))

	registered := make(chan error, 1)
	go func() { registered <- hub.register(context.Background(), client, 1) }()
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
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillReturnRows(snapshotRows().
		AddRow(1, 456, 100, false, view, 0, view, 0, 0).
		AddRow(1, nil, 200, false, 0, 0, 0, 0, 0))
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
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillReturnRows(snapshotRows())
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
	hub.reconcile(context.Background(), 0, nil, false)
	if len(client.send) != 0 {
		t.Fatal("unchanged periodic snapshot caused a client refresh")
	}
	mock.ExpectQuery("WITH memberships AS").WithArgs("{1}", int64(0)).WillReturnRows(snapshotRows().
		AddRow(1, 456, 100, false, 0, 0, 0, 0, 0).
		AddRow(1, 456, 101, false, view, 0, 0, 0, 0))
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
