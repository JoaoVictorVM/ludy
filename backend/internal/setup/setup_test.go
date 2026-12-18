package setup_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JoaoVictorVM/ludy/backend/internal/setup"
)

const validToken = "42:valid-secret"

// fakeTelegram is an HTTP server imitating the Bot API for the bot that owns
// validToken. Like Telegram, it keeps updates until a higher offset is asked.
type fakeTelegram struct {
	mu      sync.Mutex
	updates []string // JSON; the update at index i has ID i+1
	down    bool
	busy    bool // another program is receiving the updates
}

// message makes an account send a private message to the bot.
func (f *fakeTelegram) message(senderID int64, sender string) {
	f.add(fmt.Sprintf(`{"id":%d,"type":"private"}`, senderID), senderID, sender)
}

// groupMessage makes an account write in a group the bot is in.
func (f *fakeTelegram) groupMessage(senderID int64, sender string) {
	f.add(`{"id":-500,"type":"group"}`, senderID, sender)
}

func (f *fakeTelegram) add(chat string, senderID int64, sender string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := len(f.updates) + 1
	f.updates = append(f.updates, fmt.Sprintf(
		`{"update_id":%d,"message":{"message_id":%d,"date":0,"chat":%s,"from":{"id":%d,%s},"text":"oi"}}`,
		id, id, chat, senderID, sender))
}

func (f *fakeTelegram) pending(offset int) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.updates[min(max(offset-1, 0), len(f.updates)):]
}

func (f *fakeTelegram) setBusy(busy bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.busy = busy
}

func (f *fakeTelegram) isBusy() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.busy
}

func (f *fakeTelegram) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	offset, _ := strconv.Atoi(r.FormValue("offset"))
	switch {
	case f.down:
		w.WriteHeader(http.StatusBadGateway)
	case r.URL.Path == "/bot"+validToken+"/getMe":
		_, _ = io.WriteString(w, `{"ok":true,"result":{"id":42,"is_bot":true,"first_name":"Ludy","username":"meu_ludy_bot"}}`)
	case r.URL.Path == "/bot"+validToken+"/getUpdates" && f.isBusy():
		_, _ = io.WriteString(w, `{"ok":false,"error_code":409,"description":"Conflict: terminated by other getUpdates request"}`)
	case r.URL.Path == "/bot"+validToken+"/getUpdates":
		for len(f.pending(offset)) == 0 {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":[`+strings.Join(f.pending(offset), ",")+`]}`)
	default:
		_, _ = io.WriteString(w, `{"ok":false,"error_code":401,"description":"Unauthorized"}`)
	}
}

// typed is the installer at the keyboard: each answer is produced only when the
// assistant waits for it, so it can also act on Telegram first.
type typed []func() string

func (a *typed) Read(p []byte) (int, error) {
	if len(*a) == 0 {
		return 0, io.EOF
	}
	next := (*a)[0]
	*a = (*a)[1:]
	return copy(p, next()+"\n"), nil
}

func answers(lines ...string) *typed {
	var a typed
	for _, line := range lines {
		a = append(a, func() string { return line })
	}
	return &a
}

// run goes through the assistant and returns the text shown, the .env path and
// the assistant's error. No token or password may ever be shown.
func run(t *testing.T, telegram *fakeTelegram, in io.Reader, secrets ...string) (string, string, error) {
	t.Helper()
	return runIn(t, filepath.Join(t.TempDir(), ".env"), telegram, in, secrets...)
}

// rerun is run on an installation that already has a .env file.
func rerun(t *testing.T, existing string, telegram *fakeTelegram, in io.Reader, secrets ...string) (string, string, error) {
	t.Helper()
	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	return runIn(t, envFile, telegram, in, secrets...)
}

func runIn(t *testing.T, envFile string, telegram *fakeTelegram, in io.Reader, secrets ...string) (string, string, error) {
	t.Helper()
	server := httptest.NewServer(telegram)
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var out strings.Builder
	err := setup.Run(ctx, setup.Config{
		In:             in,
		Out:            &out,
		EnvFile:        envFile,
		TelegramURL:    server.URL,
		ConnectTimeout: 500 * time.Millisecond,
		MessageTimeout: 2 * time.Second,
	})
	shown := out.String()
	if err != nil {
		shown += err.Error()
	}
	secrets = append(secrets, "valid-secret")
	if content, err := os.ReadFile(envFile); err == nil {
		if password := passwordIn(string(content)); password != "" {
			secrets = append(secrets, password)
		}
	}
	for _, secret := range secrets {
		if strings.Contains(shown, secret) {
			t.Errorf("secret %q was shown:\n%s", secret, shown)
		}
	}
	return out.String(), envFile, err
}

