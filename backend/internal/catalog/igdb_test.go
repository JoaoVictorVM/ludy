package catalog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testClientID     = "client-1d"
	testClientSecret = "s3cret"
)

// fakeIGDB imitates Twitch's token endpoint and the IGDB API. Only the last
// token it issued is valid.
type fakeIGDB struct {
	mu      sync.Mutex
	answers map[string]string // JSON by endpoint
	failure func(w http.ResponseWriter, r *http.Request) bool
	tokens  int // issued
	revoked bool
	calls   []call
}

type call struct {
	endpoint, body string
	at             time.Time
}

func (f *fakeIGDB) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failure != nil && f.failure(w, r) {
		return
	}
	if r.URL.Path == "/oauth2/token" {
		if r.URL.RawQuery != "" {
			http.Error(w, "credentials belong in the body", http.StatusTeapot)
			return
		}
		if r.PostFormValue("client_id") != testClientID || r.PostFormValue("client_secret") != testClientSecret || r.PostFormValue("grant_type") != "client_credentials" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprintf(w, `{"status":403,"message":"invalid client secret %s"}`, r.PostFormValue("client_secret"))
			return
		}
		f.tokens++
		f.revoked = false
		_, _ = fmt.Fprintf(w, `{"access_token":"t0ken-%d","expires_in":5000000,"token_type":"bearer"}`, f.tokens)
		return
	}
	body, _ := io.ReadAll(r.Body)
	endpoint := strings.TrimPrefix(r.URL.Path, "/v4/")
	f.calls = append(f.calls, call{endpoint, string(body), time.Now()})
	if f.revoked || r.Header.Get("Client-ID") != testClientID || r.Header.Get("Authorization") != fmt.Sprintf("Bearer t0ken-%d", f.tokens) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprintf(w, `{"message":"Authorization Failure: %s"}`, r.Header.Get("Authorization"))
		return
	}
	_, _ = io.WriteString(w, f.answers[endpoint])
}

func newIGDB(t *testing.T, fake *fakeIGDB, secret string) (*IGDB, *bytes.Buffer) {
	t.Helper()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	logged := &bytes.Buffer{}
	c := NewIGDB(testClientID, secret, slog.New(slog.NewTextHandler(logged, nil)))
	c.tokenURL, c.apiURL = server.URL+"/oauth2/token", server.URL+"/v4"
	return c, logged
}

