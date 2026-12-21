package config

import (
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"

	"github.com/synapse/httpauth"
	"github.com/synapse/ratelimit"
)

// Config holds all environmental configuration variables needed by the Gateway.
type Config struct {
	Port              string // Gateway port to listen on (e.g. 8081).
	RedisHost         string // Redis host address.
	RedisPort         string // Redis port.
	DBHost            string // PostgreSQL host address.
	DBPort            string // PostgreSQL port.
	DBUser            string // PostgreSQL user.
	DBPassword        string // PostgreSQL password.
	DBName            string // PostgreSQL database name.
	DBSSLMode         string // PostgreSQL SSL mode setting.
	SessionCookieName string // Cookie key name holding the session token.
	AllowedOrigins    map[string]bool
	TrustedProxyCIDRs []netip.Prefix
}

// requireEnv fetches the environment variable or fails fast if missing.
func requireEnv(key string) string {
	val := os.Getenv(key)
	if val == "" {
		slog.Error("gateway config error: required environment variable is not set", "variable", key)
		os.Exit(1)
	}
	return val
}

// Load reads config variables from the environment.
// It fails fast (exits the application) if any required variable is missing.
func Load() *Config {
	allowedOrigins, err := httpauth.ParseAllowedOrigins(os.Getenv("ALLOWED_ORIGINS"))
	if err != nil {
		slog.Error("Invalid ALLOWED_ORIGINS configuration: expected comma-separated exact HTTP origins", "err", err)
		os.Exit(1)
	}
	proxyCIDRs, configured := os.LookupEnv("GATEWAY_TRUSTED_PROXY_CIDRS")
	if !configured {
		proxyCIDRs = "127.0.0.1/32,::1/128"
	} // bundled nginx uses loopback
	trustedProxies, err := ratelimit.ParseProxyCIDRs(proxyCIDRs)
	if err != nil {
		slog.Error("Invalid GATEWAY_TRUSTED_PROXY_CIDRS configuration")
		os.Exit(1)
	}

	return &Config{
		Port:              requireEnv("GATEWAY_PORT"),
		RedisHost:         requireEnv("REDIS_HOST"),
		RedisPort:         requireEnv("REDIS_PORT"),
		DBHost:            requireEnv("POSTGRES_HOST"),
		DBPort:            requireEnv("POSTGRES_PORT"),
		DBUser:            requireEnv("POSTGRES_USER"),
		DBPassword:        requireEnv("POSTGRES_PASSWORD"),
		DBName:            requireEnv("POSTGRES_DB"),
		DBSSLMode:         requireEnv("POSTGRES_SSLMODE"),
		SessionCookieName: requireEnv("SESSION_COOKIE_NAME"),
		AllowedOrigins:    allowedOrigins,
		TrustedProxyCIDRs: trustedProxies,
	}
}

// PostgresDSN returns the connection string formatted for the PostgreSQL driver.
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

// RedisAddress returns the endpoint string formatted for the Redis client.
func (c *Config) RedisAddress() string {
	return fmt.Sprintf("%s:%s", c.RedisHost, c.RedisPort)
}