func passwordIn(env string) string {
	_, rest, _ := strings.Cut(env, "POSTGRES_PASSWORD=")
	password, _, _ := strings.Cut(rest, "\n")
	return strings.TrimSpace(password)
}

func readEnv(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read generated file: %v", err)
	}
	return string(content)
}

func wantContains(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%q not found in:\n%s", want, text)
		}
	}
}

func TestValidTokenAndConfirmedAccountAreSaved(t *testing.T) {
	t.Parallel()
	telegram := &fakeTelegram{}
	telegram.message(1001, `"first_name":"João","last_name":"Silva","username":"joao"`)

	shown, envFile, err := run(t, telegram, answers(validToken, "s", ""))
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, "@meu_ludy_bot", `@joao, nome "João Silva", ID 1001`)
	wantContains(t, readEnv(t, envFile), "\nTELEGRAM_BOT_TOKEN="+validToken+"\n", "\nLUDY_AUTHORIZED_TELEGRAM_ID=1001\n")
	if runtime.GOOS != "windows" { // which has no such permission bits
		info, err := os.Stat(envFile)
		if err != nil {
			t.Fatal(err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Errorf("file mode = %o, want 600", mode)
		}
	}
}

func TestInvalidTokenIsRefusedAndAskedAgain(t *testing.T) {
	t.Parallel()
	telegram := &fakeTelegram{}
	telegram.message(1001, `"first_name":"João"`)

	shown, envFile, err := run(t, telegram,
		answers("not/a-token", "42:revoked", validToken, "s", ""), "not/a-token", "revoked")
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, "não parece um token", "recusou esse token", "@meu_ludy_bot")
	if n := strings.Count(shown, "Token do bot"); n != 3 {
		t.Errorf("token asked %d times, want 3", n)
	}
	wantContains(t, readEnv(t, envFile), "TELEGRAM_BOT_TOKEN="+validToken+"\n")
}

func TestUnreachableTelegramIsNotTakenForAnInvalidToken(t *testing.T) {
	t.Parallel()
	telegram := &fakeTelegram{down: true}

	shown, envFile, err := run(t, telegram, answers(validToken))

	if err == nil {
		t.Error("setup succeeded without reaching Telegram")
	}
	wantContains(t, shown, "Não consegui falar com o Telegram")
	if strings.Contains(shown, "recusou") {
		t.Errorf("token reported as refused:\n%s", shown)
	}
	wantNoFile(t, envFile)
}

func TestAccountIsChosenWhenSeveralWrote(t *testing.T) {
	t.Parallel()
	telegram := &fakeTelegram{}
	telegram.message(2002, `"first_name":"Estranho"`)
	telegram.message(1001, `"first_name":"João"`)
	telegram.message(2002, `"first_name":"Estranho"`)

	shown, envFile, err := run(t, telegram, answers(validToken, "", "3", "2", ""))
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, `1. sem @usuário, nome "Estranho", ID 2002`+"\n", `2. sem @usuário, nome "João", ID 1001`+"\n")
	wantContains(t, readEnv(t, envFile), "LUDY_AUTHORIZED_TELEGRAM_ID=1001\n")
}

func TestTapOnAButtonIsNotTakenForAMessage(t *testing.T) {
	t.Parallel()
	telegram := &fakeTelegram{updates: []string{
		`{"update_id":1,"callback_query":{"id":"1","from":{"id":2002,"first_name":"Estranho"},"data":"x","message":{"message_id":1,"date":0,"chat":{"id":2002,"type":"private"}}}}`,
	}}
	telegram.message(1001, `"first_name":"João"`)

	shown, envFile, err := run(t, telegram, answers(validToken, "s", ""))
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}
	if strings.Contains(shown, "Estranho") {
		t.Errorf("offered an account that only tapped a button:\n%s", shown)
	}
	wantContains(t, readEnv(t, envFile), "LUDY_AUTHORIZED_TELEGRAM_ID=1001\n")
}

