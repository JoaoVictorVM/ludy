package wording

import (
	"fmt"
	"strings"

	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
)

// Summary tells the user what was saved, from the operations recorded.
func Summary(done []diary.Operation) string {
	var text strings.Builder
	text.WriteString("Salvo:")
	for _, op := range done {
		if what := operation(op); what != "" {
			text.WriteString("\n- " + op.GameTitle + ": " + what)
		}
	}
	return text.String()
}

// operation describes op, or returns "" when it is not something to tell.
func operation(op diary.Operation) string {
	switch op.Kind {
	case diary.ManualGameCreated:
		return "registrado manualmente, só com o título"
	case diary.LibraryEntryLinked:
		return fmt.Sprintf("vinculado à IGDB (antes: registro manual “%s”)", op.LinkedFrom)
	case diary.LibraryEntryCreated:
		return "adicionado à biblioteca"
	case diary.PlayLaterCreated:
		return "intenção de jogar"
	case diary.PlayLaterResolved:
		return "intenção de jogar resolvida"
	case diary.PlayLaterCanceled:
		return "intenção de jogar cancelada"
	case diary.AccessEnded:
		return Access(op.Access) + " encerrado"
	case diary.AccessCreated:
		return Access(op.Access)
	case diary.WishCreated:
		return Wish(op.Wish)
	case diary.WishResolved:
		return "desejo de compra resolvido" + WishDetails(op.Wish)
	case diary.WishCanceled:
		return "desejo de compra cancelado" + WishDetails(op.Wish)
	case diary.PlaythroughEventCreated:
		return Event(op.Event)
	case diary.PlaySessionCreated:
		return Session(op.Time)
	case diary.PlaytimeTotalCreated:
		return Total(op.Time)
	case diary.RatingCreated:
		return rating(op.Rating)
	case diary.NoteCreated:
		// Its text may be too long to repeat.
		if op.Note.PlaythroughID != 0 {
			return "anotação sobre a jogatina"
		}
		return "anotação sobre o jogo"
	case diary.PlaythroughCreated:
		if op.Status == diary.StatusFinished { // else the event that began it tells
			return "jogatina encerrada criada, com datas desconhecidas"
		}
	case diary.CatalogGameCreated:
		// Caching the catalog's data is not something the user registered.
	}
	return ""
}

// rating describes r and the one it replaced, if any.
func rating(r diary.Rating) string {
	var previous string
	if r.Previous != nil {
		previous = "antes: " + Rating(*r.Previous)
	}
	return "nota " + Rating(r.Value) + inParentheses(previous)
}
