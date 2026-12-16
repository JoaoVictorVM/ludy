// Package setup implements the assistant that writes the installation's .env
// file from the answers typed by the installer.
package setup

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/JoaoVictorVM/ludy/backend/internal/config"
	"github.com/JoaoVictorVM/ludy/backend/internal/telegram"
)

// settle is how long the assistant keeps listening after the first message, so
// that messages already waiting from other accounts are offered together.
const settle = time.Second

// Config holds what the assistant works with.
type Config struct {
	In  io.Reader
	Out io.Writer
	// EnvFile is the file to create. It is never overwritten.
	EnvFile string
	// TelegramURL is the address of the Telegram Bot API.
	TelegramURL string
	// ConnectTimeout bounds how long an unreachable Telegram is retried.
	ConnectTimeout time.Duration
	// MessageTimeout bounds each wait for a message to the bot.
	MessageTimeout time.Duration
}

type assistant struct {
	Config
	in *bufio.Reader
}

type account struct {
	id       int64
	username string
	name     string
}

// Run asks for the bot token and the authorized account and creates the .env
// file. Nothing is written unless every question is answered. Neither the text
// shown nor the error contains secrets.
func Run(ctx context.Context, cfg Config) error {
	if _, err := os.Lstat(cfg.EnvFile); err == nil {
		return fmt.Errorf("o arquivo %s já existe e não foi alterado; para configurar de novo, mova-o antes para outro lugar", cfg.EnvFile)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	a := &assistant{Config: cfg, in: bufio.NewReader(cfg.In)}
	token, bot, err := a.askToken(ctx)
	if err != nil {
		return err
	}
	authorized, err := a.findAccount(ctx, bot)
	if err != nil {
		return err
	}
	if err := writeEnv(cfg.EnvFile, token, authorized.id); err != nil {
		return fmt.Errorf("gravar %s: %w", cfg.EnvFile, err)
	}
	a.say("\nConfiguração gravada em %s. Antes de iniciar o bot, preencha POSTGRES_PASSWORD nesse arquivo.", cfg.EnvFile)
	return nil
}

// askToken asks for the bot token until Telegram accepts one.
func (a *assistant) askToken(ctx context.Context) (string, *telegram.BotAPI, error) {
	a.say("Crie um bot no Telegram com o @BotFather e copie o token que ele mostrar.")
	for {
		token, err := a.ask(ctx, "Token do bot (não aparece enquanto você digita): ", true)
		if err != nil {
			return "", nil, err
		}
		if !config.ValidTelegramToken(token) {
			a.say("Isso não parece um token. Copie de novo do @BotFather.")
			continue
		}
		connectCtx, cancel := context.WithTimeout(ctx, a.ConnectTimeout)
		// Failures are explained here, not logged among the questions.
		bot, err := telegram.NewBotAPIAt(connectCtx, a.TelegramURL, token, slog.New(slog.DiscardHandler))
		cancel()
		switch {
		case err == nil:
			a.say("Bot encontrado: @%s", bot.Username())
			return token, bot, nil
		case ctx.Err() != nil:
			return "", nil, ctx.Err()
		case errors.Is(err, telegram.ErrRejected):
			a.say("O Telegram recusou esse token. Copie de novo do @BotFather.")
		default:
			a.say("Não consegui falar com o Telegram. Verifique sua conexão e tente de novo.")
		}
	}
}

// findAccount discovers the installer's account from a message sent to the bot.
func (a *assistant) findAccount(ctx context.Context, bot *telegram.BotAPI) (account, error) {
	for {
		a.say("\nAgora envie qualquer mensagem para @%s pelo Telegram, com a conta que vai usar o Ludy. Aguardando...", bot.Username())
		found, err := a.waitSenders(ctx, bot)
		if err != nil {
			return account{}, err
		}

		switch len(found) {
		case 0:
			a.say("Nenhuma mensagem chegou a tempo. Confira sua conexão, se a conversa é com @%s, se a mensagem foi enviada e se o bot não está rodando em outro lugar.", bot.Username())
			again, err := a.confirm(ctx, "Tentar de novo?")
			if err != nil {
				return account{}, err
			}
			if !again {
				return account{}, errors.New("configuração interrompida; nada foi gravado")
			}
		case 1:
			a.say("Mensagem recebida de: %s", found[0])
			mine, err := a.confirm(ctx, "Essa conta é sua?")
			if err != nil {
				return account{}, err
			}
			if mine {
				return found[0], nil
			}
		default:
			a.say("Chegaram mensagens de mais de uma conta:")
			for i, sender := range found {
				a.say("  %d. %s", i+1, sender)
			}
			n, err := a.choose(ctx, len(found))
			if err != nil {
				return account{}, err
			}
			if n > 0 {
				return found[n-1], nil
			}
		}
	}
}

// waitSenders returns the accounts that wrote to the bot in private, or none if
// no message arrives in time.
func (a *assistant) waitSenders(ctx context.Context, bot *telegram.BotAPI) ([]account, error) {
	waitCtx, stop := context.WithTimeout(ctx, a.MessageTimeout)
	defer stop()
	var found []account
	// Run only ends with waitCtx, so its error says nothing else.
	_ = bot.Run(waitCtx, func(_ context.Context, u telegram.Update) error {
		if !u.Private || slices.ContainsFunc(found, func(s account) bool { return s.id == u.SenderID }) {
			return nil
		}
		if len(found) == 0 {
			time.AfterFunc(settle, stop)
		}
		found = append(found, account{id: u.SenderID, username: u.SenderUsername, name: u.SenderName})
		return nil
	})
	return found, ctx.Err()
}

// String puts the username first and quotes the name, which is free text: it can
// neither pass for a username nor send control characters to the terminal.
func (a account) String() string {
	username := "sem @usuário"
	if a.username != "" {
		username = "@" + a.username
	}
	return fmt.Sprintf("%s, nome %q, ID %d", username, a.name, a.id)
}

// confirm asks a yes or no question until it is answered.
func (a *assistant) confirm(ctx context.Context, question string) (bool, error) {
	for {
		answer, err := a.ask(ctx, question+" (s/n) ", false)
		if err != nil {
			return false, err
		}
		switch strings.ToLower(answer) {
		case "s", "sim":
			return true, nil
		case "n", "não", "nao":
			return false, nil
		}
	}
}

// choose asks for a number from 1 to n, or 0 for none of the options.
func (a *assistant) choose(ctx context.Context, n int) (int, error) {
	for {
		answer, err := a.ask(ctx, fmt.Sprintf("Qual é a sua? (1 a %d, ou 0 se nenhuma) ", n), false)
		if err != nil {
			return 0, err
		}
		if choice, err := strconv.Atoi(answer); err == nil && choice >= 0 && choice <= n {
			return choice, nil
		}
	}
}

func (a *assistant) say(format string, args ...any) {
	_, _ = fmt.Fprintf(a.Out, format+"\n", args...)
}

// ask shows prompt and returns the line typed. On a terminal, a secret is not
// echoed. Reading cannot be interrupted, so when ctx is canceled the read is
// left behind.
func (a *assistant) ask(ctx context.Context, prompt string, secret bool) (string, error) {
	_, _ = fmt.Fprint(a.Out, prompt)
	read := func() (string, error) { return a.in.ReadString('\n') }
	if f, ok := a.In.(*os.File); ok && secret && term.IsTerminal(int(f.Fd())) {
		fd := int(f.Fd())
		state, err := term.GetState(fd)
		if err != nil {
			return "", err
		}
		// Also brings the echo back when the read is left behind.
		defer func() {
			_ = term.Restore(fd, state)
			a.say("")
		}()
		read = func() (string, error) {
			line, err := term.ReadPassword(fd)
			return string(line), err
		}
	}

	type result struct {
		line string
		err  error
	}
	done := make(chan result, 1)
	go func() {
		line, err := read()
		done <- result{line, err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-done:
		line := strings.TrimSpace(r.line)
		if errors.Is(r.err, io.EOF) && line != "" {
			return line, nil // last line without a line break
		}
		if r.err != nil {
			return "", fmt.Errorf("configuração interrompida, nada foi gravado: %w", r.err)
		}
		return line, nil
	}
}