func TestAccountsThatAreNotTheInstallersAreSkipped(t *testing.T) {
	t.Parallel()
	for name, strangers := range map[string][]int64{"one": {2002}, "several": {2002, 3003}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			telegram := &fakeTelegram{}
			for _, id := range strangers {
				telegram.message(id, `"first_name":"Estranho"`)
			}
			none := "n"
			if len(strangers) > 1 {
				none = "0"
			}
			in := &typed{
				func() string { return validToken },
				func() string {
					telegram.message(1001, `"first_name":"João"`)
					return none
				},
				func() string { return "s" },
				func() string { return "" },
			}

			shown, envFile, err := run(t, telegram, in)
			if err != nil {
				t.Fatalf("setup: %v\n%s", err, shown)
			}
			wantContains(t, readEnv(t, envFile), "LUDY_AUTHORIZED_TELEGRAM_ID=1001\n")
		})
	}
}

func TestWaitingAgainAfterNoMessageArrives(t *testing.T) {
	t.Parallel()
	telegram := &fakeTelegram{}
	// The bot only answers in private, so a group message does not count.
	telegram.groupMessage(1001, `"first_name":"João"`)
	in := &typed{
		func() string { return validToken },
		func() string {
			telegram.message(1001, `"first_name":"João"`)
			return "s"
		},
		func() string { return "s" },
		func() string { return "" },
	}

	shown, envFile, err := run(t, telegram, in)
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, "Nenhuma mensagem chegou", "Tentar de novo?")
	wantContains(t, readEnv(t, envFile), "LUDY_AUTHORIZED_TELEGRAM_ID=1001\n")
}

func TestAccountStaysPendingWhenTheInstallerGivesUp(t *testing.T) {
	t.Parallel()
	shown, envFile, err := run(t, &fakeTelegram{}, answers(validToken, "n", ""))
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, "[válido] Bot: @meu_ludy_bot", "[pendente] Conta autorizada", "[válido] Fuso horário", "de novo")
	wantContains(t, readEnv(t, envFile), "TELEGRAM_BOT_TOKEN="+validToken+"\n", "LUDY_AUTHORIZED_TELEGRAM_ID=\n")
}

func TestInterruptedSetupChangesNothing(t *testing.T) {
	t.Parallel()
	shown, envFile, err := run(t, &fakeTelegram{}, answers(validToken))
	if err == nil || !strings.Contains(err.Error(), "nada foi gravado") {
		t.Errorf("error = %v, want it to say nothing was saved\n%s", err, shown)
	}
	wantNoFile(t, envFile)

	_, envFile, err = rerun(t, configured, &fakeTelegram{}, answers("n", validToken, "s"))
	if err == nil {
		t.Error("setup succeeded without every answer")
	}
	if content := readEnv(t, envFile); content != configured {
		t.Errorf("file changed to %q", content)
	}
}

func TestSenderNameCannotImitateAUsername(t *testing.T) {
	t.Parallel()
	telegram := &fakeTelegram{}
	telegram.message(2002, `"first_name":"João Silva (@joao)"`)

	shown, _, err := run(t, telegram, answers(validToken, "s", ""))
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, `sem @usuário, nome "João Silva (@joao)", ID 2002`)
}

func TestSenderNameCannotControlTheTerminal(t *testing.T) {
	t.Parallel()
	telegram := &fakeTelegram{}
	telegram.message(2002, `"first_name":"\u001b[2JJoão\r\n\u202e"`)

	shown, _, err := run(t, telegram, answers(validToken, "s", ""))
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, "[2JJoão", "ID 2002")
	if strings.ContainsAny(shown, "\x1b\r\u202e") {
		t.Errorf("control characters shown: %q", shown)
	}
}

func TestTimezoneIsAskedWithADefaultAndValidated(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		typed []string
		want  string
	}{
		"default": {[]string{""}, "America/Sao_Paulo"},
		"chosen":  {[]string{"Brasilia", "Local", "America/Manaus"}, "America/Manaus"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			telegram := &fakeTelegram{}
			telegram.message(1001, `"first_name":"João"`)

			shown, envFile, err := run(t, telegram, answers(append([]string{validToken, "s"}, test.typed...)...))
			if err != nil {
				t.Fatalf("setup: %v\n%s", err, shown)
			}

			wantContains(t, shown, "America/Sao_Paulo", "[válido] Fuso horário: "+test.want)
			if n := strings.Count(shown, "não é um fuso"); n != len(test.typed)-1 {
				t.Errorf("%d time zones refused, want %d:\n%s", n, len(test.typed)-1, shown)
			}
			wantContains(t, readEnv(t, envFile), "LUDY_TIMEZONE="+test.want+"\n")
		})
	}
}

