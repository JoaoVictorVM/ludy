package pending

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/JoaoVictorVM/ludy/backend/internal/diary"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
	"github.com/JoaoVictorVM/ludy/backend/internal/wording"
)

// PrepareMerge stores the merge of the entries t tells as a pending action and
// returns the message that asks to approve it, or that refuses it.
func (a *Actions) PrepareMerge(ctx context.Context, tx pgx.Tx, in diary.Interaction, t diary.MergeTarget) (telegram.Message, error) {
	return a.prepare(ctx, tx, in, operationMerge, arguments{Merge: t}, "")
}

func (a *Actions) proposeMerge(ctx context.Context, tx pgx.Tx, in diary.Interaction, t diary.MergeTarget) (p proposal, refusal string, err error) {
	m, err := a.diary.PlanMerge(ctx, tx, in, t)
	if errors.Is(err, diary.ErrNoRecord) {
		return proposal{}, "Uma das entradas dessa fusão não existe mais. Nada mudou.", nil
	}
	if errors.Is(err, diary.ErrOpenPlaythrough) {
		return proposal{}, "Não dá para fundir: o registro manual e o jogo da IGDB têm, cada um, uma jogatina aberta, e um jogo só pode ter uma. Encerre ou abandone uma delas antes. Nada mudou.", nil
	}
	if err != nil {
		return proposal{}, "", err
	}
	fingerprint, err := m.Fingerprint()
	return proposal{fingerprint: fingerprint, preview: wording.ToMerge(m), run: func() (string, error) {
		if err := a.diary.Merge(ctx, tx, in, m); err != nil {
			return "", err
		}
		// A registration in progress about either would count on what has changed.
		if err := endWorkflow(ctx, tx, in, m.Manual.ID); err != nil {
			return "", err
		}
		return wording.Merged(m), endWorkflow(ctx, tx, in, m.Into.ID)
	}}, "", err
}
