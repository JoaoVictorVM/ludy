package wording

import (
	"fmt"
	"strings"

	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
)

// maxExcerpt bounds how much of a note stands for it, in characters.
const maxExcerpt = 60

// recordNames are the singular and the plural of each kind of record.
var recordNames = map[diary.RecordKind][2]string{
	diary.RecordEntry:       {"entrada da biblioteca", "entradas da biblioteca"},
	diary.RecordManualGame:  {"registro manual", "registros manuais"},
	diary.RecordAccess:      {"acesso", "acessos"},
	diary.RecordWish:        {"desejo de compra", "desejos de compra"},
	diary.RecordPlayLater:   {"intenção de jogar", "intenções de jogar"},
	diary.RecordPlaythrough: {"jogatina", "jogatinas"},
	diary.RecordEvent:       {"acontecimento", "acontecimentos"},
	diary.RecordTotal:       {"total declarado", "totais declarados"},
	diary.RecordSession:     {"sessão", "sessões"},
	diary.RecordRating:      {"nota", "notas"},
	diary.RecordNote:        {"anotação", "anotações"},
}

// AccessStatus tells whether a is active or when it was ended.
func AccessStatus(a diary.AccessRecord) string {
	if a.Active {
		return "ativo"
	}
	return "encerrado " + Day(a.EndedOn)
}

// WishStatus describes the state of a wish.
func WishStatus(s diary.RecordStatus) string {
	return map[diary.RecordStatus]string{
		diary.RecordActive: "ativo", diary.RecordResolved: "resolvido", diary.RecordCanceled: "cancelado",
	}[s]
}

// PlayLaterStatus describes the state of an intention to play.
func PlayLaterStatus(s diary.RecordStatus) string {
	return map[diary.RecordStatus]string{
		diary.RecordActive: "ativa", diary.RecordResolved: "resolvida", diary.RecordCanceled: "cancelada",
	}[s]
}

// Record tells r from the others of its game.
func Record(r diary.Record) string {
	playthrough := fmt.Sprintf("jogatina %d", r.PlaythroughNumber)
	var text string
	switch r.Kind {
	case diary.RecordEntry:
		return recordNames[r.Kind][0]
	case diary.RecordManualGame:
		return "registro manual do jogo"
	case diary.RecordAccess:
		return Access(r.Access.Access) + ", " + AccessStatus(r.Access)
	case diary.RecordWish:
		return Wish(r.Wish.Wish) + ", " + WishStatus(r.Wish.Status)
	case diary.RecordPlayLater:
		return "intenção de jogar, " + PlayLaterStatus(r.PlayLater.Status)
	case diary.RecordPlaythrough:
		return playthrough + inParentheses(Status(r.Playthrough.Status)+" "+Day(r.Playthrough.ChangedOn))
	case diary.RecordEvent:
		text = Event(r.Event)
	case diary.RecordTotal:
		text = Total(r.Time)
	case diary.RecordSession:
		text = Session(r.Time)
	case diary.RecordRating:
		text = "nota " + Rating(r.Rating)
	case diary.RecordNote:
		text = "anotação " + Day(r.Note.WrittenOn)
	}
	if r.PlaythroughID != 0 {
		text += ", " + playthrough
	}
	if r.Kind == diary.RecordNote {
		text += ": " + excerpt(r.Note.Text)
	}
	return text
}

// excerpt returns the start of text, in a single line.
func excerpt(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if short := []rune(text); len(short) > maxExcerpt {
		return string(short[:maxExcerpt]) + "…"
	}
	return text
}

// ToDelete asks to approve d, telling everything it removes.
func ToDelete(d diary.Deletion) string {
	var text strings.Builder
	fmt.Fprintf(&text, "Excluir %s, de %s?\n\nSerá removido, sem volta:", Record(d.Records[0]), GameName(d.Game))
	for _, group := range byKind(d.Records) {
		text.WriteString("\n\n" + countOf(group))
		for _, r := range group {
			text.WriteString("\n- " + Record(r))
		}
	}
	return text.String() + restored(d)
}

// restored tells what d takes back to an earlier state, if anything.
func restored(d diary.Deletion) string {
	if len(d.Restored) == 0 {
		return ""
	}
	text := "\n\nDe volta ao estado anterior:"
	for _, r := range d.Restored {
		text += "\n- " + Record(r)
	}
	return text
}

// Deleted tells what d removed.
func Deleted(d diary.Deletion) string {
	return "Excluído de " + GameName(d.Game) + ": " + counts(d.Records) + "." + restored(d)
}

// Undone tells what d, which undid an interaction, changed.
func Undone(d diary.Deletion) string {
	text := "Desfeito em " + GameName(d.Game) + "."
	if len(d.Records) > 0 {
		text += " Removido: " + counts(d.Records) + "."
	}
	return text + restored(d)
}

// counts tells how many records of each kind there are.
func counts(records []diary.Record) string {
	var all []string
	for _, group := range byKind(records) {
		all = append(all, countOf(group))
	}
	return strings.Join(all, ", ")
}

// byKind groups records, keeping the order in which the kinds first appear.
func byKind(records []diary.Record) [][]diary.Record {
	var groups [][]diary.Record
	index := map[diary.RecordKind]int{}
	for _, r := range records {
		i, ok := index[r.Kind]
		if !ok {
			i = len(groups)
			index[r.Kind] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], r)
	}
	return groups
}

// countOf counts records of the same kind.
func countOf(records []diary.Record) string {
	names := recordNames[records[0].Kind]
	if len(records) == 1 {
		return "1 " + names[0]
	}
	return fmt.Sprintf("%d %s", len(records), names[1])
}