func TestDatabasePasswordIsGeneratedAtRandom(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for range 2 {
		telegram := &fakeTelegram{}
		telegram.message(1001, `"first_name":"João"`)
		shown, envFile, err := run(t, telegram, answers(validToken, "s", ""))
		if err != nil {
			t.Fatalf("setup: %v\n%s", err, shown)
		}
		wantContains(t, shown, "[válido] Senha do banco", "Tudo pronto")
		password := passwordIn(readEnv(t, envFile))
		if !regexp.MustCompile(`^[A-Za-z0-9]{20,}$`).MatchString(password) {
			t.Errorf("password %q is not long, or not only letters and digits", password)
		}
		seen[password] = true
	}
	if len(seen) != 2 {
		t.Error("the same password was generated twice")
	}
}

// configured is a complete .env as someone could have edited it by hand.
const configured = "# mine\nPOSTGRES_PASSWORD=keep-this\nTELEGRAM_BOT_TOKEN=" + validToken +
	"\nLUDY_AUTHORIZED_TELEGRAM_ID=1001\nLUDY_TIMEZONE=America/Manaus # home\nOTHER=x\n"

func TestKeepingEveryValueLeavesTheFileAsItWas(t *testing.T) {
	t.Parallel()
	shown, envFile, err := rerun(t, configured, &fakeTelegram{}, answers("s", "s", "s"))
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, "ID 1001", "America/Manaus", "Tudo pronto",
		"[válido] Bot: @meu_ludy_bot", "[válido] Conta autorizada: ID 1001",
		"[válido] Fuso horário: America/Manaus", "[válido] Senha do banco: mantida")
	if content := readEnv(t, envFile); content != configured {
		t.Errorf("file changed to:\n%s", content)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(envFile)
		if err != nil {
			t.Fatal(err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Errorf("file mode = %o, want 600", mode)
		}
	}
}

func TestOnlyTheValuesReplacedChange(t *testing.T) {
	t.Parallel()
	telegram := &fakeTelegram{}
	telegram.message(3003, `"first_name":"João"`)
	existing := strings.Replace(configured, validToken, "41:old-one", 1)

	shown, envFile, err := rerun(t, existing, telegram,
		answers("n", validToken, "n", "s", "n", "America/Recife"), "old-one")
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	want := "# mine\nPOSTGRES_PASSWORD=keep-this\nTELEGRAM_BOT_TOKEN=" + validToken +
		"\nLUDY_AUTHORIZED_TELEGRAM_ID=3003\nLUDY_TIMEZONE=America/Recife\nOTHER=x\n"
	if content := readEnv(t, envFile); content != want {
		t.Errorf("file = %q\nwant   %q", content, want)
	}
}

func TestExistingPasswordIsPreservedHoweverItIsWritten(t *testing.T) {
	t.Parallel()
	for name, line := range map[string]string{
		"exported":        "export POSTGRES_PASSWORD=keep-this",
		"quoted":          `POSTGRES_PASSWORD="keep-this"`,
		"spaced":          "  POSTGRES_PASSWORD = keep-this",
		"windows":         "POSTGRES_PASSWORD=keep-this\r",
		"byte order mark": "\ufeffPOSTGRES_PASSWORD=keep-this",
		"colon":           "POSTGRES_PASSWORD: keep-this",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			shown, envFile, err := rerun(t, line+"\n", &fakeTelegram{}, answers(validToken, "n", ""), "keep-this")
			if err != nil {
				t.Fatalf("setup: %v\n%s", err, shown)
			}
			content := readEnv(t, envFile)
			if !strings.HasPrefix(content, line+"\n") || strings.Count(content, "POSTGRES_PASSWORD") != 1 {
				t.Errorf("password not preserved as written: %q", content)
			}
			wantContains(t, shown, "[válido] Senha do banco: mantida")
		})
	}
}

func TestMissingPasswordIsGeneratedInAnExistingFile(t *testing.T) {
	t.Parallel()
	for name, line := range map[string]string{"blank": "POSTGRES_PASSWORD=", "absent": "OTHER=x"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			shown, envFile, err := rerun(t, line, &fakeTelegram{}, answers(validToken, "n", ""))
			if err != nil {
				t.Fatalf("setup: %v\n%s", err, shown)
			}
			if password := passwordIn(readEnv(t, envFile)); len(password) < 20 {
				t.Errorf("password = %q, want a generated one", password)
			}
		})
	}
}

