package pending

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
	"github.com/JoaoVictorVM/ludy/backend/internal/wording"
)

// OfferReversal adds to m, the reply to an interaction, the button that undoes
// what the interaction saved, if it saved anything that can be undone.
//
// shortcut: at the deadline m loses its other buttons too, upgrade when a reply
// that saves something has buttons that must last.
func (a *Actions) OfferReversal(ctx context.Context, tx pgx.Tx, in diary.Interaction, m telegram.Message) (telegram.Message, error) {
	_, err := a.diary.PlanReversal(ctx, tx, in, in.UpdateID)
	if errors.Is(err, diary.ErrNoRecord) {
		return m, nil
	}
	if err != nil {
		return telegram.Message{}, err
	}
	id, err := a.store(ctx, tx, in, operationReversal, arguments{Undo: in.UpdateID}, "", a.reversalTTL)
	if err != nil {
		return telegram.Message{}, err
	}
	m.Buttons = append(m.Buttons, button("Desfazer", buttonUndo, id))
	return m, nil
}

func otherOpen() telegram.Message {
	return telegram.Message{Text: "O jogo já tem outra jogatina aberta, e desfazer isso abriria mais uma. Encerre ou abandone essa antes. Nada mudou."}
}

// undo run the reversal with the given ID, if it still can. When something
// depends on what it removes, it prepares a deletion instead and stays available.
func (a *Actions) undo(ctx context.Context, tx pgx.Tx, in diary.Interaction, id int64) (telegram.Message, error) {
	args, _, refusal, err := a.open(ctx, tx, in, id, operationReversal)
	if err != nil || refusal != "" {
		return telegram.Message{Text: refusal}, err
	}
	plan, err := a.plan(ctx, tx, in, args)
	if errors.Is(err, diary.ErrNoRecord) {
		return telegram.Message{Text: "Não há mais nada para desfazer. Nada mudou."}, finish(ctx, tx, id, statusConsumed)
	}
	if errors.Is(err, diary.ErrOpenPlaythrough) {
		return otherOpen(), nil // the button works again once that one is closed
	}
	if err != nil {
		return telegram.Message{}, err
	}
	if plan.Dependents {
		return a.prepareDeletion(ctx, tx, in, args, "Já há registros que dependem disso, então desfazer agora exclui também o que depende e precisa da sua aprovação.\n\n")
	}
	if err := a.run(ctx, tx, in, plan); err != nil {
		return telegram.Message{}, err
	}
	return telegram.Message{Text: wording.Undone(plan)}, finish(ctx, tx, id, statusConsumed)
}
