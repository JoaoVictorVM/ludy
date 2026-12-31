//go:build integration

package app_test

import (
	"strings"
	"testing"

	"github.com/JoaoVictorVM/ludy/backend/internal/app/apptest"
)

func TestStatisticsTellWhatIsKnownAndWhatIsMissing(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()
	do := func(title, button string, answers ...string) {
		t.Helper()
		answered(t, bot, id, title, button, answers...)
	}
	do("Celeste", "Comprei", "Salvar assim")
	do("Celeste", "Comecei", "Hoje")
	do("Celeste", "Concluí", "Hoje")
	do("Celeste", "Concluí", "Não sei") // the same playthrough, counted once
	do("Celeste", "Total de horas", "10h", "Ontem")
	do("Celeste", "Joguei", "1h", "Hoje")
	do("Celeste", "Joguei", "5h", "12/12/2026") // contained in the total
	do("Celeste", "Dar nota", "2")
	do("Celeste", "Dar nota", "9") // replaces the other
	do("Hades", "Comprei", "Salvar assim")
	do("Hades", "Quero jogar")
	do("Doom", "Tenho por assinatura", "Salvar assim")
	do("Doom", "Quero comprar", "Salvar assim")
	do("Doom", "Comecei", "Hoje")
	do("Doom", "Pausei", "Salvar assim")
	do("Doom", "Joguei", "2h30", "Hoje")
	do("Doom", "Dar nota", "7,5")
	do("Manual", "Concluí", "31/12/2025")
	do("Manual", "Concluí", "Hoje") // again, but it counts in the first year
	do("Outro", "Comecei", "Não sei")
	do("Outro", "Abandonei", "Salvar assim")
	do("Outro", "Concluí", "Não sei")
	do("Outro", "Joguei", "30min", "Hoje")
	do("Quinto", "Comecei", "Hoje")

	want := `Suas estatísticas

Biblioteca: 6 jogos
- na coleção: 2
- com desejo de compra: 1
- com intenção de jogar: 1
- sem nenhum acesso registrado: 3

Jogatinas: 5
- em andamento: 2
- pausadas: 1
- abandonadas: 1
- encerradas: 1
- jogos sem jogatina: 1

Jogatinas com marco de conclusão: 3
- em 2026: 1
- em 2025: 1
- em data desconhecida: 1
- sem esse marco: 2

Tempo jogado
- com total declarado: 11h, em 1 jogatina
- parcial, sem total declarado: pelo menos 3h, em 2 jogatinas
- sem tempo registrado: 2 jogatinas

Notas: 2
- média: 8,25
- sem nota: 3 jogatinas`
	if got := say(t, bot, id(), "/estatisticas").Text; got != want {
		t.Errorf("statistics:\n%s\n\nwant:\n%s", got, want)
	}
}

func TestStatisticsOfAnEmptyDiary(t *testing.T) {
	bot := apptest.Start(t)

	wantText(t, say(t, bot, 1, "/estatisticas"), "ainda está vazio", "/registrar")
}

func TestStatisticsDoNotShowMissingDataAsZero(t *testing.T) {
	bot := apptest.Start(t)
	id := updateIDs()

	answered(t, bot, id, "Hades", "Quero jogar")
	wantText(t, say(t, bot, id(), "/estatisticas"), "Biblioteca: 1 jogo\n", "Jogatinas: nenhuma registrada")

	answered(t, bot, id, "Hades", "Comecei", "Hoje")
	m := say(t, bot, id(), "/estatisticas")
	wantText(t, m, "marco de conclusão: nenhuma", "sem tempo registrado: 1 jogatina", "Notas: nenhuma", "sem nota: 1 jogatina")
	for _, wrong := range []string{"média", "0min", "total declarado"} {
		if strings.Contains(m.Text, wrong) {
			t.Errorf("statistics %q have %q without any data for it", m.Text, wrong)
		}
	}
}
