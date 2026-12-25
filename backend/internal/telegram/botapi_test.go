package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"strings"
	"sync"
	"testing"
	"time"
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
	// params holds the parameters of the last call to each method.
	params map[string]url.Values
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseMultipartForm(1 << 20)
	// The server notices that the client left only after the body is read.
	_, _ = io.Copy(io.Discard, r.Body)
	method := path.Base(r.URL.Path)
	f.mu.Lock()
	f.calls[method]++
	f.params[method] = r.Form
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

func (f *fakeAPI) lastParams(method string) url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.params[method]
}

func connect(t *testing.T, responses map[string][]string) (*BotAPI, *fakeAPI, error) {
	t.Helper()
	api := &fakeAPI{responses: responses, calls: map[string]int{}, params: map[string]url.Values{}}
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	b, err := NewBotAPIAt(ctx, server.URL, "1:secret", slog.New(slog.NewTextHandler(io.Discard, nil)))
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
	err = Retry(context.Background(), b.log, func(ctx context.Context) error {
		_, err := b.Send(ctx, 1001, Message{Text: "oi"})
		return err
	})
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
		_, sendErr = b.Send(ctx, u.ChatID, Message{Text: "resposta"})
		return sendErr
	})

	if len(handled) != 1 || handled[0] != 1 {
		t.Errorf("handled updates %v, want only update 1", handled)
	}
	if sendErr != nil || api.count("sendMessage") != 1 {
		t.Errorf("reply not sent while stopping: %v", sendErr)
	}
}

// wantParams checks the parameters of the last call to method. An empty value
// means the parameter must not be sent.
func wantParams(t *testing.T, api *fakeAPI, method string, want map[string]string) {
	t.Helper()
	got := api.lastParams(method)
	for name, value := range want {
		if got.Get(name) != value {
			t.Errorf("%s: %s = %q, want %q", method, name, got.Get(name), value)
		}
	}
}

func TestSendingAMessageWithButtonsReturnsItsID(t *testing.T) {
	b, api, err := connect(t, map[string][]string{
		"getMe":       {okMe},
		"sendMessage": {`{"ok":true,"result":{"message_id":77,"date":1,"chat":{"id":1001,"type":"private"}}}`},
	})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	id, err := b.Send(context.Background(), 1001, Message{Text: "Qual jogo?", Buttons: [][]Button{
		{{Text: "Hades", Data: "g:1"}, {Text: "Hades II", Data: "g:2"}},
		{{Text: "Cancelar", Data: "x"}},
	}})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if id != 77 {
		t.Errorf("message ID = %d, want 77", id)
	}
	wantParams(t, api, "sendMessage", map[string]string{
		"chat_id":      "1001",
		"text":         "Qual jogo?",
		"reply_markup": `{"inline_keyboard":[[{"text":"Hades","callback_data":"g:1"},{"text":"Hades II","callback_data":"g:2"}],[{"text":"Cancelar","callback_data":"x"}]]}`,
	})

	if _, err := b.Send(context.Background(), 1001, Message{Text: "oi"}); err != nil {
		t.Fatalf("send without buttons: %v", err)
	}
	wantParams(t, api, "sendMessage", map[string]string{"text": "oi", "reply_markup": "", "link_preview_options": ""})

	if _, err := b.Send(context.Background(), 1001, Message{Text: "Hades", ImageURL: "https://example.com/hades.jpg"}); err != nil {
		t.Fatalf("send with an image: %v", err)
	}
	wantParams(t, api, "sendMessage", map[string]string{
		"text":                 "Hades",
		"link_preview_options": `{"url":"https://example.com/hades.jpg","prefer_large_media":true,"show_above_text":true}`,
	})
}

func TestEditingAMessage(t *testing.T) {
	b, api, err := connect(t, map[string][]string{
		"getMe":                  {okMe},
		"editMessageText":        {okMessage},
		"editMessageReplyMarkup": {okMessage},
	})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	if err := b.Edit(context.Background(), 1001, 77, Message{Text: "Página 2", Buttons: [][]Button{{{Text: "Voltar", Data: "p:1"}}}}); err != nil {
		t.Fatalf("edit: %v", err)
	}
	wantParams(t, api, "editMessageText", map[string]string{
		"chat_id":      "1001",
		"message_id":   "77",
		"text":         "Página 2",
		"reply_markup": `{"inline_keyboard":[[{"text":"Voltar","callback_data":"p:1"}]]}`,
	})

	if err := b.RemoveButtons(context.Background(), 1001, 77); err != nil {
		t.Fatalf("remove buttons: %v", err)
	}
	wantParams(t, api, "editMessageReplyMarkup", map[string]string{"chat_id": "1001", "message_id": "77", "reply_markup": ""})
}

func TestTapIsReceivedAndAnswered(t *testing.T) {
	tap := func(updateID, date int) string {
		// Telegram sends date 0 when the message is too old to be accessible.
		return fmt.Sprintf(`{"update_id":%d,"callback_query":{"id":"cb-9","from":{"id":2002,"first_name":"B"},"chat_instance":"1","data":"g:1",
			"message":{"message_id":77,"date":%d,"chat":{"id":1001,"type":"private"}}}}`, updateID, date)
	}
	b, api, err := connect(t, map[string][]string{
		"getMe":               {okMe},
		"getUpdates":          {`{"ok":true,"result":[` + tap(5, 1) + `,` + tap(6, 0) + `]}`},
		"answerCallbackQuery": {`{"ok":true,"result":true}`},
	})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	var got []Update
	_ = b.Run(ctx, func(ctx context.Context, u Update) error {
		got = append(got, u)
		if len(got) == 2 {
			stop()
		}
		return b.AnswerTap(ctx, u.Tap.ID)
	})

	if len(got) != 2 {
		t.Fatalf("received %d updates, want 2: %+v", len(got), got)
	}
	for i, u := range got {
		if u.ID != int64(5+i) || u.ChatID != 1001 || u.SenderID != 2002 || !u.Private {
			t.Errorf("update %+v, want %d from 2002 in private chat 1001", u, 5+i)
		}
		if want := (Tap{ID: "cb-9", Data: "g:1", MessageID: 77}); *u.Tap != want {
			t.Errorf("tap = %+v, want %+v", *u.Tap, want)
		}
	}
	if !strings.Contains(api.lastParams("getUpdates").Get("allowed_updates"), "callback_query") {
		t.Error("the bot does not ask Telegram for taps")
	}
	if n := api.count("answerCallbackQuery"); n != 2 {
		t.Errorf("answered %d taps, want 2", n)
	}
	wantParams(t, api, "answerCallbackQuery", map[string]string{"callback_query_id": "cb-9"})
}
