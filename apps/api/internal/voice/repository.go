package voice

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/synapse/api/internal/errors"
)

const (
	voiceStateKeyFmt  = "voice:guild:%d:user:%d"
	channelMembersKey = "voice:guild:%d:channel:%d"
)

// Repository defines the Redis-backed voice state store.
type Repository interface {
	LockParticipant(ctx context.Context, guildID, userID int64) (context.Context, func(), error)
	UpsertVoiceState(ctx context.Context, state *VoiceState) error
	UpdateChannelVoiceState(ctx context.Context, state *VoiceState) error
	GetVoiceState(ctx context.Context, guildID, userID int64) (*VoiceState, error)
	DeleteVoiceState(ctx context.Context, guildID, userID int64, channelID int64) error
	ListChannelVoiceStates(ctx context.Context, guildID, channelID int64) ([]VoiceState, error)
	MoveVoiceState(ctx context.Context, guildID, userID, srcChannelID, dstChannelID int64) error
}

type redisRepository struct {
	rdb *redis.Client
}

// NewRepository creates a new Redis-backed voice state repository.
func NewRepository(rdb *redis.Client) Repository {
	return &redisRepository{rdb: rdb}
}

func voiceStateKey(guildID, userID int64) string {
	return fmt.Sprintf(voiceStateKeyFmt, guildID, userID)
}

func channelMembersSetKey(guildID, channelID int64) string {
	return fmt.Sprintf(channelMembersKey, guildID, channelID)
}

// LockParticipant serializes voice mutations for a participant across API instances.
// The operation deadline is shorter than the lease to avoid overlapping updates.
func (r *redisRepository) LockParticipant(ctx context.Context, guildID, userID int64) (context.Context, func(), error) {
	operation, cancel := context.WithTimeout(ctx, 10*time.Second)
	key := voiceStateKey(guildID, userID) + ":lock"
	owner := uuid.NewString()
	lockCtx, cancelLock := context.WithTimeout(operation, time.Second)
	locked, err := r.rdb.SetNX(lockCtx, key, owner, 30*time.Second).Result()
	cancelLock()
	if err != nil {
		cancel()
		return nil, nil, errors.NewInternal("could not lock voice participant")
	}
	if !locked {
		cancel()
		return nil, nil, errors.NewConflict("voice participant is being updated")
	}
	return operation, func() {
		cancel()
		releaseCtx, releaseCancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer releaseCancel()
		// Release only our own lease, even if the original lease expired.
		_ = releaseVoiceLockScript.Run(releaseCtx, r.rdb, []string{key}, owner).Err()
	}, nil
}

var releaseVoiceLockScript = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then return redis.call('DEL', KEYS[1]) end
return 0
`)

// UpsertVoiceState persists a VoiceState as a Redis hash and adds the user
// to the channel member set.
func (r *redisRepository) UpsertVoiceState(ctx context.Context, state *VoiceState) error {
	return r.writeVoiceState(ctx, state, false)
}

// UpdateChannelVoiceState applies a moderation update only if the participant
// remains in the addressed channel (or the join webhook has yet to arrive).
func (r *redisRepository) UpdateChannelVoiceState(ctx context.Context, state *VoiceState) error {
	return r.writeVoiceState(ctx, state, true)
}

var writeVoiceStateScript = redis.NewScript(`
local current = redis.call('HGET', KEYS[1], 'channel_id')
if current and current ~= ARGV[2] then
 if ARGV[3] == '1' then return 0 end
 redis.call('SREM', ARGV[4] .. current, ARGV[1])
