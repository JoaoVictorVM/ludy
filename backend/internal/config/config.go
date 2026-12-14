// Package config loads the bot's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// DefaultTimezone is used when LUDY_TIMEZONE is not set.
const DefaultTimezone = "America/Sao_Paulo"

// Config holds the bot's settings.
type Config struct {
	TelegramToken        string
	AuthorizedTelegramID int64
	Timezone             string
	DatabaseURL          string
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

	cfg := Config{
		TelegramToken: required("TELEGRAM_BOT_TOKEN"),
		DatabaseURL:   required("LUDY_DATABASE_URL"),
		Timezone:      strings.TrimSpace(getenv("LUDY_TIMEZONE")),
	}
	if cfg.Timezone == "" {
		cfg.Timezone = DefaultTimezone
	}
	if raw := required("LUDY_AUTHORIZED_TELEGRAM_ID"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			errs = append(errs, errors.New("LUDY_AUTHORIZED_TELEGRAM_ID must be a positive number"))
		}
		cfg.AuthorizedTelegramID = id
	}
	return cfg, errors.Join(errs...)
}