// Compose reads a password in all of these. Generating another one would lock the
// installer out of the database.
func TestPasswordThatCannotBeReadIsNeverReplaced(t *testing.T) {
	t.Parallel()
	for name, existing := range map[string]string{
		"invisible space before":    "\u00a0POSTGRES_PASSWORD=real\n",
		"invisible space after":     "POSTGRES_PASSWORD\u00a0=real\n",
		"after another on the line": "A='x' POSTGRES_PASSWORD=real\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			shown, envFile, err := rerun(t, existing, &fakeTelegram{}, answers(validToken, "n", ""), "real")

			if err == nil || !strings.Contains(err.Error(), "POSTGRES_PASSWORD") {
				t.Errorf("error = %v, want it to name the setting\n%s", err, shown)
			}
			if content := readEnv(t, envFile); content != existing {
				t.Errorf("file changed to %q", content)
			}
		})
	}
}

func TestPasswordTheBotCannotUseIsPendingButKept(t *testing.T) {
	t.Parallel()
	for name, password := range map[string]string{
		"breaks the URL":              "a/b@c",
		"changed by the URL":          "a%41b",
		"a variable for Compose":      "$UNSET",
		"literally this, for Compose": " # fill in",
		"unclosed quote":              `"unclosed`,
		"in two lines":                "\"\nreal\"",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			existing := strings.Replace(configured, "keep-this", password, 1)

			shown, envFile, err := rerun(t, existing, &fakeTelegram{}, answers("s", "s", "s"), password)
			if err != nil {
				t.Fatalf("setup: %v\n%s", err, shown)
			}

			wantContains(t, shown, "[pendente] Senha do banco")
			if content := readEnv(t, envFile); content != existing {
				t.Errorf("file changed to %q", content)
			}
		})
	}
}

func TestInvalidConfiguredValuesAreAskedAgainWithoutBeingShown(t *testing.T) {
	t.Parallel()
	telegram := &fakeTelegram{}
	telegram.message(1001, `"first_name":"João"`)
	existing := "TELEGRAM_BOT_TOKEN=bad1\nLUDY_AUTHORIZED_TELEGRAM_ID=bad2\nLUDY_TIMEZONE=bad3\n"

	shown, envFile, err := rerun(t, existing, telegram, answers(validToken, "s", ""), "bad1", "bad2", "bad3")
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, "O token configurado não é válido", "A conta configurada não é válida", "O fuso configurado não é válido")
	wantContains(t, readEnv(t, envFile), "TELEGRAM_BOT_TOKEN="+validToken+"\nLUDY_AUTHORIZED_TELEGRAM_ID=1001\nLUDY_TIMEZONE=America/Sao_Paulo\n")
}

func TestConfiguredTokenRefusedByTelegramIsAskedAgain(t *testing.T) {
	t.Parallel()
	existing := strings.Replace(configured, validToken, "42:revoked", 1)

	shown, envFile, err := rerun(t, existing, &fakeTelegram{}, answers("s", validToken, "s", "s"), "revoked")
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, "recusou")
	if content := readEnv(t, envFile); content != configured {
		t.Errorf("file = %q, want only the token replaced", content)
	}
}

func TestOtherValuesCanChangeWhileTelegramIsUnreachable(t *testing.T) {
	t.Parallel()
	shown, envFile, err := rerun(t, configured, &fakeTelegram{down: true}, answers("s", "n", "n", "America/Recife"))
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, "[pendente] Bot", "[válido] Conta autorizada: ID 1001", "[válido] Fuso horário: America/Recife")
	wantContains(t, readEnv(t, envFile), "LUDY_AUTHORIZED_TELEGRAM_ID=1001\n", "LUDY_TIMEZONE=America/Recife\n")
}

func TestRunningBotIsReportedAsTheReasonNoMessageArrives(t *testing.T) {
	t.Parallel()
	telegram := &fakeTelegram{busy: true}
	in := &typed{
		func() string { return validToken },
		func() string { // the installer stops the bot and tries again
			telegram.setBusy(false)
			telegram.message(1001, `"first_name":"João"`)
			return "s"
		},
		func() string { return "s" },
		func() string { return "" },
	}

	shown, envFile, err := run(t, telegram, in)
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, "docker compose stop bot")
	if strings.Contains(shown, "Nenhuma mensagem") {
		t.Errorf("conflict reported as a missing message:\n%s", shown)
	}
	wantContains(t, readEnv(t, envFile), "LUDY_AUTHORIZED_TELEGRAM_ID=1001\n")
}

func wantNoFile(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("file exists (stat error = %v), want nothing written", err)
	}
}
