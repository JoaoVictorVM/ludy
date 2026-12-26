package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/JoaoVictorVM/ludy/backend/internal/config"
)

// load loads a valid configuration with the given variables replaced.
func load(overrides map[string]string) (config.Config, error) {
	env := map[string]string{
		"TELEGRAM_BOT_TOKEN":          "123456:AAbb_cc-DD",
		"LUDY_AUTHORIZED_TELEGRAM_ID": "1001",
		"LUDY_TIMEZONE":               "America/Manaus",
		"LUDY_DATABASE_URL":           "postgres://ludy:abc123@postgres:5432/ludy?sslmode=disable",
	}
	for name, value := range overrides {
		env[name] = value
	}
	return config.Load(func(name string) string { return env[name] })
}

func TestValidConfigurationIsLoaded(t *testing.T) {
	cfg, err := load(nil)
	if err != nil {
		t.Fatalf("valid configuration refused: %v", err)
	}
	want := config.Config{
		TelegramToken:        "123456:AAbb_cc-DD",
		AuthorizedTelegramID: 1001,
		Timezone:             "America/Manaus",
		DatabaseURL:          "postgres://ludy:abc123@postgres:5432/ludy?sslmode=disable",
		PendingActionTTL:     24 * time.Hour,
		ReversalTTL:          24 * time.Hour,
	}
	if cfg != want {
		t.Errorf("config = %+v, want %+v", cfg, want)
	}
}

func TestIGDBCredentialsAreOptionalButComeTogether(t *testing.T) {
	cfg, err := load(map[string]string{"IGDB_CLIENT_ID": " abc ", "IGDB_CLIENT_SECRET": "s3cret"})
	if err != nil || cfg.IGDBClientID != "abc" || cfg.IGDBClientSecret != "s3cret" {
		t.Errorf("credentials not loaded: %v", err)
	}

	for given, missing := range map[string]string{"IGDB_CLIENT_ID": "IGDB_CLIENT_SECRET", "IGDB_CLIENT_SECRET": "IGDB_CLIENT_ID"} {
		_, err := load(map[string]string{given: "s3cret"})
		if err == nil || !strings.Contains(err.Error(), missing+" is required") || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("only %s set: error = %v, want it to ask for %s", given, err, missing)
		}
	}
}

func TestMissingTimezoneDefaultsToSaoPaulo(t *testing.T) {
	cfg, err := load(map[string]string{"LUDY_TIMEZONE": ""})
	if err != nil {
		t.Fatalf("missing time zone refused: %v", err)
	}
	if cfg.Timezone != "America/Sao_Paulo" {
		t.Errorf("timezone = %q, want America/Sao_Paulo", cfg.Timezone)
	}
}

func TestDeadlinesArePositiveDurations(t *testing.T) {
	cfg, err := load(map[string]string{"LUDY_PENDING_ACTION_TTL": " 90m ", "LUDY_REVERSAL_TTL": "2h"})
	if err != nil || cfg.PendingActionTTL != 90*time.Minute || cfg.ReversalTTL != 2*time.Hour {
		t.Errorf("deadlines = %v and %v, %v, want 90 minutes and 2 hours", cfg.PendingActionTTL, cfg.ReversalTTL, err)
	}
	for _, name := range []string{"LUDY_PENDING_ACTION_TTL", "LUDY_REVERSAL_TTL"} {
		for _, value := range []string{"0h", "-1h", "24"} {
			if _, err := load(map[string]string{name: value}); err == nil || !strings.Contains(err.Error(), name) {
				t.Errorf("%s = %q: error %v, want one naming it", name, value, err)
			}
		}
	}
}

func TestMissingRequiredVariablesAreAllNamed(t *testing.T) {
	required := []string{"TELEGRAM_BOT_TOKEN", "LUDY_AUTHORIZED_TELEGRAM_ID", "LUDY_DATABASE_URL"}
	_, err := load(map[string]string{required[0]: "", required[1]: " ", required[2]: ""})
	if err == nil {
		t.Fatal("configuration without required variables was accepted")
	}
	for _, name := range required {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not name %s", err, name)
		}
	}
}

func TestInvalidValueIsRefusedWithoutBeingShown(t *testing.T) {
	// Every value contains "s3cret", which must never reach the error.
	for _, tc := range []struct{ scenario, name, value string }{
		{"account ID is not a number", "LUDY_AUTHORIZED_TELEGRAM_ID", "s3cret"},
		{"time zone does not exist", "LUDY_TIMEZONE", "America/s3cret"},
		{"deadline is not a duration", "LUDY_PENDING_ACTION_TTL", "s3cret"},
		{"token without bot ID", "TELEGRAM_BOT_TOKEN", "s3cret"},
		{"token that breaks the API URL", "TELEGRAM_BOT_TOKEN", "123456:s3cret%zz"},
		{"not a database URL", "LUDY_DATABASE_URL", "s3cret"},
		{"unknown database option value", "LUDY_DATABASE_URL", "postgres://ludy:s3cret@postgres:5432/ludy?sslmode=maybe"},
		{"password with a slash", "LUDY_DATABASE_URL", "postgres://ludy:s3cret/x@postgres:5432/ludy"},
		{"password read as port and database", "LUDY_DATABASE_URL", "postgres://ludy:12/s3cret@postgres:5432/ludy"},
		{"password read as port and options", "LUDY_DATABASE_URL", "postgres://ludy:12?s3cret@postgres:5432/ludy"},
		{"password read as host and database", "LUDY_DATABASE_URL", "postgres://ludy:ab@cd/s3cret@postgres:5432/ludy"},
		{"password read as port and fragment", "LUDY_DATABASE_URL", "postgres://ludy:12#s3cret@postgres:5432/ludy"},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			_, err := load(map[string]string{tc.name: tc.value})
			if err == nil {
				t.Fatalf("invalid %s was accepted", tc.name)
			}
			if !strings.Contains(err.Error(), tc.name) {
				t.Errorf("error %q does not name %s", err, tc.name)
			}
			if strings.Contains(err.Error(), "s3cret") {
				t.Errorf("error %q shows the value of %s", err, tc.name)
			}
		})
	}
}

func TestMachineLocalTimezoneIsRefused(t *testing.T) {
	if _, err := load(map[string]string{"LUDY_TIMEZONE": "Local"}); err == nil {
		t.Error("\"Local\" was accepted, but it is not an IANA time zone")
	}
}
