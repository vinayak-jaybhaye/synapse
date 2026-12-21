package voice

import (
	"context"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/livekit/protocol/auth"
	lkproto "github.com/livekit/protocol/livekit"
	"github.com/synapse/api/internal/permissions"
)

// NewSignalProxy is the public signaling entrance for self-hosted LiveKit.
// The actual LiveKit signaling listener must be private to the backend.
func NewSignalProxy(client *LiveKitClient, svc *service) (http.Handler, error) {
	upstream, err := url.Parse(client.wsURL)
	if err != nil {
		return nil, err
	}
	if upstream.Scheme == "ws" {
		upstream.Scheme = "http"
	}
	if upstream.Scheme == "wss" {
		upstream.Scheme = "https"
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(upstream)
			r.Out.URL.Path = strings.TrimPrefix(r.In.URL.Path, "/livekit")
			r.Out.URL.RawPath = ""
			// Only the LiveKit access token is needed by the upstream service.
			r.Out.Header.Del("Cookie")
			// Forward only the verified credential, using a backend header so
			// LiveKit's upstream request URL does not contain the token.
			token := signalToken(r.In)
			query := r.Out.URL.Query()
			query.Del("access_token")
			r.Out.URL.RawQuery = query.Encode()
			r.Out.Header.Set("Authorization", "Bearer "+token)
		},
		ModifyResponse: func(resp *http.Response) error {
			// Synapse's CORS middleware applies the configured browser origin.
			for key := range resp.Header {
				if strings.HasPrefix(strings.ToLower(key), "access-control-") {
					resp.Header.Del(key)
				}
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "voice signaling unavailable", http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		// Permit only LiveKit's browser signaling protocol and its validation
		// endpoint. Never proxy administrative APIs or arbitrary paths.
		switch r.URL.Path {
		case "/livekit/rtc", "/livekit/rtc/v1", "/livekit/rtc/validate", "/livekit/rtc/v1/validate":
		default:
			http.NotFound(w, r)
			return
		}
		// The v1 signaling URL may contain a base64-encoded SDP offer in addition
		// to a token, so it needs a larger bound than ordinary API routes.
		if len(r.URL.RequestURI()) > 32*1024 {
			http.Error(w, "voice signaling URI too long", http.StatusRequestURITooLong)
			return
		}
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		token := signalToken(r)
		if token == "" {
			http.Error(w, "invalid voice credentials", http.StatusUnauthorized)
			return
		}
		authorizationCtx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		status := svc.authorizeSignal(authorizationCtx, client, token)
		cancel()
		if status != http.StatusOK {
			http.Error(w, "voice access denied", status)
			return
		}
		proxy.ServeHTTP(w, r)
	}), nil
}

// Browser clients use a query token; native clients may use an Authorization
// header. Reject duplicate or conflicting credentials before forwarding either.
func signalToken(r *http.Request) string {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(query["access_token"]) > 1 || len(r.Header.Values("Authorization")) > 1 {
		return ""
	}
	token := query.Get("access_token")
	if header := r.Header.Get("Authorization"); header != "" {
		parts := strings.Fields(header)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || (token != "" && token != parts[1]) {
			return ""
		}
		token = parts[1]
	}
	return token
}

func (s *service) authorizeSignal(ctx context.Context, client *LiveKitClient, token string) int {
	if len(token) > 8192 {
		return http.StatusUnauthorized
	}
	verifier, err := auth.ParseAPIToken(token)
	if err != nil || verifier.APIKey() != client.apiKey {
		return http.StatusUnauthorized
	}
	claims, grants, err := verifier.Verify(client.apiSecret)
	if err != nil || claims.ExpiresAt == nil || !time.Now().Before(claims.ExpiresAt.Time) || grants.Video == nil || !grants.Video.RoomJoin {
		return http.StatusUnauthorized
	}
	video := grants.Video
	guildID, channelID, valid := parseRoomName(video.Room)
	userID, err := parseIdentity(verifier.Identity())
	if !valid || err != nil || video.RoomAdmin || video.RoomCreate || video.RoomList || video.RoomRecord || video.IngressAdmin || video.GetCanPublishData() {
		return http.StatusUnauthorized
	}
	actualGuild, mask, err := s.authorizeChannel(ctx, channelID, userID, permissions.CONNECT)
	if accessRevoked(err) || (err == nil && actualGuild != guildID) {
		return http.StatusForbidden
	}
	if err != nil {
		return http.StatusServiceUnavailable
	}
	grant, err := s.grants.Get(ctx, guildID, channelID, userID)
	if err != nil {
		return http.StatusServiceUnavailable
	}
	if grant == nil || grant.Revoked || grant.Generation != grants.Attributes[grantAttribute] {
		return http.StatusForbidden
	}
	if !permissions.HasPermission(mask, permissions.SPEAK) && video.GetCanPublishSource(lkproto.TrackSource_MICROPHONE) {
		return http.StatusForbidden
	}
	// Cached grants must not undo moderator-enforced mute/deafen before the
	// post-connect webhook has a chance to reconcile participant permissions.
	state, err := s.repo.GetVoiceState(ctx, guildID, userID)
	if err != nil {
		return http.StatusServiceUnavailable
	}
	if state != nil && state.ChannelID == channelID && state.GuildID == guildID && state.UserID == userID &&
		((state.ServerMute && video.GetCanPublish()) || (state.ServerDeaf && video.GetCanSubscribe())) {
		return http.StatusForbidden
	}
	return http.StatusOK
}
