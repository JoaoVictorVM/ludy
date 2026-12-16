package setup_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func (f *fakeTelegram) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	offset, _ := strconv.Atoi(r.FormValue("offset"))
	switch {
	case f.down:
		w.WriteHeader(http.StatusBadGateway)
	case r.URL.Path == "/bot"+validToken+"/getMe":
		_, _ = io.WriteString(w, `{"ok":true,"result":{"id":42,"is_bot":true,"first_name":"Ludy","username":"meu_ludy_bot"}}`)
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
// the assistant's error. No token typed may ever be shown.
func run(t *testing.T, telegram *fakeTelegram, in io.Reader, secrets ...string) (string, string, error) {
	t.Helper()
	server := httptest.NewServer(telegram)
	t.Cleanup(server.Close)
	envFile := filepath.Join(t.TempDir(), ".env")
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
	for _, secret := range append(secrets, "valid-secret") {
		if strings.Contains(shown, secret) {
			t.Errorf("secret %q was shown:\n%s", secret, shown)
		}
	}
	return out.String(), envFile, err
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

	shown, envFile, err := run(t, telegram, answers(validToken, "s"))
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
		answers("not/a-token", "42:revoked", validToken, "s"), "not/a-token", "revoked")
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

	shown, envFile, err := run(t, telegram, answers(validToken, "", "3", "2"))
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, `1. sem @usuário, nome "Estranho", ID 2002`+"\n", `2. sem @usuário, nome "João", ID 1001`+"\n")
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
	}

	shown, envFile, err := run(t, telegram, in)
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, "Nenhuma mensagem chegou", "Tentar de novo?")
	wantContains(t, readEnv(t, envFile), "LUDY_AUTHORIZED_TELEGRAM_ID=1001\n")
}

func TestGivingUpWritesNothing(t *testing.T) {
	t.Parallel()
	shown, envFile, err := run(t, &fakeTelegram{}, answers(validToken, "n"))

	if err == nil || !strings.Contains(err.Error(), "nada foi gravado") {
		t.Errorf("error = %v, want it to say nothing was saved\n%s", err, shown)
	}
	wantNoFile(t, envFile)
}

func TestSenderNameCannotImitateAUsername(t *testing.T) {
	t.Parallel()
	telegram := &fakeTelegram{}
	telegram.message(2002, `"first_name":"João Silva (@joao)"`)

	shown, _, err := run(t, telegram, answers(validToken, "s"))
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, `sem @usuário, nome "João Silva (@joao)", ID 2002`)
}

func TestSenderNameCannotControlTheTerminal(t *testing.T) {
	t.Parallel()
	telegram := &fakeTelegram{}
	telegram.message(2002, `"first_name":"\u001b[2JJoão\r\n‮"`)

	shown, _, err := run(t, telegram, answers(validToken, "s"))
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, shown)
	}

	wantContains(t, shown, "[2JJoão", "ID 2002")
	if strings.ContainsAny(shown, "\x1b\r‮") {
		t.Errorf("control characters shown: %q", shown)
	}
}

func TestExistingFileIsNotTouched(t *testing.T) {
	t.Parallel()
	envFile := filepath.Join(t.TempDir(), ".env")
	const existing = "POSTGRES_PASSWORD=keep\n"
	if err := os.WriteFile(envFile, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	err := setup.Run(context.Background(), setup.Config{In: answers(), Out: &out, EnvFile: envFile})

	if err == nil || !strings.Contains(err.Error(), "já existe") {
		t.Errorf("error = %v, want it to say the file exists", err)
	}
	if content := readEnv(t, envFile); content != existing {
		t.Errorf("file changed to %q", content)
	}
}

func wantNoFile(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("file exists (stat error = %v), want nothing written", err)
	}
}
