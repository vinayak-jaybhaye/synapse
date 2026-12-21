package voice

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/livekit/protocol/auth"
	lkproto "github.com/livekit/protocol/livekit"
	lkwebhook "github.com/livekit/protocol/webhook"
	lksdk "github.com/livekit/server-sdk-go/v2"
)

const (
	tokenTTL       = 5 * time.Minute // LiveKit refreshes credentials for connected participants.
	grantAttribute = "synapse.voice.grant"
)

// LiveKitClient wraps the LiveKit server SDK for room management and token generation.
type LiveKitClient struct {
	apiKey    string
	apiSecret string
	wsURL     string
	cloud     bool
	roomSvc   *lksdk.RoomServiceClient
}

// NewLiveKitClient creates a new LiveKit management client.
func NewLiveKitClient(apiKey, apiSecret, wsURL string, cloud bool) *LiveKitClient {
	// RoomServiceClient uses the HTTP/gRPC host — convert wss:// to https://
	httpHost := wsURL
	if len(httpHost) > 6 && httpHost[:6] == "wss://" {
		httpHost = "https://" + httpHost[6:]
	} else if len(httpHost) > 5 && httpHost[:5] == "ws://" {
		httpHost = "http://" + httpHost[5:]
	}

	return &LiveKitClient{
		apiKey:    apiKey,
		apiSecret: apiSecret,
		wsURL:     wsURL,
		cloud:     cloud,
		roomSvc:   lksdk.NewRoomServiceClient(httpHost, apiKey, apiSecret),
	}
}

// RoomName returns the canonical LiveKit room name for a guild channel.
func RoomName(guildID, channelID int64) string {
	return fmt.Sprintf("guild-%d-channel-%d", guildID, channelID)
}

// GenerateToken mints a short-lived LiveKit access token for the given participant.
func (c *LiveKitClient) GenerateToken(roomName, identity, generation string, canSpeak, serverMute, serverDeaf bool) (string, error) {
	at := auth.NewAccessToken(c.apiKey, c.apiSecret)
	permission := participantPermissions(canSpeak, serverMute, serverDeaf)
	grant := &auth.VideoGrant{
		RoomJoin:             true,
		Room:                 roomName,
		CanPublish:           boolPtr(permission.CanPublish),
		CanSubscribe:         boolPtr(permission.CanSubscribe),
		CanUpdateOwnMetadata: boolPtr(permission.CanUpdateMetadata),
		CanPublishData:       boolPtr(permission.CanPublishData),
	}
	grant.SetCanPublishSources(permission.CanPublishSources)

	at.SetVideoGrant(grant).
		SetIdentity(identity).
		SetValidFor(tokenTTL).
		SetName(identity).
		SetAttributes(map[string]string{grantAttribute: generation})

	return at.ToJWT()
}

// RemoveParticipant forcefully ejects a participant from a LiveKit room.
// Used for moderator-disconnect action.
func (c *LiveKitClient) RemoveParticipant(ctx context.Context, roomName, identity string) error {
	request := &lkproto.RoomParticipantIdentity{Room: roomName, Identity: identity}
	if c.cloud {
		// A strict cutoff also revokes tokens that were issued before this second.
		request.RevokeTokenTs = time.Now().Unix() + 1
	}
	_, err := c.roomSvc.RemoveParticipant(ctx, request)
	if c.cloud && (err == nil || participantMissing(err)) {
		// Keep the participant lease until the cutoff has passed, so a fresh
		// authorized join cannot receive a token invalidated by this removal.
		if wait := time.Until(time.Unix(request.RevokeTokenTs, 0)); wait > 0 {
			timer := time.NewTimer(wait)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	return err
}

// ApplyParticipantPermissions updates a participant's permissions and metadata on the LiveKit server.
func (c *LiveKitClient) ApplyParticipantPermissions(ctx context.Context, roomName, identity string, permission *lkproto.ParticipantPermission, metadata string) error {
	_, err := c.roomSvc.UpdateParticipant(ctx, &lkproto.UpdateParticipantRequest{
		Room:       roomName,
		Identity:   identity,
		Metadata:   metadata,
		Permission: permission,
	})
	return err
}

// GetParticipant retrieves detailed status of a single participant in a room.
func (c *LiveKitClient) GetParticipant(ctx context.Context, roomName, identity string) (*lkproto.ParticipantInfo, error) {
	return c.roomSvc.GetParticipant(ctx, &lkproto.RoomParticipantIdentity{
		Room:     roomName,
		Identity: identity,
	})
}

// ListRooms retrieves active rooms, including those absent from Redis presence.
func (c *LiveKitClient) ListRooms(ctx context.Context) ([]*lkproto.Room, error) {
	resp, err := c.roomSvc.ListRooms(ctx, &lkproto.ListRoomsRequest{})
	if err != nil {
		return nil, err
	}
	return resp.Rooms, nil
}

// ListParticipants retrieves the list of all active participants in a room.
func (c *LiveKitClient) ListParticipants(ctx context.Context, roomName string) ([]*lkproto.ParticipantInfo, error) {
	resp, err := c.roomSvc.ListParticipants(ctx, &lkproto.ListParticipantsRequest{
		Room: roomName,
	})
	if err != nil {
		return nil, err
	}
	return resp.Participants, nil
}

// VerifyWebhook parses and verifies a LiveKit webhook from an HTTP request.
// The key provider uses the API key/secret pair to verify the JWT signature and body checksum.
func (c *LiveKitClient) VerifyWebhook(r *http.Request) (*lkproto.WebhookEvent, error) {
	provider := auth.NewSimpleKeyProvider(c.apiKey, c.apiSecret)
	return lkwebhook.ReceiveWebhookEvent(r, provider)
}

func boolPtr(b bool) *bool { return &b }

// participantPermissions is shared by join tokens and moderation updates.
func participantPermissions(canSpeak, serverMute, serverDeaf bool) *lkproto.ParticipantPermission {
	permission := &lkproto.ParticipantPermission{
		CanPublish:        !serverMute,
		CanSubscribe:      !serverDeaf,
		CanUpdateMetadata: !serverDeaf,
		CanPublishData:    false,
	}
	if !canSpeak && !serverMute {
		permission.CanPublishSources = []lkproto.TrackSource{lkproto.TrackSource_CAMERA, lkproto.TrackSource_SCREEN_SHARE}
	}
	return permission
}

func sameParticipantPermissions(a, b *lkproto.ParticipantPermission) bool {
	return a.CanPublish == b.CanPublish && a.CanSubscribe == b.CanSubscribe && a.CanUpdateMetadata == b.CanUpdateMetadata &&
		a.CanPublishData == b.CanPublishData && slices.Equal(a.CanPublishSources, b.CanPublishSources)
}
