package router

import (
	"github.com/gin-gonic/gin"
	"github.com/synapse/api/internal/audit"
	"github.com/synapse/api/internal/auth"
	"github.com/synapse/api/internal/blocks"
	"github.com/synapse/api/internal/channels"
	"github.com/synapse/api/internal/config"
	"github.com/synapse/api/internal/guilds"
	"github.com/synapse/api/internal/invites"
	"github.com/synapse/api/internal/limits"
	"github.com/synapse/api/internal/media"
	"github.com/synapse/api/internal/messages"
	"github.com/synapse/api/internal/middleware"
	"github.com/synapse/api/internal/notifications"
	"github.com/synapse/api/internal/roles"
	"github.com/synapse/api/internal/users"
	"github.com/synapse/api/internal/voice"
	"github.com/synapse/ratelimit"
)

func SetupRoutes(
	r *gin.Engine,
	sessionService auth.SessionService,
	cfg *config.Config,
	limiter ratelimit.Limiter,
	authHandler *auth.AuthHandler,
	userHandler *users.Handler,
	guildHandler *guilds.Handler,
	roleHandler *roles.Handler,
	channelHandler *channels.Handler,
	messageHandler *messages.Handler,
	inviteHandler *invites.Handler,
	mediaHandler *media.Handler,
	notificationsHandler *notifications.Handler,
	voiceHandler *voice.Handler,
	blocksHandler *blocks.Handler,
	auditHandler *audit.Handler,
) {
	// Root Group
	// Health check — outside /api/v1 so it's easy to probe from Docker/k8s
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	v1 := r.Group("/api/v1")
	v1.Use(limits.URI)
	// The general IP budget precedes session validation. Dedicated endpoint
	// budgets remain enforced even when this broad guard is allowed to fail open.
	ipBudget := limits.IP(limiter, "api-ip", limits.GeneralIP, true)
	userBudget := limits.User(limiter, "api-user", limits.GeneralUser, true)
	messageWrite := limits.User(limiter, "message-write", limits.MessageWrite, false)
	messageRead := limits.User(limiter, "message-read", limits.MessageRead, false)
	inviteBudget := limits.User(limiter, "invite", limits.Invite, false)
	mediaUpload := limits.User(limiter, "media-upload", limits.MediaUpload, false)
	mediaComplete := limits.User(limiter, "media-complete", limits.MediaComplete, false)
	settingsBudget := limits.User(limiter, "media-settings", limits.Settings, false)

	// Authentication (Unprotected)
	authGroup := v1.Group("/auth")
	{
		authGroup.POST("/register", ipBudget, limits.IP(limiter, "register-ip", limits.RegisterIP, false), limits.Body(limits.AuthBodyBytes), authHandler.Register)
		authGroup.POST("/login", ipBudget, limits.IP(limiter, "login-ip", limits.LoginIP, false), limits.Body(limits.AuthBodyBytes), authHandler.Login)
	}
	v1.POST("/auth/logout", ipBudget, limits.Body(limits.AuthBodyBytes), middleware.LogoutSessionMiddleware(sessionService, cfg.SessionCookieName), middleware.RequireSessionBinding, authHandler.Logout)
	// Discovery is read-only and returns the cookie session's public ID.
	v1.GET("/auth/session", ipBudget, limits.Body(0), middleware.SessionMiddleware(sessionService, cfg.SessionCookieName), authHandler.SessionIdentity)
	// HTML media elements cannot set custom headers; bind the read-only download
	// to the public session ID without including the authentication token in URLs.
	v1.GET("/channels/:channelID/attachments/:attachmentID", ipBudget, limits.Body(0), middleware.SessionMiddleware(sessionService, cfg.SessionCookieName), middleware.RequireAttachmentSessionBinding, userBudget, limits.User(limiter, "attachment-download", limits.AttachmentDownload, false), messageHandler.DownloadAttachment)

	// Protected Routes Group
	protected := v1.Group("/")
	protected.Use(ipBudget, middleware.SessionMiddleware(sessionService, cfg.SessionCookieName), middleware.RequireSessionBinding, userBudget, limits.Body(limits.APIBodyBytes))
	{
		// Session & Device Management
		protected.POST("/auth/logout-all", authHandler.LogoutAll)
		protected.GET("/users/me/devices", authHandler.GetDevices)
		protected.GET("/users/@me/devices", authHandler.GetDevices)
		protected.GET("/users/me/sessions", authHandler.GetSessions)
		protected.GET("/users/@me/sessions", authHandler.GetSessions)
		protected.DELETE("/users/me/devices/:id", authHandler.DeleteDevice)
		protected.DELETE("/users/@me/devices/:id", authHandler.DeleteDevice)
		protected.DELETE("/users/me/sessions/:id", authHandler.DeleteSession)
		protected.DELETE("/users/@me/sessions/:id", authHandler.DeleteSession)
		// Users
		protected.GET("/users/@me", userHandler.GetMe)
		protected.PATCH("/users/@me", settingsBudget, userHandler.UpdateProfile)
		protected.GET("/users/@me/guilds", userHandler.GetMeGuilds)
		protected.GET("/users/@me/dms", userHandler.GetDMs)
		protected.GET("/users/search", limits.User(limiter, "user-search", limits.UserSearch, false), userHandler.SearchUsers)
		protected.GET("/users/:userId/profile", userHandler.GetProfile)
		protected.POST("/users/@me/avatars/upload-url", mediaUpload, userHandler.GenerateAvatarUploadURL)
		protected.POST("/users/@me/banners/upload-url", mediaUpload, userHandler.GenerateBannerUploadURL)
		protected.POST("/dms", userHandler.CreateDM)

		// Blocks
		protected.POST("/users/@me/blocks/:id", blocksHandler.BlockUser)
		protected.DELETE("/users/@me/blocks/:id", blocksHandler.UnblockUser)
		protected.GET("/users/@me/blocks", blocksHandler.GetBlockedUsers)

		// Notifications
		protected.GET("/users/@me/notifications", notificationsHandler.GetUserSettings)
		protected.PUT("/users/@me/notifications/global", notificationsHandler.PutGlobalSettings)
		protected.PUT("/users/@me/notifications/guilds/:guildID", notificationsHandler.PutGuildSettings)
		protected.PUT("/users/@me/notifications/channels/:channelID", notificationsHandler.PutChannelSettings)

		// Notification Inbox
		protected.GET("/users/@me/notifications/inbox", notificationsHandler.GetInbox)
		protected.GET("/users/@me/notifications/unread-count", notificationsHandler.GetUnreadCount)
		protected.PATCH("/users/@me/notifications/:id/read", notificationsHandler.MarkRead)
		protected.PATCH("/users/@me/notifications/read-all", notificationsHandler.MarkAllRead)
		protected.DELETE("/users/@me/notifications/:id", notificationsHandler.DeleteNotification)

		// Guilds
		protected.POST("/guilds", guildHandler.CreateGuild)
		protected.GET("/guilds/:guildID", guildHandler.GetGuild)
		protected.PATCH("/guilds/:guildID", settingsBudget, guildHandler.UpdateGuild)
		protected.GET("/guilds/:guildID/members", guildHandler.GetGuildMembers)
		protected.PATCH("/guilds/:guildID/members/:userID", guildHandler.PatchGuildMember)
		protected.DELETE("/guilds/:guildID/members/:userID", guildHandler.KickMember)
		protected.POST("/guilds/:guildID/bans/:userID", guildHandler.BanMember)
		protected.GET("/guilds/:guildID/bans", guildHandler.GetBans)
		protected.DELETE("/guilds/:guildID/bans/:userID", guildHandler.UnbanMember)
		protected.POST("/guilds/:guildID/icons/upload-url", mediaUpload, guildHandler.GenerateIconUploadURL)
		protected.POST("/guilds/:guildID/banners/upload-url", mediaUpload, guildHandler.GenerateBannerUploadURL)
		protected.GET("/guilds/:guildID/audit-logs", auditHandler.GetGuildAuditLogs)

		// Roles
		protected.GET("/guilds/:guildID/roles", roleHandler.GetRoles)
		protected.POST("/guilds/:guildID/roles", roleHandler.CreateRole)
		protected.PATCH("/guilds/:guildID/roles/:roleID", roleHandler.UpdateRole)
		protected.DELETE("/guilds/:guildID/roles/:roleID", roleHandler.DeleteRole)
		protected.PUT("/guilds/:guildID/members/:userID/roles/:roleID", roleHandler.PutMemberRole)
		protected.DELETE("/guilds/:guildID/members/:userID/roles/:roleID", roleHandler.DeleteMemberRole)

		// Channels
		protected.GET("/guilds/:guildID/channels", channelHandler.GetChannels)
		protected.POST("/guilds/:guildID/channels", channelHandler.CreateChannel)
		protected.PATCH("/channels/:channelID", channelHandler.UpdateChannel)
		protected.DELETE("/channels/:channelID", channelHandler.DeleteChannel)

		// Channel Permissions
		protected.GET("/channels/:channelID/permissions", channelHandler.GetRoleOverrides)
		protected.PUT("/channels/:channelID/permissions/:roleID", channelHandler.PutRoleOverride)
		protected.DELETE("/channels/:channelID/permissions/:roleID", channelHandler.DeleteRoleOverride)

		// Messages
		protected.GET("/channels/:channelID/messages", messageRead, messageHandler.GetMessages)
		protected.POST("/channels/:channelID/messages", messageWrite, messageHandler.SendMessage)
		protected.PATCH("/channels/:channelID/messages/:messageID", messageWrite, messageHandler.EditMessage)
		protected.DELETE("/channels/:channelID/messages/:messageID", messageWrite, messageHandler.DeleteMessage)
		protected.POST("/channels/:channelID/read", limits.User(limiter, "read-marker", limits.ReadMarker, false), messageHandler.SyncReadState)
		protected.POST("/channels/:channelID/attachments/upload-url", mediaUpload, messageHandler.GenerateAttachmentUploadURL)

		// Reactions
		protected.PUT("/channels/:channelID/messages/:messageID/reactions/:emoji", messageWrite, messageHandler.PutReaction)
		protected.DELETE("/channels/:channelID/messages/:messageID/reactions/:emoji", messageWrite, messageHandler.DeleteReaction)

		// Invites
		protected.POST("/guilds/:guildID/invites", inviteBudget, inviteHandler.CreateInvite)
		protected.GET("/guilds/:guildID/invites", inviteBudget, inviteHandler.GetGuildInvites)
		protected.DELETE("/guilds/:guildID/invites/:code", inviteBudget, inviteHandler.DeleteInvite)
		protected.GET("/invites/:code", inviteBudget, inviteHandler.GetInvite)
		protected.POST("/invites/:code/join", inviteBudget, inviteHandler.JoinGuild)
		protected.DELETE("/invites/:code", inviteBudget, inviteHandler.DeleteInvite)

		// Media
		protected.POST("/media/uploads/:uploadID/complete", mediaComplete, mediaHandler.MarkUploadComplete)
		protected.DELETE("/media/uploads/:uploadID", mediaComplete, mediaHandler.CancelUpload)

		// Voice
		protected.POST("/channels/:channelID/voice/join", voiceHandler.JoinVoice)
		protected.DELETE("/channels/:channelID/voice/leave", voiceHandler.LeaveVoice)
		protected.GET("/channels/:channelID/voice", voiceHandler.GetVoiceStates)

		// Voice — Moderator Actions
		protected.POST("/channels/:channelID/voice/members/:targetUserID/mute", voiceHandler.ModServerMute)
		protected.DELETE("/channels/:channelID/voice/members/:targetUserID/mute", voiceHandler.ModServerMute)
		protected.POST("/channels/:channelID/voice/members/:targetUserID/deafen", voiceHandler.ModServerDeafen)
		protected.DELETE("/channels/:channelID/voice/members/:targetUserID/deafen", voiceHandler.ModServerDeafen)
		protected.POST("/channels/:channelID/voice/members/:targetUserID/disconnect", voiceHandler.ModDisconnect)
	}

	// LiveKit Webhook — unauthenticated (signature verified internally)
	v1.POST("/voice/webhook", limits.Body(limits.WebhookBodyBytes), voiceHandler.Webhook)
}
