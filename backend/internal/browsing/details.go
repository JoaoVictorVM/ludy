package browsing

import (
	"fmt"
	"strings"

	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
	"github.com/JoaoVictorVM/ludy/backend/internal/wording"
)

// describe tells all that is known about g, leaving out what there is none of.
func describe(g diary.GameDetails) string {
	about := wording.Game(g.Game)
	if len(g.Genres) > 0 {
		about += "\nGêneros: " + strings.Join(g.Genres, ", ")
	}
	sections := []string{about}
	if g.Description != "" {
		sections = append(sections, g.Description)
	}
	add := func(title string, lines []string) {
		if len(lines) > 0 {
			sections = append(sections, title+"\n- "+strings.Join(lines, "\n- "))
		}
	}

	var accesses, wishes, intentions, notes []string
	for _, a := range g.Accesses {
		line := wording.Access(a.Access)
		if !a.Active {
			line += ", encerrado " + wording.Day(a.EndedOn)
		}
		accesses = append(accesses, line)
	}
	add("Acessos:", accesses)
	for _, w := range g.Wishes {
		status := map[diary.RecordStatus]string{
			diary.RecordActive: "ativo", diary.RecordResolved: "resolvido", diary.RecordCanceled: "cancelado",
		}[w.Status]
		wishes = append(wishes, status+wording.WishDetails(w.Wish))
	}
	add("Desejos de compra:", wishes)
	for _, p := range g.PlayLater {
		intentions = append(intentions, map[diary.RecordStatus]string{
			diary.RecordActive: "ativa", diary.RecordResolved: "resolvida", diary.RecordCanceled: "cancelada",
		}[p.Status])
	}
	add("Intenções de jogar:", intentions)

	numbers := map[int64]int{} // of the playthroughs, by ID
	for i, p := range g.Playthroughs {
		numbers[p.ID] = i + 1
		title := fmt.Sprintf("Jogatina %d. %s", i+1, wording.Playthrough(p.Playthrough))
		if lines := describePlaythrough(p); len(lines) > 0 {
			add(title, lines)
		} else {
			sections = append(sections, title)
		}
	}
	for _, n := range g.Notes {
		line := wording.Day(n.WrittenOn)
		if n.PlaythroughID != 0 {
			line += fmt.Sprintf(", jogatina %d", numbers[n.PlaythroughID])
		}
		notes = append(notes, line+": "+n.Text)
	}
	add("Anotações:", notes)
	return strings.Join(sections, "\n\n")
}

func describePlaythrough(p diary.PlaythroughRecord) []string {
	var lines []string
	for _, e := range p.Events {
		lines = append(lines, wording.Event(e))
	}
	for _, t := range p.Totals {
		lines = append(lines, wording.Total(t))
	}
	for _, t := range p.Sessions {
		lines = append(lines, wording.Session(t))
	}
	if p.Playtime.Duration > 0 {
		lines = append(lines, "tempo: "+wording.Playtime(p.Playtime))
	}
	if last := len(p.Ratings) - 1; last >= 0 {
		line := "nota: " + wording.Rating(p.Ratings[last])
		if last > 0 {
			var earlier []string
			for _, r := range p.Ratings[:last] {
				earlier = append(earlier, wording.Rating(r))
			}
			line += " (antes: " + strings.Join(earlier, "; ") + ")"
		}
		lines = append(lines, line)
	}
	return lines
}
