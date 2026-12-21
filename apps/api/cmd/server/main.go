package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/joho/godotenv/autoload"
	"github.com/redis/go-redis/v9"
	"github.com/synapse/api/internal/audit"
	"github.com/synapse/api/internal/auth"
	"github.com/synapse/api/internal/blocks"
	"github.com/synapse/api/internal/channels"
	"github.com/synapse/api/internal/config"
	"github.com/synapse/api/internal/database"
	"github.com/synapse/api/internal/events"
	"github.com/synapse/api/internal/guilds"
	"github.com/synapse/api/internal/invites"
	"github.com/synapse/api/internal/limits"
	"github.com/synapse/api/internal/media"
	"github.com/synapse/api/internal/messages"
	"github.com/synapse/api/internal/middleware"
	"github.com/synapse/api/internal/notifications"
	"github.com/synapse/api/internal/permissions"
	"github.com/synapse/api/internal/roles"
	"github.com/synapse/api/internal/router"
	"github.com/synapse/api/internal/snowflake"
	"github.com/synapse/api/internal/users"
	"github.com/synapse/api/internal/voice"
	"github.com/synapse/ratelimit"
	"github.com/synapse/safelog"
)

func main() {
	// 1. Initialize structured logging
	safelog.Install(os.Stdout)
	redis.SetLogger(safelog.RedisLogger{})

	slog.Info("Starting Synapse API Server bootstrapping...")

	// 2. Load Configuration
	cfg, err := config.LoadConfig()
	if err != nil {
		slog.Error("Invalid API configuration", "err", err)
		os.Exit(1)
	}

	// 3. Initialize Snowflake ID Generator Node
	if err := snowflake.InitNode(cfg.NodeID); err != nil {
		slog.Error("Failed to initialize Snowflake node", "err", err)
		os.Exit(1)
	}
	slog.Info("Snowflake ID generator initialized", "node_id", cfg.NodeID)

	// 4. Initialize Database Connections (Postgres & Redis)
	db, err := database.Connect(cfg)
	if err != nil {
		slog.Error("Failed to initialize databases", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	// 5. Instantiate Repositories
	authRepo := auth.NewPGUserRepository(db.PG)
	userRepo := users.NewPGRepository(db.PG)
	roleRepo := roles.NewPGRepository(db.PG)
	guildRepo := guilds.NewPGRepository(db.PG)
	channelRepo := channels.NewPGRepository(db.PG)
	messageRepo := messages.NewPGRepository(db.PG)
	inviteRepo := invites.NewPGRepository(db.PG)
	sessionRepo := auth.NewPGSessionRepository(db.PG)

	// 6. Instantiate Services
	authService := auth.NewAuthService(authRepo)
	sessionService := auth.NewSessionService(sessionRepo, authRepo, cfg)

	// Start session cleanup on startup & background ticker
	go func() {
		ctx := context.Background()
		if count, err := sessionService.CleanupExpired(ctx); err == nil && count > 0 {
			slog.Info("Cleaned up expired sessions on startup", "count", count)
		} else if err != nil {
			slog.Error("Failed to clean up expired sessions on startup", "error", err)
		}

		ticker := time.NewTicker(12 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			count, err := sessionService.CleanupExpired(ctx)
			if err != nil {
				slog.Error("Failed to clean up expired sessions", "error", err)
			} else if count > 0 {
				slog.Info("Successfully cleaned up expired sessions", "count", count)
			}
		}
	}()

	// Media Service
	s3Storage, err := media.NewS3Storage(context.Background(), cfg)
	if err != nil {
		slog.Error("Failed to initialize media storage", "err", err)
		os.Exit(1)
	}
	mediaRepo := media.NewPGRepository(db.PG)
	mediaService := media.NewService(s3Storage, mediaRepo)
	mediaService.StartCleanupJob(context.Background(), time.Hour)
	mediaHandler := media.NewHandler(mediaService)

	// Permissions Service
	permRoleRepo := permissions.NewPGRoleRepository(db.PG)
	permChannelRepo := permissions.NewPGChannelPermissionRepository(db.PG)
	permissionService := permissions.NewService(permRoleRepo, permChannelRepo)

	// Audit Service
	auditRepo := audit.NewPGRepository(db.PG)
	auditService := audit.NewService(auditRepo, userRepo, permissionService)
	auditHandler := audit.NewHandler(auditService)

	// Blocks Service
	blocksRepo := blocks.NewPGRepository(db.PG)
	blocksService := blocks.NewService(blocksRepo)

	userService := users.NewService(userRepo, mediaService, db.Redis, permissionService, blocksService)
	roleService := roles.NewService(roleRepo, auditService)
	guildService := guilds.NewService(guildRepo, roleRepo, mediaService, auditService)
	channelService := channels.NewService(channelRepo, roleRepo, mediaService, permissionService, auditService)

	eventBus := events.NewEventBus()

	messageService := messages.NewService(messageRepo, channelRepo, permissionService, mediaService, blocksService, db.Redis, eventBus, auditService)
	inviteService := invites.NewService(inviteRepo, roleRepo, auditService)

	// Notifications
	notificationsRepo := notifications.NewPGRepository(db.PG)
	notificationsService := notifications.NewService(notificationsRepo, guildRepo, channelRepo, permissionService, db.Redis, eventBus)
	notificationsHandler := notifications.NewHandler(notificationsService)

	// Voice
	lkClient := voice.NewLiveKitClient(cfg.LiveKitAPIKey, cfg.LiveKitAPISecret, cfg.LiveKitURL, cfg.LiveKitCloud)
	voiceRepo := voice.NewRepository(db.Redis)
	voiceService := voice.NewService(
		voiceRepo,
		voice.NewPGGrantStore(db.PG),
		lkClient,
		cfg.LiveKitCloud,
		channelRepo,
		roleRepo,
		permissionService,
		time.Duration(cfg.VoiceStateTTL)*time.Second,
		cfg.LiveKitSignalURL,
		auditService,
	)
	voiceHandler := voice.NewHandler(voiceService)
	go voiceService.RunAuthorizationReconciliation(context.Background(), db.Redis)

	// 7. Instantiate Handlers
	limiter := ratelimit.NewRedis(db.Redis)
	authHandler := auth.NewAuthHandler(authService, sessionService, cfg, limiter)
	userHandler := users.NewHandler(userService)
	roleHandler := roles.NewHandler(roleService)
	guildHandler := guilds.NewHandler(guildService)
	channelHandler := channels.NewHandler(channelService)
	messageHandler := messages.NewHandler(messageService)
	inviteHandler := invites.NewHandler(inviteService)
	blocksHandler := blocks.NewHandler(blocksService)

	// 8. Setup HTTP Engine
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	if err := r.SetTrustedProxies(cfg.TrustedProxyCIDRs); err != nil {
		slog.Error("Invalid trusted proxy configuration", "err", err)
		os.Exit(1)
	}

	// Apply Middlewares
	r.Use(middleware.LoggingMiddleware())
	r.Use(middleware.RecoveryMiddleware())
	r.Use(middleware.CORSMiddleware(cfg.AllowedOrigins))

	if !cfg.LiveKitCloud {
		proxy, err := voice.NewSignalProxy(lkClient, voiceService)
		if err != nil {
			slog.Error("Invalid LiveKit signaling configuration")
			os.Exit(1)
		}
		r.GET("/livekit/*path", limits.IP(limiter, "api-ip", limits.GeneralIP, true), limits.Body(0), gin.WrapH(proxy))
	}

	// 9. Register Routes
	router.SetupRoutes(
		r,
		sessionService,
		cfg,
		limiter,
		authHandler,
		userHandler,
		guildHandler,
		roleHandler,
		channelHandler,
		messageHandler,
		inviteHandler,
		mediaHandler,
		notificationsHandler,
		voiceHandler,
		blocksHandler,
		auditHandler,
	)

	server := &http.Server{
		Addr: ":" + cfg.Port, Handler: r,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 90 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 * 1024,
	}
	certFile := os.Getenv("TLS_CERT_FILE")
	keyFile := os.Getenv("TLS_KEY_FILE")
	if certFile != "" && keyFile != "" {
		slog.Info("Synapse Core HTTPS API server running", "port", cfg.Port)
		if err := server.ListenAndServeTLS(certFile, keyFile); err != nil {
			slog.Error("Server failed to run TLS", "err", err)
			os.Exit(1)
		}
		return
	}

	slog.Info("Synapse Core HTTP API server running", "port", cfg.Port)
	if err := server.ListenAndServe(); err != nil {
		slog.Error("Server failed to run", "err", err)
		os.Exit(1)
	}
}
