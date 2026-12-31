package browsing

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
	"github.com/JoaoVictorVM/ludy/backend/internal/wording"
)

// Statistics shows the numbers of the diary.
func (b *Browser) Statistics(ctx context.Context, tx pgx.Tx, in diary.Interaction) (telegram.Message, error) {
	s, err := b.diary.Statistics(ctx, tx, in)
	if err != nil {
		return telegram.Message{}, err
	}
	return telegram.Message{Text: describeStatistics(s)}, nil
}

// describeStatistics tells s, with how many items lack each data. What nothing is
// known about is told as absent, never as zero.
func describeStatistics(s diary.Statistics) string {
	if s.Games[diary.Everything] == 0 {
		return "Seu diário ainda está vazio. Envie /registrar para anotar o primeiro jogo."
	}
	var text strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&text, "\n"+format, args...) }

	text.WriteString("Suas estatísticas\n")
	line("Biblioteca: %s", counted(s.Games[diary.Everything], "jogo"))
	line("- na coleção: %d", s.Games[diary.InCollection])
	line("- com desejo de compra: %d", s.Games[diary.Wished])
	line("- com intenção de jogar: %d", s.Games[diary.ToPlay])
	line("- sem nenhum acesso registrado: %d", s.Games[diary.WithoutAccess])

	if s.Playthroughs == 0 {
		line("\nJogatinas: nenhuma registrada")
		return text.String()
	}
	line("\nJogatinas: %d", s.Playthroughs)
	line("- em andamento: %d", s.ByStatus[diary.StatusPlaying])
	line("- pausadas: %d", s.ByStatus[diary.StatusPaused])
	line("- abandonadas: %d", s.ByStatus[diary.StatusAbandoned])
	line("- encerradas: %d", s.ByStatus[diary.StatusFinished])
	line("- jogos sem jogatina: %d", s.Games[diary.WithoutPlaythrough])

	completed := 0
	for _, y := range s.Completed {
		completed += y.Playthroughs
	}
	line("\nJogatinas com marco de conclusão: %s", orNone(completed))
	for _, y := range s.Completed {
		if y.Year == 0 {
			line("- em data desconhecida: %d", y.Playthroughs)
		} else {
			line("- em %d: %d", y.Year, y.Playthroughs)
		}
	}
	line("- sem esse marco: %d", s.Playthroughs-completed)

	line("\nTempo jogado")
	if t := s.Declared; t.Playthroughs > 0 {
		line("- com total declarado: %s, em %s", wording.Duration(t.Duration), counted(t.Playthroughs, "jogatina"))
	}
	if t := s.Partial; t.Playthroughs > 0 {
		line("- parcial, sem total declarado: pelo menos %s, em %s", wording.Duration(t.Duration), counted(t.Playthroughs, "jogatina"))
	}
	line("- sem tempo registrado: %s", counted(s.Playthroughs-s.Declared.Playthroughs-s.Partial.Playthroughs, "jogatina"))

	line("\nNotas: %s", orNone(s.Rated))
	if s.Rated > 0 {
		line("- média: %s", wording.Rating(math.Round(s.AverageRating*100)/100))
	}
	line("- sem nota: %s", counted(s.Playthroughs-s.Rated, "jogatina"))
	return text.String()
}

// counted shows n of what noun names, whose plural only takes an s.
func counted(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}

// orNone shows how many of a feminine noun there are.
func orNone(n int) string {
	if n == 0 {
		return "nenhuma"
	}
	return fmt.Sprint(n)
}
