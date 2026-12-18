package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	// searchLimit bounds the games a search returns.
	searchLimit = 10
	// maxRows is the most IGDB returns at once.
	maxRows = 500
	// requestInterval is the pause after each request. IGDB allows 4 requests
	// per second.
	requestInterval = 250 * time.Millisecond
	// queryTimeout bounds a query, renewing the token included. The two of
	// Details leave time to store the result within the 8 seconds an update has to
	// finish when the bot stops.
	queryTimeout = 3 * time.Second
)

// IGDB is the real Catalog, the IGDB API v4. It makes one request at a time.
type IGDB struct {
	clientID     string
	clientSecret string
	tokenURL     string
	apiURL       string
	timeout      time.Duration
	client       *http.Client
	log          *slog.Logger

	// turn holds a value while a query is in progress, which then owns the
	// fields below.
	turn  chan struct{}
	token string
	// next is when the next request may be made.
	next time.Time
}

// NewIGDB returns the catalog for the credentials of a Twitch application. They
// are first used, and so checked, in the first query.
func NewIGDB(clientID, clientSecret string, log *slog.Logger) *IGDB {
	return &IGDB{
		clientID:     clientID,
		clientSecret: clientSecret,
		tokenURL:     "https://id.twitch.tv/oauth2/token",
		apiURL:       "https://api.igdb.com/v4",
		timeout:      queryTimeout,
		// A redirect could take the credentials to another server.
		client: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		log:    log,
		turn:   make(chan struct{}, 1),
	}
}

type named struct {
	Name string `json:"name"`
}

// igdbGame is a game as IGDB sends it, without the fields it has no value for.
type igdbGame struct {
	ID               int64  `json:"id"`
	Name             string `json:"name"`
	Summary          string `json:"summary"`
	FirstReleaseDate *int64 `json:"first_release_date"` // Unix time
	Cover            struct {
		ImageID string `json:"image_id"`
	} `json:"cover"`
	Genres    []named `json:"genres"`
	Themes    []named `json:"themes"`
	Platforms []named `json:"platforms"`
}

func (g igdbGame) game() Game {
	game := Game{IGDBID: g.ID, Title: g.Name, Platforms: names(g.Platforms)}
	if g.FirstReleaseDate != nil {
		game.Year = time.Unix(*g.FirstReleaseDate, 0).UTC().Year()
	}
	if g.Cover.ImageID != "" {
		game.CoverURL = "https://images.igdb.com/igdb/image/upload/t_cover_big/" + g.Cover.ImageID + ".jpg"
	}
	return game
}

// igdbTimes holds the completion times of a game, in seconds.
type igdbTimes struct {
	GameID     int64 `json:"game_id"`
	Hastily    int64 `json:"hastily"`
	Normally   int64 `json:"normally"`
	Completely int64 `json:"completely"`
	Count      int   `json:"count"`
	UpdatedAt  int64 `json:"updated_at"` // Unix time
}

func (t igdbTimes) estimates() []CompletionEstimate {
	var updated time.Time
	if t.UpdatedAt != 0 {
		updated = time.Unix(t.UpdatedAt, 0).UTC()
	}
	var times []CompletionEstimate
	for _, e := range []struct {
		mode    CompletionMode
		seconds int64
	}{{Story, t.Hastily}, {StoryAndExtras, t.Normally}, {Complete, t.Completely}} {
		if e.seconds > 0 {
			times = append(times, CompletionEstimate{
				Mode: e.mode, Duration: time.Duration(e.seconds) * time.Second, Submissions: t.Count, UpdatedAt: updated,
			})
		}
	}
	return times
}

// Search implements Catalog.
func (c *IGDB) Search(ctx context.Context, title string) ([]Game, error) {
	// IGDB documents no way to escape a quote inside a string.
	title = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || unicode.IsControl(r) {
			return ' '
		}
		return r
	}, title))
	if title == "" {
		return nil, nil
	}
	var found []igdbGame
	if err := c.query(ctx, "games", fmt.Sprintf(
		`search "%s"; fields name,first_release_date,cover.image_id,platforms.name; limit %d;`, title, searchLimit), &found); err != nil {
		return nil, err
	}
	games := make([]Game, len(found))
	for i, g := range found {
		games[i] = g.game()
	}
	return games, nil
}