func TestSearchReturnsGamesInTheCatalogsFormat(t *testing.T) {
	fake := &fakeIGDB{answers: map[string]string{"games": `[
		{"id":113112,"name":"Hades","first_release_date":1600300800,"cover":{"id":1,"image_id":"co39vc"},
		 "platforms":[{"id":6,"name":"PC (Microsoft Windows)"},{"id":130,"name":"Nintendo Switch"}]},
		{"id":7,"name":"Hades Nobody Knows"}]`}}
	c, _ := newIGDB(t, fake, testClientSecret)

	got, err := c.Search(context.Background(), `ha"d\es`)
	if err != nil {
		t.Fatalf("search: %v", err)
	}

	want := []Game{
		{IGDBID: 113112, Title: "Hades", Year: 2020, Platforms: []string{"PC (Microsoft Windows)", "Nintendo Switch"},
			CoverURL: "https://images.igdb.com/igdb/image/upload/t_cover_big/co39vc.jpg"},
		{IGDBID: 7, Title: "Hades Nobody Knows"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("games = %+v\nwant    %+v", got, want)
	}
	// The title cannot end the string it is in and change the query.
	if query := fake.calls[0].body; !strings.Contains(query, `search "ha d es";`) {
		t.Errorf("query = %s", query)
	}
}

func TestTitleWithNothingToSearchFindsNothing(t *testing.T) {
	fake := &fakeIGDB{}
	c, _ := newIGDB(t, fake, testClientSecret)

	if got, err := c.Search(context.Background(), `"\"`); err != nil || len(got) != 0 {
		t.Errorf("search = %v, %v, want nothing", got, err)
	}
	if len(fake.calls) != 0 {
		t.Errorf("IGDB was asked: %+v", fake.calls)
	}
}

func TestDetailsBringMetadataAndCompletionEstimates(t *testing.T) {
	fake := &fakeIGDB{answers: map[string]string{
		"games": `[
			{"id":113112,"name":"Hades","summary":"Defy the god of the dead.","first_release_date":1600300800,
			 "cover":{"id":1,"image_id":"co39vc"},"genres":[{"id":12,"name":"RPG"}],"themes":[{"id":1,"name":"Action"}],
			 "platforms":[{"id":6,"name":"PC"}]},
			{"id":7,"name":"Obscure"}]`,
		"game_time_to_beats": `[{"id":1,"game_id":113112,"hastily":79200,"completely":342000,"count":12,"updated_at":1700000000}]`,
	}}
	c, _ := newIGDB(t, fake, testClientSecret)

	got, err := c.Details(context.Background(), []int64{113112, 7})
	if err != nil {
		t.Fatalf("details: %v", err)
	}

	updated := time.Unix(1700000000, 0).UTC()
	want := []Details{
		{
			Game: Game{IGDBID: 113112, Title: "Hades", Year: 2020, Platforms: []string{"PC"},
				CoverURL: "https://images.igdb.com/igdb/image/upload/t_cover_big/co39vc.jpg"},
			Description: "Defy the god of the dead.",
			Genres:      []string{"RPG"},
			Themes:      []string{"Action"},
			// Nothing for the mode without a time.
			CompletionEstimates: []CompletionEstimate{
				{Mode: Story, Duration: 22 * time.Hour, Submissions: 12, UpdatedAt: updated},
				{Mode: Complete, Duration: 95 * time.Hour, Submissions: 12, UpdatedAt: updated},
			},
		},
		{Game: Game{IGDBID: 7, Title: "Obscure"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("details = %+v\nwant      %+v", got, want)
	}
	for _, call := range fake.calls {
		if !strings.Contains(call.body, "(113112,7)") {
			t.Errorf("%s asked with %q, want both IDs", call.endpoint, call.body)
		}
	}
}

func TestDetailsSurviveAFailureOfTheEstimates(t *testing.T) {
	fake := &fakeIGDB{
		answers: map[string]string{"games": `[{"id":7,"name":"Ico","summary":"A boy with horns."}]`},
		failure: func(w http.ResponseWriter, r *http.Request) bool {
			if r.URL.Path != "/v4/game_time_to_beats" {
				return false
			}
			w.WriteHeader(http.StatusBadGateway)
			return true
		},
	}
	c, _ := newIGDB(t, fake, testClientSecret)

	got, err := c.Details(context.Background(), []int64{7})

	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("error = %v, want ErrUnavailable", err)
	}
	if want := []Details{{Game: Game{IGDBID: 7, Title: "Ico"}, Description: "A boy with horns."}}; !reflect.DeepEqual(got, want) {
		t.Errorf("details = %+v, want %+v", got, want)
	}
}

func TestExpiredTokenIsRenewed(t *testing.T) {
	fake := &fakeIGDB{answers: map[string]string{"games": `[{"id":7,"name":"Ico"}]`}}
	c, logged := newIGDB(t, fake, testClientSecret)

	for i, wantTokens := range []int{1, 1, 2} {
		fake.revoked = i == 2
		if got, err := c.Search(context.Background(), "ico"); err != nil || len(got) != 1 {
			t.Fatalf("search %d = %v, %v", i+1, got, err)
		}
		if fake.tokens != wantTokens {
			t.Errorf("%d tokens issued after search %d, want %d", fake.tokens, i+1, wantTokens)
		}
	}
	if logged.Len() != 0 {
		t.Errorf("a renewal was logged as a problem: %s", logged)
	}
}

func TestFailuresAreUnavailabilityAndShowNoCredentials(t *testing.T) {
	status := func(path string, code int) func(http.ResponseWriter, *http.Request) bool {
		return func(w http.ResponseWriter, r *http.Request) bool {
			if !strings.HasPrefix(r.URL.Path, path) {
				return false
			}
			w.WriteHeader(code)
			_, _ = io.WriteString(w, testClientSecret)
			return true
		}
	}
	for name, tc := range map[string]struct {
		secret  string
		answer  string
		failure func(http.ResponseWriter, *http.Request) bool
	}{
		"invalid credentials":     {secret: "wr0ng"},
		"token never accepted":    {failure: status("/v4/", http.StatusUnauthorized)},
		"IGDB down":               {failure: status("/v4/", http.StatusBadGateway)},
		"Twitch down":             {failure: status("/oauth2/", http.StatusServiceUnavailable)},
		"too many requests":       {failure: status("/v4/", http.StatusTooManyRequests)},
		"answer that is not JSON": {answer: "<html>"},
		"redirected": {failure: func(w http.ResponseWriter, r *http.Request) bool {
			http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
			return true
		}},
		"connection dropped": {failure: func(http.ResponseWriter, *http.Request) bool { panic(http.ErrAbortHandler) }},
		"timeout": {failure: func(http.ResponseWriter, *http.Request) bool {
			time.Sleep(300 * time.Millisecond)
			return false
		}},
	} {
		t.Run(name, func(t *testing.T) {
			secret := tc.secret
			if secret == "" {
				secret = testClientSecret
			}
			c, logged := newIGDB(t, &fakeIGDB{failure: tc.failure, answers: map[string]string{"games": tc.answer}}, secret)
			if name == "timeout" {
				c.timeout = 50 * time.Millisecond
			}

			_, searchErr := c.Search(context.Background(), "ico")
			_, detailsErr := c.Details(context.Background(), []int64{7})

			for _, err := range []error{searchErr, detailsErr} {
				if !errors.Is(err, ErrUnavailable) {
					t.Errorf("error = %v, want ErrUnavailable", err)
				}
			}
			if logged.Len() == 0 {
				t.Error("the reason was not logged")
			}
			shown := fmt.Sprint(searchErr, detailsErr, logged)
			for _, credential := range []string{testClientID, secret, testClientSecret, "t0ken"} {
				if strings.Contains(shown, credential) {
					t.Errorf("%q is shown in: %s", credential, shown)
				}
			}
		})
	}
}

func TestCanceledSearchIsNotUnavailability(t *testing.T) {
	c, logged := newIGDB(t, &fakeIGDB{}, testClientSecret)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := c.Search(ctx, "ico"); !errors.Is(err, context.Canceled) || errors.Is(err, ErrUnavailable) {
		t.Errorf("error = %v, want only the cancellation", err)
	}
	if logged.Len() != 0 {
		t.Errorf("stopping was logged as a problem: %s", logged)
	}
}

func TestRequestsStayWithinIGDBsLimit(t *testing.T) {
	fake := &fakeIGDB{answers: map[string]string{"games": `[]`}}
	c, _ := newIGDB(t, fake, testClientSecret)

	var searches sync.WaitGroup
	for range 6 {
		searches.Go(func() {
			if _, err := c.Search(context.Background(), "ico"); err != nil {
				t.Errorf("search: %v", err)
			}
		})
	}
	searches.Wait()

	if len(fake.calls) != 6 {
		t.Fatalf("%d requests, want 6", len(fake.calls))
	}
	for i := range len(fake.calls) - 4 {
		if d := fake.calls[i+4].at.Sub(fake.calls[i].at); d < time.Second {
			t.Errorf("5 requests in %v, the limit is 4 per second", d)
		}
	}
}
