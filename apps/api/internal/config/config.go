package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/synapse/httpauth"
	"github.com/synapse/ratelimit"
)

type Config struct {
	Port          string
	DBHost        string
	DBPort        string
	DBUser        string
	DBPassword    string
	DBName        string
	DBSSLMode     string
	RedisHost     string
	RedisPort     string
	RedisPassword string
	RedisDB       int
	NodeID        int64
	// AWS / S3 Configuration
	AWSRegion          string
	AWSAccessKeyID     string
	AWSSecretAccessKey string
	S3Bucket           string
	S3Endpoint         string
	S3UsePathStyle     bool

	// LiveKit Configuration
	LiveKitURL       string
	LiveKitSignalURL string
	LiveKitCloud     bool
	LiveKitAPIKey    string
	LiveKitAPISecret string
	VoiceStateTTL    int // seconds; default 60

	// Session Configuration
	SessionCookieName   string
	SessionCookieSecure bool
	SessionTTL          time.Duration

	// CORS Configuration
	AllowedOrigins    map[string]bool
	TrustedProxyCIDRs []string
}

func LoadConfig() (*Config, error) {
	port := os.Getenv("API_PORT")
	if port == "" {
		port = "8080"
	}

	dbHost := os.Getenv("POSTGRES_HOST")
	if dbHost == "" {
		dbHost = "localhost"
	}

	dbPort := os.Getenv("POSTGRES_PORT")
	if dbPort == "" {
		dbPort = "5432"
	}

	dbUser := os.Getenv("POSTGRES_USER")
	if dbUser == "" {
		dbUser = "postgres"
	}

	dbPassword := os.Getenv("POSTGRES_PASSWORD")
	if dbPassword == "" {
		return nil, fmt.Errorf("POSTGRES_PASSWORD is required")
	}

	dbName := os.Getenv("POSTGRES_DB")
	if dbName == "" {
		dbName = "synapse"
	}

	dbSSLMode := os.Getenv("POSTGRES_SSLMODE")
	if dbSSLMode == "" {
		dbSSLMode = "disable"
	}

	redisHost := os.Getenv("REDIS_HOST")
	if redisHost == "" {
		redisHost = "localhost"
	}

	redisPort := os.Getenv("REDIS_PORT")
	if redisPort == "" {
		redisPort = "6379"
	}

	redisPassword := os.Getenv("REDIS_PASSWORD")

	redisDBStr := os.Getenv("REDIS_DB")
	redisDB := 0
	if redisDBStr != "" {
		if val, err := strconv.Atoi(redisDBStr); err == nil {
			redisDB = val
		}
	}

	nodeIDStr := os.Getenv("NODE_ID")
	var nodeID int64 = 1
	if nodeIDStr != "" {
		if val, err := strconv.ParseInt(nodeIDStr, 10, 64); err == nil {
			nodeID = val
		}
	}

	awsRegion := os.Getenv("S3_REGION")
	if awsRegion == "" {
		awsRegion = os.Getenv("AWS_REGION")
	}
	if awsRegion == "" {
		awsRegion = "us-east-1"
	}

	s3UsePathStyle := false
	if os.Getenv("S3_USE_PATH_STYLE") == "true" {
		s3UsePathStyle = true
	}

	voiceStateTTL := 60
	if v := os.Getenv("VOICE_STATE_TTL"); v != "" {
		if val, err := strconv.Atoi(v); err == nil && val > 0 {
			voiceStateTTL = val
		}
	}

	sessionCookieName := os.Getenv("SESSION_COOKIE_NAME")
	if sessionCookieName == "" {
		sessionCookieName = "session_token"
	}

	sessionCookieSecure := true
	if os.Getenv("SESSION_COOKIE_SECURE") == "false" {
		sessionCookieSecure = false
	}

	sessionTTLStr := os.Getenv("SESSION_TTL_DAYS")
	sessionTTL := 30 * 24 * time.Hour
	if sessionTTLStr != "" {
		if val, err := strconv.Atoi(sessionTTLStr); err == nil && val > 0 {
			sessionTTL = time.Duration(val) * 24 * time.Hour
		}
	}

	allowedOrigins, err := httpauth.ParseAllowedOrigins(os.Getenv("ALLOWED_ORIGINS"))
	if err != nil {
		return nil, err
	}

	prefixes, err := ratelimit.ParseProxyCIDRs(os.Getenv("API_TRUSTED_PROXY_CIDRS"))
	if err != nil {
		return nil, fmt.Errorf("API_TRUSTED_PROXY_CIDRS: %w", err)
	}
	var trustedProxyCIDRs []string
	for _, prefix := range prefixes {
		trustedProxyCIDRs = append(trustedProxyCIDRs, prefix.String())
	}

	awsAccessKeyID := os.Getenv("S3_ACCESS_KEY")
	awsSecretAccessKey := os.Getenv("S3_SECRET_KEY")
	if awsAccessKeyID == "" && awsSecretAccessKey == "" {
		awsAccessKeyID = os.Getenv("AWS_ACCESS_KEY_ID")
		awsSecretAccessKey = os.Getenv("AWS_SECRET_ACCESS_KEY")
	}
	if awsAccessKeyID == "" || awsSecretAccessKey == "" {
		return nil, fmt.Errorf("S3_ACCESS_KEY and S3_SECRET_KEY (or AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY) are required")
	}

	liveKitAPIKey := os.Getenv("LIVEKIT_API_KEY")
	liveKitAPISecret := os.Getenv("LIVEKIT_API_SECRET")
	if liveKitAPIKey == "" || liveKitAPISecret == "" {
		return nil, fmt.Errorf("LIVEKIT_API_KEY and LIVEKIT_API_SECRET are required")
	}

	liveKitURL := os.Getenv("LIVEKIT_URL")
	if liveKitURL == "" {
		liveKitURL = "ws://127.0.0.1:7880"
	}
	liveKitHost, err := url.Parse(liveKitURL)
	if err != nil || liveKitHost.Hostname() == "" || (liveKitHost.Scheme != "ws" && liveKitHost.Scheme != "wss") || liveKitHost.User != nil || liveKitHost.RawQuery != "" || liveKitHost.Fragment != "" || (liveKitHost.Path != "" && liveKitHost.Path != "/") {
		return nil, fmt.Errorf("LIVEKIT_URL must be a ws(s) origin")
	}
	liveKitMode := os.Getenv("LIVEKIT_MODE")
	if liveKitMode == "" {
		liveKitMode = "self-hosted"
		if strings.HasSuffix(strings.ToLower(liveKitHost.Hostname()), ".livekit.cloud") {
			liveKitMode = "cloud"
		}
	}
	if liveKitMode != "self-hosted" && liveKitMode != "cloud" {
		return nil, fmt.Errorf("LIVEKIT_MODE must be self-hosted or cloud")
	}
	if liveKitMode == "cloud" && liveKitHost.Scheme != "wss" {
		return nil, fmt.Errorf("LIVEKIT_MODE=cloud requires a secure wss LIVEKIT_URL")
	}
	if liveKitMode == "self-hosted" && strings.HasSuffix(strings.ToLower(liveKitHost.Hostname()), ".livekit.cloud") {
		return nil, fmt.Errorf("LiveKit Cloud endpoints require LIVEKIT_MODE=cloud")
	}
	liveKitSignalURL := liveKitURL
	if liveKitMode == "self-hosted" {
		liveKitSignalURL = os.Getenv("LIVEKIT_SIGNAL_URL")
		if liveKitSignalURL == "" {
			apiURL := os.Getenv("NEXT_PUBLIC_API_URL")
			if apiURL == "" {
				apiURL = "http://127.0.0.1:" + port
			}
			public, err := url.Parse(apiURL)
			if err != nil || public.Hostname() == "" || (public.Scheme != "http" && public.Scheme != "https") {
				return nil, fmt.Errorf("set LIVEKIT_SIGNAL_URL to the public Synapse signaling endpoint")
			}
			if public.Scheme == "https" {
				public.Scheme = "wss"
			} else {
				public.Scheme = "ws"
			}
			public.Path, public.RawPath, public.RawQuery, public.Fragment, public.User = "/livekit", "", "", "", nil
			liveKitSignalURL = public.String()
		}
		public, err := url.Parse(liveKitSignalURL)
		if err != nil || public.Hostname() == "" || (public.Scheme != "ws" && public.Scheme != "wss") || public.Path != "/livekit" || public.RawQuery != "" || public.Fragment != "" || public.User != nil {
			return nil, fmt.Errorf("LIVEKIT_SIGNAL_URL must be the public ws(s) /livekit endpoint")
		}
	}

	s3Bucket := os.Getenv("S3_BUCKET")
	if s3Bucket == "" {
		s3Bucket = "synapse-bucket"
	}

	s3Endpoint := os.Getenv("S3_ENDPOINT")
	if s3Endpoint == "" {
		s3Endpoint = "http://localhost:4566"
	}

	return &Config{
		Port:                port,
		DBHost:              dbHost,
		DBPort:              dbPort,
		DBUser:              dbUser,
		DBPassword:          dbPassword,
		DBName:              dbName,
		DBSSLMode:           dbSSLMode,
		RedisHost:           redisHost,
		RedisPort:           redisPort,
		RedisPassword:       redisPassword,
		RedisDB:             redisDB,
		NodeID:              nodeID,
		AWSRegion:           awsRegion,
		AWSAccessKeyID:      awsAccessKeyID,
		AWSSecretAccessKey:  awsSecretAccessKey,
		S3Bucket:            s3Bucket,
		S3Endpoint:          s3Endpoint,
		S3UsePathStyle:      s3UsePathStyle,
		LiveKitURL:          liveKitURL,
		LiveKitSignalURL:    liveKitSignalURL,
		LiveKitCloud:        liveKitMode == "cloud",
		LiveKitAPIKey:       liveKitAPIKey,
		LiveKitAPISecret:    liveKitAPISecret,
		VoiceStateTTL:       voiceStateTTL,
		SessionCookieName:   sessionCookieName,
		SessionCookieSecure: sessionCookieSecure,
		SessionTTL:          sessionTTL,
		AllowedOrigins:      allowedOrigins,
		TrustedProxyCIDRs:   trustedProxyCIDRs,
	}, nil
}

func (c *Config) PostgresDSN() string {
	return "postgres://?" + url.Values{
		"host":     {c.DBHost},
		"port":     {c.DBPort},
		"user":     {c.DBUser},
		"password": {c.DBPassword},
		"dbname":   {c.DBName},
		"sslmode":  {c.DBSSLMode},
	}.Encode()
}

func (c *Config) RedisAddress() string {
	return fmt.Sprintf("%s:%s", c.RedisHost, c.RedisPort)
}