// Details implements Catalog.
func (c *IGDB) Details(ctx context.Context, ids []int64) ([]Details, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	list := make([]string, len(ids))
	for i, id := range ids {
		list[i] = strconv.FormatInt(id, 10)
	}
	in := "(" + strings.Join(list, ",") + ")"

	var found []igdbGame
	if err := c.query(ctx, "games", fmt.Sprintf(
		"fields name,summary,first_release_date,cover.image_id,genres.name,themes.name,platforms.name; where id = %s; limit %d;", in, maxRows), &found); err != nil {
		return nil, err
	}
	details := make([]Details, len(found))
	for i, g := range found {
		details[i] = Details{Game: g.game(), Description: g.Summary, Genres: names(g.Genres), Themes: names(g.Themes)}
	}

	var times []igdbTimes
	if err := c.query(ctx, "game_time_to_beats", fmt.Sprintf(
		"fields game_id,hastily,normally,completely,count,updated_at; where game_id = %s; limit %d;", in, maxRows), &times); err != nil {
		return details, err
	}
	estimatesOf := map[int64][]CompletionEstimate{}
	for _, t := range times {
		estimatesOf[t.GameID] = t.estimates()
	}
	for i := range details {
		details[i].CompletionEstimates = estimatesOf[details[i].IGDBID]
	}
	return details, nil
}

// query asks an endpoint and decodes the answer into out. Any failure is
// unavailability to the caller, so the reason is logged here.
func (c *IGDB) query(ctx context.Context, endpoint, body string, out any) error {
	err := c.tryQuery(ctx, endpoint, body, out)
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil: // the caller gave up, not IGDB
		return ctx.Err()
	}
	c.log.Warn("IGDB unavailable", "endpoint", endpoint, "error", err)
	return fmt.Errorf("%w: %w", ErrUnavailable, err)
}

func (c *IGDB) tryQuery(ctx context.Context, endpoint, body string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	select {
	case c.turn <- struct{}{}:
		defer func() { <-c.turn }()
	case <-ctx.Done():
		return ctx.Err()
	}

	renewed := false
	for {
		if c.token == "" {
			if err := c.renewToken(ctx); err != nil {
				return err
			}
			renewed = true
		}
		err := c.request(ctx, endpoint, body, out)
		if !errors.Is(err, statusError(http.StatusUnauthorized)) {
			return err
		}
		c.token = "" // expired or revoked
		if renewed {
			return err
		}
	}
}

// renewToken obtains an application token from Twitch.
func (c *IGDB) renewToken(ctx context.Context) error {
	form := url.Values{"client_id": {c.clientID}, "client_secret": {c.clientSecret}, "grant_type": {"client_credentials"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var answer struct {
		AccessToken string `json:"access_token"`
	}
	err = c.send(req, &answer)
	var status statusError
	switch {
	case errors.As(err, &status) && (status == http.StatusBadRequest || status == http.StatusUnauthorized || status == http.StatusForbidden):
		return fmt.Errorf("get Twitch token: %w; check IGDB_CLIENT_ID and IGDB_CLIENT_SECRET", err)
	case err != nil:
		return fmt.Errorf("get Twitch token: %w", err)
	case answer.AccessToken == "":
		return errors.New("get Twitch token: none in the answer")
	}
	c.token = answer.AccessToken
	return nil
}

// request makes one request to IGDB, when its limit allows.
func (c *IGDB) request(ctx context.Context, endpoint, body string, out any) error {
	select {
	case <-time.After(time.Until(c.next)):
	case <-ctx.Done():
		return ctx.Err()
	}
	// Counted from the answer, so that the network cannot bring requests closer.
	defer func() { c.next = time.Now().Add(requestInterval) }()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiURL+"/"+endpoint, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Client-ID", c.clientID)
	req.Header.Set("Authorization", "Bearer "+c.token)
	return c.send(req, out)
}

// statusError is an HTTP status other than 200.
type statusError int

func (e statusError) Error() string { return fmt.Sprintf("HTTP status %d", int(e)) }

// send makes a request and decodes the JSON answered. Its errors leave the
// answer out, because it could repeat the credentials.
func (c *IGDB) send(req *http.Request, out any) error {
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return statusError(resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode answer: %w", err)
	}
	return nil
}

func names(list []named) []string {
	var names []string
	for _, n := range list {
		names = append(names, n.Name)
	}
	return names
}
