package pubsub

import (
	"context"
	"reflect"
	"testing"

	"github.com/redis/go-redis/v9"
)

type hubCall struct {
	action string
	id     int64
	users  []int64
}

type recordingHub struct{ calls []hubCall }

func (h *recordingHub) ReconcileAll(context.Context) {
	h.calls = append(h.calls, hubCall{action: "all"})
}
func (h *recordingHub) ReconcileGuild(_ context.Context, id int64) {
	h.calls = append(h.calls, hubCall{action: "reconcile guild", id: id})
}
func (h *recordingHub) ReconcileUsers(_ context.Context, guildID int64, users []int64) {
	h.calls = append(h.calls, hubCall{action: "reconcile users", id: guildID, users: users})
}
func (h *recordingHub) BroadcastToChannel(_ context.Context, id int64, _ []byte) {
	h.calls = append(h.calls, hubCall{action: "channel", id: id})
}
func (h *recordingHub) BroadcastToGuild(_ context.Context, id int64, _ []byte) {
	h.calls = append(h.calls, hubCall{action: "guild", id: id})
}
func (h *recordingHub) ReconcileSessions(_ context.Context, id int64) {
	h.calls = append(h.calls, hubCall{action: "reconcile sessions", id: id})
}
func (h *recordingHub) BroadcastToUser(_ context.Context, id int64, _ []byte) {
	h.calls = append(h.calls, hubCall{action: "user", id: id})
}

func (h *recordingHub) BroadcastMemberPresence(_ context.Context, guildID, userID int64) {
	h.calls = append(h.calls, hubCall{action: "member presence", id: guildID, users: []int64{userID}})
}

func TestPermissionEventsReconcileBeforeFanout(t *testing.T) {
	for _, tc := range []struct {
		name, stream, event, data string
		want                      []hubCall
	}{
		{"role create", "guild:10", "GUILD_ROLE_CREATE", `{"id":"20"}`, []hubCall{{action: "reconcile guild", id: 10}, {action: "guild", id: 10}}},
		{"role update", "guild:10", "GUILD_ROLE_UPDATE", `{"id":"20","permissions":"0"}`, []hubCall{{action: "reconcile guild", id: 10}, {action: "guild", id: 10}}},
		{"role delete", "guild:10", "GUILD_ROLE_DELETE", `{"id":"20"}`, []hubCall{{action: "reconcile guild", id: 10}, {action: "guild", id: 10}}},
		{"role assignment", "guild:10", "GUILD_MEMBER_UPDATE", `{"user_id":"30"}`, []hubCall{{action: "reconcile users", id: 10, users: []int64{30}}, {action: "guild", id: 10}}},
		{"member joins", "guild:10", "GUILD_MEMBER_ADD", `{"user_id":"30"}`, []hubCall{{action: "reconcile users", id: 10, users: []int64{30}}, {action: "member presence", id: 10, users: []int64{30}}, {action: "guild", id: 10}}},
		{"member removed", "guild:10", "GUILD_MEMBER_REMOVE", `{"user_id":"30"}`, []hubCall{{action: "reconcile users", id: 10, users: []int64{30}}, {action: "guild", id: 10}}},
		{"member banned", "guild:10", "GUILD_BAN_ADD", `{"user_id":"30"}`, []hubCall{{action: "reconcile users", id: 10, users: []int64{30}}, {action: "guild", id: 10}}},
		{"channel created", "guild:10", "CHANNEL_CREATE", `{"id":"40"}`, []hubCall{{action: "reconcile guild", id: 10}, {action: "channel", id: 40}}},
		{"channel updated", "guild:10", "CHANNEL_UPDATE", `{"id":"40"}`, []hubCall{{action: "reconcile guild", id: 10}, {action: "channel", id: 40}}},
		{"channel deleted", "guild:10", "CHANNEL_DELETE", `{"id":"40"}`, []hubCall{{action: "reconcile guild", id: 10}}},
		{"override updated", "channel:40", "CHANNEL_PERMISSIONS_UPDATE", `{"guild_id":"10","channel_id":"40","is_restricted":false}`, []hubCall{{action: "reconcile guild", id: 10}}},
		{"DM created", "user:40", "USER_DM_CREATE", `{"channel_id":"40","user1_id":"30","user2_id":"31"}`, []hubCall{{action: "reconcile users", users: []int64{30, 31}}, {action: "channel", id: 40}}},
		{"voice state", "guild:10", "VOICE_STATE_UPDATE", `{"state":{"channel_id":"40"}}`, []hubCall{{action: "channel", id: 40}}},
		{"session invalidation", "user:30", "USER_SESSIONS_INVALIDATED", `{"user_id":"30"}`, []hubCall{{action: "reconcile sessions", id: 30}}},
		{"ordinary message", "channel:40", "MESSAGE_CREATE", `{}`, []hubCall{{action: "channel", id: 40}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hub := &recordingHub{}
			s := &Subscriber{hub: hub, isUserOnline: func(context.Context, int64) (bool, error) { return true, nil }}
			s.handleMessage(context.Background(), &redis.Message{Channel: tc.stream, Payload: `{"op":"DISPATCH","t":"` + tc.event + `","d":` + tc.data + `}`})
			if !reflect.DeepEqual(hub.calls, tc.want) {
				t.Fatalf("routing calls = %#v, want %#v", hub.calls, tc.want)
			}
		})
	}
}

func TestOfflineMemberJoinDoesNotAnnounceOnline(t *testing.T) {
	hub := &recordingHub{}
	s := &Subscriber{hub: hub, isUserOnline: func(context.Context, int64) (bool, error) { return false, nil }}
	s.handleMessage(context.Background(), &redis.Message{Channel: "guild:10", Payload: `{"op":"DISPATCH","t":"GUILD_MEMBER_ADD","d":{"user_id":"30"}}`})
	want := []hubCall{{action: "reconcile users", id: 10, users: []int64{30}}, {action: "guild", id: 10}}
	if !reflect.DeepEqual(hub.calls, want) {
		t.Fatalf("routing calls = %#v, want %#v", hub.calls, want)
	}
}
