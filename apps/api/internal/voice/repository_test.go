package voice

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// Run against a disposable Redis instance, with a unique guild to isolate keys.
func TestRedisVoiceStateChannelScope(t *testing.T) {
	addr := os.Getenv("TEST_VOICE_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_VOICE_REDIS_ADDR is not set")
	}
	ctx := context.Background()
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })
	guild := time.Now().UnixNano()
	t.Cleanup(func() {
		_ = client.Del(ctx, voiceStateKey(guild, 1), channelMembersSetKey(guild, 10), channelMembersSetKey(guild, 11)).Err()
	})
	repo := NewRepository(client)
	state := VoiceState{GuildID: guild, UserID: 1, ChannelID: 10, JoinedAt: time.Now()}
	if err := repo.UpsertVoiceState(ctx, &state); err != nil {
		t.Fatal(err)
	}
	moved := state
	moved.ChannelID = 11
	if err := repo.UpsertVoiceState(ctx, &moved); err != nil {
		t.Fatal(err)
	}
	// Simulate stale set membership from records written before the fix.
	if err := client.SAdd(ctx, channelMembersSetKey(guild, 10), "1").Err(); err != nil {
		t.Fatal(err)
	}
	old, err := repo.ListChannelVoiceStates(ctx, guild, 10)
	if err != nil || len(old) != 0 {
		t.Fatalf("old room leaked new room state: %v, %v", old, err)
	}
	state.ServerMute = true
	expectStatus(t, repo.UpdateChannelVoiceState(ctx, &state), 409)
	expectStatus(t, repo.MoveVoiceState(ctx, guild, 1, 10, 12), 409)
	if err := repo.DeleteVoiceState(ctx, guild, 1, 10); err != nil {
		t.Fatal(err)
	}
	current, err := repo.ListChannelVoiceStates(ctx, guild, 11)
	if err != nil || len(current) != 1 || current[0].ServerMute {
		t.Fatalf("old room modified new room: %v, %v", current, err)
	}
	if err := repo.DeleteVoiceState(ctx, guild, 1, 11); err != nil {
		t.Fatal(err)
	}
	remaining, err := repo.GetVoiceState(ctx, guild, 1)
	if err != nil || remaining != nil {
		t.Fatalf("leave did not clear current room: %v, %v", remaining, err)
	}
}

func TestLiveKitMissingRoom(t *testing.T) {
	url := os.Getenv("TEST_VOICE_LIVEKIT_URL")
	if url == "" {
		t.Skip("TEST_VOICE_LIVEKIT_URL is not set")
	}
	lk := NewLiveKitClient("voice-test-key", "voice-test-secret-long-enough-for-livekit", url, false)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	room := RoomName(time.Now().UnixNano(), 1)
	if _, err := lk.GetParticipant(ctx, room, "1"); !participantMissing(err) {
		t.Fatalf("expected missing participant, got %v", err)
	}
	if err := lk.RemoveParticipant(ctx, room, "1"); !participantMissing(err) {
		t.Fatalf("expected missing participant, got %v", err)
	}
}

func TestRedisVoiceParticipantLock(t *testing.T) {
	addr := os.Getenv("TEST_VOICE_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_VOICE_REDIS_ADDR is not set")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	defer client.Close()
	guild := time.Now().UnixNano()
	repo := NewRepository(client)
	ctx := context.Background()
	firstCtx, releaseFirst, err := repo.LockParticipant(ctx, guild, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseFirst()
	if _, _, err := repo.LockParticipant(ctx, guild, 1); err == nil {
		t.Fatal("concurrent mutation acquired participant lock")
	} else {
		expectStatus(t, err, 409)
	}
	_, releaseOther, err := repo.LockParticipant(ctx, guild, 2)
	if err != nil {
		t.Fatal(err)
	}
	releaseOther()
	releaseFirst()
	if firstCtx.Err() == nil {
		t.Fatal("released operation context is still active")
	}
	_, releaseSecond, err := repo.LockParticipant(ctx, guild, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseSecond()
	releaseFirst()
	if _, _, err := repo.LockParticipant(ctx, guild, 1); err == nil {
		t.Fatal("old owner released replacement lease")
	} else {
		expectStatus(t, err, 409)
	}
}
