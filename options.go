package botapp

import (
	"fmt"
	"os"
	"time"
)

// Option is a functional option applied to an App during New().
type Option func(*appConfig)

// appConfig holds all App-level configuration.
type appConfig struct {
	botName     string
	token       string
	tokenEnvKey string

	postgresURL    string
	postgresEnvKey string

	transport     string // "polling" | "webhook"
	pollTimeout   time.Duration
	webhookURL    string
	webhookListen string // ":8443"
}

// defaultConfig returns a config with sensible defaults.
func defaultConfig() appConfig {
	return appConfig{
		transport:   "polling",
		pollTimeout: 10 * time.Second,
	}
}

func (c *appConfig) resolveToken() (string, error) {
	if c.tokenEnvKey != "" {
		tok := os.Getenv(c.tokenEnvKey)
		if tok == "" {
			return "", fmt.Errorf("botapp: env var %q is empty", c.tokenEnvKey)
		}
		return tok, nil
	}
	if c.token != "" {
		return c.token, nil
	}
	return "", fmt.Errorf("botapp: no Telegram token configured; use WithTelegramToken or WithTelegramTokenEnv")
}

func (c *appConfig) resolvePostgresURL() (string, error) {
	if c.postgresEnvKey != "" {
		u := os.Getenv(c.postgresEnvKey)
		if u == "" {
			return "", fmt.Errorf("botapp: env var %q is empty", c.postgresEnvKey)
		}
		return u, nil
	}
	if c.postgresURL != "" {
		return c.postgresURL, nil
	}
	return "", fmt.Errorf("botapp: no Postgres URL configured; use WithPostgresURL or WithPostgresFromEnv")
}

// WithBotName sets a human-readable name for the bot, used in logs.
func WithBotName(name string) Option {
	return func(c *appConfig) { c.botName = name }
}

// WithTelegramToken sets the bot token inline. Prefer WithTelegramTokenEnv in production.
func WithTelegramToken(token string) Option {
	return func(c *appConfig) { c.token = token }
}

// WithTelegramTokenEnv reads the Telegram bot token from the named environment variable.
func WithTelegramTokenEnv(key string) Option {
	return func(c *appConfig) { c.tokenEnvKey = key }
}

// WithPostgresURL sets the PostgreSQL connection string directly.
func WithPostgresURL(url string) Option {
	return func(c *appConfig) { c.postgresURL = url }
}

// WithPostgresFromEnv reads the PostgreSQL connection string from the named
// environment variable. If key is empty, defaults to "POSTGRES_URL".
func WithPostgresFromEnv(key ...string) Option {
	envKey := "POSTGRES_URL"
	if len(key) > 0 && key[0] != "" {
		envKey = key[0]
	}
	return func(c *appConfig) { c.postgresEnvKey = envKey }
}

// WithPolling configures long-polling transport (default). Suitable for
// development and simple deployments. Optionally sets the poll timeout.
func WithPolling(timeout ...time.Duration) Option {
	return func(c *appConfig) {
		c.transport = "polling"
		if len(timeout) > 0 {
			c.pollTimeout = timeout[0]
		}
	}
}

// WithWebhook configures webhook transport. publicURL is the HTTPS URL
// Telegram will POST updates to; listenAddr is the local address to bind
// (e.g. ":8443").
func WithWebhook(publicURL, listenAddr string) Option {
	return func(c *appConfig) {
		c.transport = "webhook"
		c.webhookURL = publicURL
		c.webhookListen = listenAddr
	}
}
