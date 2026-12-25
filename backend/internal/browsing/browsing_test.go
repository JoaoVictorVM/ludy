package browsing

import (
	"context"
	"strings"
	"testing"

	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
)

func TestButtonDataFitsInTelegramsLimit(t *testing.T) {
	genre := genreKey("Um gênero com um nome bem comprido mesmo")
	for _, filter := range []diary.Filter{diary.OfGenre, diary.NotStarted} {
		l := list{page: 999, filter: filter, genre: genre}
		for _, data := range []string{l.data(actionEndAccess, 99999999, 99999999), l.data(actionDelete, 99999999, 999)} {
			if len(data) > 64 {
				t.Errorf("%q has %d bytes, more than 64", data, len(data))
			}
		}
	}
}

func TestInvalidButtonsAreRefused(t *testing.T) {
	for _, data := range []string{"", "jogos:", "jogos:list", "jogos:list:x:collection", "jogos:list:1:finished?", "jogos:game::1:genre:RPG", "jogos:other:1:genre"} {
		// The diary is not needed to refuse them.
		m, err := New(nil).Tap(context.Background(), nil, diary.Interaction{}, data)
		if err != nil || !strings.Contains(m.Text, "não valem mais") {
			t.Errorf("tap on %q: %q, %v, want it refused", data, m.Text, err)
		}
	}
}

func TestGenreKeyDoesNotCutACharacter(t *testing.T) {
	if got, want := genreKey("aaaaaaaaaaaaaaaaaaaé"), "aaaaaaaaaaaaaaaaaaa"; got != want {
		t.Errorf("genreKey = %q, want %q", got, want)
	}
}
