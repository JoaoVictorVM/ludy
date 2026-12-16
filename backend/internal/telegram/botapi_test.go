package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path"
	"sync"
	"testing"
	"time"

	"github.com/go-telegram/bot"
)

const (
	okMe      = `{"ok":true,"result":{"id":1,"is_bot":true,"first_name":"Ludy","username":"ludy_bot"}}`
	okMessage = `{"ok":true,"result":{"message_id":1,"date":0,"chat":{"id":1001,"type":"private"}}}`
)

// fakeAPI imitates the Telegram Bot API: each method answers with its queued
// responses in order and then repeats the last one. getUpdates without a
// response left holds the request open, as long polling does.
type fakeAPI struct {
	mu        sync.Mutex
	responses map[string][]string
	calls     map[string]int
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The server notices that the client left only after the body is read.
	_, _ = io.Copy(io.Discard, r.Body)
	method := path.Base(r.URL.Path)
	f.mu.Lock()
	f.calls[method]++
	queue := f.responses[method]
	if method == "getUpdates" && len(queue) == 0 {
		f.mu.Unlock()
		<-r.Context().Done()
		return
	}
	response := queue[0]
	if method == "getUpdates" || len(queue) > 1 {
		f.responses[method] = queue[1:]
	}
	f.mu.Unlock()
	_, _ = io.WriteString(w, response)
}

func (f *fakeAPI) count(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[method]
}

func connect(t *testing.T, responses map[string][]string) (*BotAPI, *fakeAPI, error) {
	t.Helper()
	api := &fakeAPI{responses: responses, calls: map[string]int{}}
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	b, err := newBotAPI(ctx, "1:secret", slog.New(slog.NewTextHandler(io.Discard, nil)), bot.WithServerURL(server.URL))
	return b, api, err
}

func TestConnectingSurvivesTemporaryFailures(t *testing.T) {
	_, api, err := connect(t, map[string][]string{
		"getMe": {"<html>502 Bad Gateway</html>", `{"ok":false,"error_code":500,"description":"Internal"}`, okMe},
	})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if n := api.count("getMe"); n != 3 {
		t.Errorf("getMe called %d times, want 3", n)
	}
}

func TestInvalidTokenIsRejectedAtOnce(t *testing.T) {
	_, api, err := connect(t, map[string][]string{
		"getMe": {`{"ok":false,"error_code":401,"description":"Unauthorized"}`},
	})
	if !errors.Is(err, ErrRejected) {
		t.Errorf("error = %v, want ErrRejected", err)
	}
	if n := api.count("getMe"); n != 1 {
		t.Errorf("getMe called %d times, want 1", n)
	}
}

func TestRetryWaitsAsLongAsTelegramAsks(t *testing.T) {
	b, _, err := connect(t, map[string][]string{
		"getMe":       {okMe},
		"sendMessage": {`{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":1}}`, okMessage},
	})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	start := time.Now()
	err = Retry(context.Background(), b.log, func(ctx context.Context) error { return b.Send(ctx, 1001, "oi") })
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if waited := time.Since(start); waited < time.Second {
		t.Errorf("retried after %v, want at least 1s", waited)
	}
}

func TestStoppingFinishesTheUpdateInProgressAndTakesNoOther(t *testing.T) {
	update := func(id int) string {
		return fmt.Sprintf(`{"update_id":%d,"message":{"message_id":%d,"date":0,"chat":{"id":1001,"type":"private"},"from":{"id":1001,"first_name":"A"},"text":"oi"}}`, id, id)
	}
	b, api, err := connect(t, map[string][]string{
		"getMe":       {okMe},
		"getUpdates":  {`{"ok":true,"result":[` + update(1) + `,` + update(2) + `]}`},
		"sendMessage": {okMessage},
	})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	var handled []int64
	var sendErr error
	_ = b.Run(ctx, func(ctx context.Context, u Update) error {
		handled = append(handled, u.ID)
		stop()
		time.Sleep(50 * time.Millisecond) // still working when the stop arrives
		sendErr = b.Send(ctx, u.ChatID, "resposta")
		return sendErr
	})

	if len(handled) != 1 || handled[0] != 1 {
		t.Errorf("handled updates %v, want only update 1", handled)
	}
	if sendErr != nil || api.count("sendMessage") != 1 {
		t.Errorf("reply not sent while stopping: %v", sendErr)
	}
}