end
redis.call('HSET', KEYS[1], unpack(ARGV, 5))
redis.call('SADD', KEYS[2], ARGV[1])
return 1
`)

func (r *redisRepository) writeVoiceState(ctx context.Context, state *VoiceState, sameChannelOnly bool) error {
	key := voiceStateKey(state.GuildID, state.UserID)
	memberKey := channelMembersSetKey(state.GuildID, state.ChannelID)
	uid := strconv.FormatInt(state.UserID, 10)
	cid := strconv.FormatInt(state.ChannelID, 10)
	gid := strconv.FormatInt(state.GuildID, 10)
	args := []any{uid, cid, boolStr(sameChannelOnly), fmt.Sprintf("voice:guild:%d:channel:", state.GuildID),
		"user_id", uid, "channel_id", cid, "guild_id", gid,
		"self_mute", boolStr(state.SelfMute), "self_deaf", boolStr(state.SelfDeaf),
		"server_mute", boolStr(state.ServerMute), "server_deaf", boolStr(state.ServerDeaf),
		"video", boolStr(state.Video), "screen_share", boolStr(state.ScreenShare),
		"joined_at", state.JoinedAt.Format(time.RFC3339Nano),
	}
	written, err := writeVoiceStateScript.Run(ctx, r.rdb, []string{key, memberKey}, args...).Int()
	if err != nil {
		return err
	}
	if written == 0 {
		return errors.NewConflict("voice participant changed channels")
	}

	// Publish to Redis Pub/Sub channel "guild:{guildID}" for real-time gateway propagation
	b, _ := json.Marshal(map[string]any{
		"op": "DISPATCH",
		"t":  "VOICE_STATE_UPDATE",
		"d": map[string]any{
			"action":   "update",
			"guild_id": strconv.FormatInt(state.GuildID, 10),
			"state":    state,
		},
	})
	channel := fmt.Sprintf("guild:%d", state.GuildID)
	_ = r.rdb.Publish(ctx, channel, string(b)).Err()

	return nil
}

// GetVoiceState fetches a single user's voice state hash from Redis.
func (r *redisRepository) GetVoiceState(ctx context.Context, guildID, userID int64) (*VoiceState, error) {
	key := voiceStateKey(guildID, userID)
	vals, err := r.rdb.HGetAll(ctx, key).Result()
	if err != nil {
		return nil, err
	}
	if len(vals) == 0 {
		return nil, nil
	}
	return unmarshalVoiceState(vals)
}

var deleteVoiceStateScript = redis.NewScript(`
redis.call('SREM', KEYS[2], ARGV[1])
if redis.call('HGET', KEYS[1], 'channel_id') ~= ARGV[2] then return 0 end
redis.call('DEL', KEYS[1])
return 1
`)

// DeleteVoiceState removes the voice state hash, removes the user from the channel member set,
// and deletes the channel member set key if it becomes empty.
func (r *redisRepository) DeleteVoiceState(ctx context.Context, guildID, userID int64, channelID int64) error {
	key := voiceStateKey(guildID, userID)
	memberKey := channelMembersSetKey(guildID, channelID)
	userIDStr := strconv.FormatInt(userID, 10)

	deleted, err := deleteVoiceStateScript.Run(ctx, r.rdb, []string{key, memberKey}, userIDStr, strconv.FormatInt(channelID, 10)).Int()
	if err != nil {
		return err
	}
	if deleted == 0 {
		return nil
	}

	// Publish to Redis Pub/Sub channel "guild:{guildID}" for real-time gateway propagation of the leave event
	b, _ := json.Marshal(map[string]any{
		"op": "DISPATCH",
		"t":  "VOICE_STATE_UPDATE",
		"d": map[string]any{
			"action":   "leave",
			"guild_id": strconv.FormatInt(guildID, 10),
			"state": map[string]any{
				"user_id":    strconv.FormatInt(userID, 10),
				"channel_id": strconv.FormatInt(channelID, 10),
				"guild_id":   strconv.FormatInt(guildID, 10),
			},
		},
	})
	channel := fmt.Sprintf("guild:%d", guildID)
	_ = r.rdb.Publish(ctx, channel, string(b)).Err()

	return nil
}

// ListChannelVoiceStates returns all voice states for users currently in the given channel.
// Missing voice states are skipped without mutating Redis.
func (r *redisRepository) ListChannelVoiceStates(ctx context.Context, guildID, channelID int64) ([]VoiceState, error) {
	memberIDs, err := r.rdb.SMembers(ctx, channelMembersSetKey(guildID, channelID)).Result()
	if err != nil {
		return nil, err
	}

	var states []VoiceState
	for _, idStr := range memberIDs {
		uid, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			continue
		}
		state, err := r.GetVoiceState(ctx, guildID, uid)
		if err != nil {
			continue
		}
		if state == nil || state.GuildID != guildID || state.ChannelID != channelID || state.UserID != uid {
			// Skip stale channel memberships.
			continue
		}
		states = append(states, *state)
	}
	return states, nil
}

var moveVoiceStateScript = redis.NewScript(`
if redis.call('HGET', KEYS[1], 'channel_id') ~= ARGV[2] then return 0 end
redis.call('SREM', KEYS[2], ARGV[1])
redis.call('SADD', KEYS[3], ARGV[1])
redis.call('HSET', KEYS[1], 'channel_id', ARGV[3])
return 1
`)

// MoveVoiceState atomically moves a user between voice channels and cleans up empty sets.
func (r *redisRepository) MoveVoiceState(ctx context.Context, guildID, userID, srcChannelID, dstChannelID int64) error {
	key := voiceStateKey(guildID, userID)
	srcMemberKey := channelMembersSetKey(guildID, srcChannelID)
	dstMemberKey := channelMembersSetKey(guildID, dstChannelID)
	userIDStr := strconv.FormatInt(userID, 10)

	moved, err := moveVoiceStateScript.Run(ctx, r.rdb, []string{key, srcMemberKey, dstMemberKey}, userIDStr, strconv.FormatInt(srcChannelID, 10), strconv.FormatInt(dstChannelID, 10)).Int()
	if err != nil {
		return err
	}
	if moved == 0 {
		return errors.NewConflict("voice participant changed channels")
	}

	return nil
}

// HELPERS

func boolStr(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func parseBool(s string) bool {
	return s == "1" || s == "true"
}

func unmarshalVoiceState(m map[string]string) (*VoiceState, error) {
	uid, _ := strconv.ParseInt(m["user_id"], 10, 64)
	cid, _ := strconv.ParseInt(m["channel_id"], 10, 64)
	gid, _ := strconv.ParseInt(m["guild_id"], 10, 64)
	joinedAt, _ := time.Parse(time.RFC3339Nano, m["joined_at"])

	return &VoiceState{
		UserID:      uid,
		ChannelID:   cid,
		GuildID:     gid,
		SelfMute:    parseBool(m["self_mute"]),
		SelfDeaf:    parseBool(m["self_deaf"]),
		ServerMute:  parseBool(m["server_mute"]),
		ServerDeaf:  parseBool(m["server_deaf"]),
		Video:       parseBool(m["video"]),
		ScreenShare: parseBool(m["screen_share"]),
		JoinedAt:    joinedAt,
	}, nil
}
