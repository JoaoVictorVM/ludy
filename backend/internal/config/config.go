// Package config loads the bot's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DefaultTimezone is used when LUDY_TIMEZONE is not set.
const DefaultTimezone = "America/Sao_Paulo"

// DefaultPendingActionTTL is used when LUDY_PENDING_ACTION_TTL is not set.
const DefaultPendingActionTTL = 24 * time.Hour

// DefaultReversalTTL is used when LUDY_REVERSAL_TTL is not set.
const DefaultReversalTTL = 24 * time.Hour

// tokenFormat is the shape of a Telegram bot token: the bot's ID and a secret.
// The token goes into the Bot API URL, where other characters could break the
// URL and surface the token in an error.
var tokenFormat = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)

// ValidTelegramToken reports whether token has the shape of a bot token. Only
// Telegram knows whether it works.
func ValidTelegramToken(token string) bool { return tokenFormat.MatchString(token) }

// passwordFormat holds the characters that mean themselves both in a .env file
// and in the connection URL that compose.yaml builds.
var passwordFormat = regexp.MustCompile(`^[A-Za-z0-9._:~!&()*+,;=-]+$`)

// ValidDatabasePassword reports whether the bot can connect with password.
func ValidDatabasePassword(password string) bool { return passwordFormat.MatchString(password) }

// ValidTimezone reports whether name is an IANA time zone.
func ValidTimezone(name string) bool {
	// LoadLocation also accepts "", and "Local", which is whatever the machine uses.
	_, err := time.LoadLocation(name)
	return err == nil && name != "" && name != "Local"
}

// ParseTelegramID reads the ID of a Telegram account, which is always positive.
func ParseTelegramID(raw string) (int64, bool) {
	id, err := strconv.ParseInt(raw, 10, 64)
	return id, err == nil && id > 0
}

// Config holds the bot's settings.
type Config struct {
	TelegramToken        string
	AuthorizedTelegramID int64
	Timezone             string
	DatabaseURL          string
	// PendingActionTTL is how long the user has to approve a pending action.
	PendingActionTTL time.Duration
	// ReversalTTL is how long the user can undo what an interaction saved.
	ReversalTTL time.Duration
	// The IGDB credentials are both empty in an installation without catalog.
	IGDBClientID     string
	IGDBClientSecret string
}

// Load reads the configuration through getenv (os.Getenv in production).
// Errors name the offending variable and never include its value.
func Load(getenv func(string) string) (Config, error) {
	var errs []error
	required := func(name string) string {
		v := strings.TrimSpace(getenv(name))
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required", name))
		}
		return v
	}
	duration := func(name string, fallback time.Duration) time.Duration {
		raw := strings.TrimSpace(getenv(name))
		if raw == "" {
			return fallback
		}
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("%s must be a positive duration, such as 24h", name))
		}
		return d
	}

	databaseURL, err := LoadDatabaseURL(getenv)
	errs = append(errs, err)
	cfg := Config{
		TelegramToken: required("TELEGRAM_BOT_TOKEN"),
		DatabaseURL:   databaseURL,
		Timezone:      strings.TrimSpace(getenv("LUDY_TIMEZONE")),

		PendingActionTTL: duration("LUDY_PENDING_ACTION_TTL", DefaultPendingActionTTL),
		ReversalTTL:      duration("LUDY_REVERSAL_TTL", DefaultReversalTTL),
	}
	if strings.TrimSpace(getenv("IGDB_CLIENT_ID")+getenv("IGDB_CLIENT_SECRET")) != "" {
		cfg.IGDBClientID = required("IGDB_CLIENT_ID")
		cfg.IGDBClientSecret = required("IGDB_CLIENT_SECRET")
	}
	if cfg.Timezone == "" {
		cfg.Timezone = DefaultTimezone
	}
	if !ValidTimezone(cfg.Timezone) {
		errs = append(errs, errors.New("LUDY_TIMEZONE must be an IANA time zone, such as "+DefaultTimezone))
	}
	if cfg.TelegramToken != "" && !ValidTelegramToken(cfg.TelegramToken) {
		errs = append(errs, errors.New("TELEGRAM_BOT_TOKEN is not a valid bot token; copy it again from @BotFather"))
	}
	if raw := required("LUDY_AUTHORIZED_TELEGRAM_ID"); raw != "" {
		id, ok := ParseTelegramID(raw)
		if !ok {
			errs = append(errs, errors.New("LUDY_AUTHORIZED_TELEGRAM_ID must be a positive number"))
		}
		cfg.AuthorizedTelegramID = id
	}
	return cfg, errors.Join(errs...)
}

// LoadDatabaseURL reads only the database URL, for commands that need no other
// setting. Its errors follow the same rules as Load's.
func LoadDatabaseURL(getenv func(string) string) (string, error) {
	v := strings.TrimSpace(getenv("LUDY_DATABASE_URL"))
	if v == "" {
		return "", errors.New("LUDY_DATABASE_URL is required")
	}
	if !validDatabaseURL(v) {
		return "", errors.New("LUDY_DATABASE_URL is not a valid PostgreSQL URL; if it is built from POSTGRES_PASSWORD, use only letters and digits in the password")
	}
	return v, nil
}

// validDatabaseURL reports whether raw is a PostgreSQL URL with credentials.
// An unescaped "/", "?", "#" or "@" in the password can make part of it be read
// as a host, database name or option, which connection errors show. Such a URL
// has no credentials left or more than one "@".
func validDatabaseURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil || strings.Count(raw, "@") != 1 {
		return false
	}
	_, err = pgxpool.ParseConfig(raw)
	return err == nil
}
