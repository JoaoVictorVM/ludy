// Package setup implements the assistant that writes the installation's .env
// file from the answers typed by the installer.
package setup

import (
	"bufio"
	"context"
	"crypto/rand"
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
	// EnvFile is the file to create or update.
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
	in  *bufio.Reader
	env *envFile
}

type account struct {
	id       int64
	username string
	name     string
}

// status is a line of the final summary.
type status struct {
	setting string
	valid   bool
	detail  string
}

// Run asks for the settings of the installation and writes the .env file. Values
// already there are only replaced when the installer says so, and nothing is
// written before the last question. Neither the text shown nor the error
// contains secrets.
func Run(ctx context.Context, cfg Config) error {
	env, exists, err := readEnv(cfg.EnvFile)
	if err != nil {
		return fmt.Errorf("ler %s: %w", cfg.EnvFile, err)
	}
	if env.unreadable(passwordKey) {
		// Generating another one would lock the bot out of the database.
		return fmt.Errorf("não consegui ler %s em %s, e nada foi alterado; escreva a senha numa linha própria, como %s=senha", passwordKey, cfg.EnvFile, passwordKey)
	}
	a := &assistant{Config: cfg, in: bufio.NewReader(cfg.In), env: env}
	if exists {
		a.say("Já existe uma configuração em %s. Nada será trocado sem a sua confirmação.", cfg.EnvFile)
	}

	bot, tokenStatus, err := a.configureToken(ctx)
	if err != nil {
		return err
	}
	accountStatus, err := a.configureAccount(ctx, bot)
	if err != nil {
		return err
	}
	timezoneStatus, err := a.configureTimezone(ctx)
	if err != nil {
		return err
	}
	passwordStatus := a.configurePassword()

	if err := env.write(cfg.EnvFile); err != nil {
		return fmt.Errorf("gravar %s: %w", cfg.EnvFile, err)
	}
	a.summarize(tokenStatus, accountStatus, timezoneStatus, passwordStatus)
	return nil
}

func (a *assistant) summarize(settings ...status) {
	a.say("\nConfiguração gravada em %s:", a.EnvFile)
	ready := true
	for _, s := range settings {
		state := "válido"
		if !s.valid {
			state, ready = "pendente", false
		}
		a.say("  [%s] %s: %s", state, s.setting, s.detail)
	}
	if ready {
		a.say("\nTudo pronto. Para iniciar o bot: docker compose up --build -d")
	} else {
		a.say("\nResolva o que está pendente e rode este assistente de novo.")
	}
}

// keep tells what is configured for a setting and asks whether to keep it.
func (a *assistant) keep(ctx context.Context, setting, shown string) (bool, error) {
	a.say("\n%s: %s.", setting, shown)
	return a.confirm(ctx, "Manter?")
}

// configureToken settles the bot token and connects to its bot. The bot is nil when
// the configured token is kept but Telegram cannot be reached.
func (a *assistant) configureToken(ctx context.Context) (*telegram.BotAPI, status, error) {
	found := func(bot *telegram.BotAPI) status { return status{"Bot", true, "@" + bot.Username()} }

	if token := a.env.get(tokenKey); config.ValidTelegramToken(token) {
		keep, err := a.keep(ctx, "Token do bot", "já configurado")
		if err != nil {
			return nil, status{}, err
		}
		if keep {
			bot, err := a.connect(ctx, token)
			switch {
			case err == nil:
				return bot, found(bot), nil
			case ctx.Err() != nil:
				return nil, status{}, ctx.Err()
			case !errors.Is(err, telegram.ErrRejected):
				return nil, status{"Bot", false, "não consegui falar com o Telegram para verificar o token; confira sua conexão"}, nil
			}
		}
	} else if token != "" {
		a.say("O token configurado não é válido.")
	}

	a.say("\nCrie um bot no Telegram com o @BotFather e copie o token que ele mostrar.")
	for {
		token, err := a.ask(ctx, "Token do bot (não aparece enquanto você digita): ", true)
		if err != nil {
			return nil, status{}, err
		}
		if !config.ValidTelegramToken(token) {
			a.say("Isso não parece um token. Copie de novo do @BotFather.")
			continue
		}
		bot, err := a.connect(ctx, token)
		if err == nil {
			a.env.set(tokenKey, token)
			return bot, found(bot), nil
		}
		if ctx.Err() != nil {
			return nil, status{}, ctx.Err()
		}
	}
}

// connect checks token with Telegram and tells the result.
func (a *assistant) connect(ctx context.Context, token string) (*telegram.BotAPI, error) {
	ctx, cancel := context.WithTimeout(ctx, a.ConnectTimeout)
	defer cancel()
	// Failures are explained here, not logged among the questions.
	bot, err := telegram.NewBotAPIAt(ctx, a.TelegramURL, token, slog.New(slog.DiscardHandler))
	switch {
	case err == nil:
		a.say("Bot encontrado: @%s", bot.Username())
	case errors.Is(err, telegram.ErrRejected):
		a.say("O Telegram recusou esse token. Copie de novo do @BotFather.")
	case !errors.Is(err, context.Canceled):
		a.say("Não consegui falar com o Telegram. Verifique sua conexão e tente de novo.")
	}
	return bot, err
}

// configureAccount settles the authorized account. Without a new one, what was
// configured stays.
func (a *assistant) configureAccount(ctx context.Context, bot *telegram.BotAPI) (status, error) {
	const setting = "Conta autorizada"
	configured := a.env.get(accountKey)
	id, valid := config.ParseTelegramID(configured)
	if valid {
		keep, err := a.keep(ctx, setting, fmt.Sprintf("ID %d", id))
		if err != nil {
			return status{}, err
		}
		if keep {
			return status{setting, true, fmt.Sprintf("ID %d", id)}, nil
		}
	} else if configured != "" {
		a.say("\nA conta configurada não é válida.")
	}

	if bot == nil {
		a.say("Sem falar com o Telegram não dá para descobrir a conta agora.")
	} else {
		found, err := a.findAccount(ctx, bot)
		if err != nil {
			return status{}, err
		}
		if found != nil {
			a.env.set(accountKey, strconv.FormatInt(found.id, 10))
			return status{setting, true, found.String()}, nil
		}
	}
	if valid {
		return status{setting, true, fmt.Sprintf("ID %d (mantida)", id)}, nil
	}
	return status{setting, false, "ainda não descoberta"}, nil
}

// configureTimezone settles the time zone.
func (a *assistant) configureTimezone(ctx context.Context) (status, error) {
	const setting = "Fuso horário"
	current := a.env.get(timezoneKey)
	if config.ValidTimezone(current) {
		keep, err := a.keep(ctx, setting, current)
		if err != nil {
			return status{}, err
		}
		if keep {
			return status{setting, true, current}, nil
		}
	}
	a.say("")
	if current != "" && !config.ValidTimezone(current) {
		a.say("O fuso configurado não é válido.")
	}
	for {
		name, err := a.ask(ctx, "Fuso horário (Enter para "+config.DefaultTimezone+"): ", false)
		if err != nil {
			return status{}, err
		}
		if name == "" {
			name = config.DefaultTimezone
		}
		if config.ValidTimezone(name) {
			a.env.set(timezoneKey, name)
			return status{setting, true, name}, nil
		}
		a.say("Isso não é um fuso conhecido. Use um nome como America/Manaus ou Europe/Lisbon.")
	}
}

// configurePassword generates the database password if there is none. An existing one
// is never replaced: the database was created with it.
func (a *assistant) configurePassword() status {
	const setting = "Senha do banco"
	password := a.env.get(passwordKey)
	if password == "" {
		a.env.set(passwordKey, rand.Text())
		return status{setting, true, "gerada agora (se você já tinha um banco do Ludy, ponha a senha antiga em " + passwordKey + ")"}
	}
	if !config.ValidDatabasePassword(password) {
		return status{setting, false, "mantida, mas tem caracteres que podem impedir o bot de conectar; troque " + passwordKey + " por uma só com letras e números, também no banco se ele já existir"}
	}
	return status{setting, true, "mantida"}
}

// findAccount discovers the installer's account from a message sent to the bot.
// It returns nil if the installer gives up.
func (a *assistant) findAccount(ctx context.Context, bot *telegram.BotAPI) (*account, error) {
	for {
		a.say("\nAgora envie qualquer mensagem para @%s pelo Telegram, com a conta que vai usar o Ludy. Aguardando...", bot.Username())
		found, conflict, err := a.waitSenders(ctx, bot)
		if err != nil {
			return nil, err
		}

		switch len(found) {
		case 0:
			if conflict {
				a.say("Outro programa já está recebendo as mensagens de @%s, provavelmente o próprio Ludy. É preciso pará-lo antes: docker compose stop bot", bot.Username())
			} else {
				a.say("Nenhuma mensagem chegou a tempo. Confira sua conexão, se a conversa é com @%s e se a mensagem foi enviada.", bot.Username())
			}
			again, err := a.confirm(ctx, "Tentar de novo?")
			if err != nil || !again {
				return nil, err
			}
		case 1:
			a.say("Mensagem recebida de: %s", found[0])
			mine, err := a.confirm(ctx, "Essa conta é sua?")
			if err != nil {
				return nil, err
			}
			if mine {
				return &found[0], nil
			}
		default:
			a.say("Chegaram mensagens de mais de uma conta:")
			for i, sender := range found {
				a.say("  %d. %s", i+1, sender)
			}
			n, err := a.choose(ctx, len(found))
			if err != nil {
				return nil, err
			}
			if n > 0 {
				return &found[n-1], nil
			}
		}
	}
}

// waitSenders returns the accounts that wrote to the bot in private, or none if
// no message arrives in time. It stops early, reporting a conflict, if another
// program is receiving the messages.
func (a *assistant) waitSenders(ctx context.Context, bot *telegram.BotAPI) (found []account, conflict bool, err error) {
	waitCtx, stop := context.WithTimeout(ctx, a.MessageTimeout)
	defer stop()
	bot.OnConflict(func() {
		conflict = true
		stop()
	})
	// Run only ends with waitCtx, so its error says nothing else.
	_ = bot.Run(waitCtx, func(_ context.Context, u telegram.Update) error {
		if !u.Private || u.Tap != nil || slices.ContainsFunc(found, func(s account) bool { return s.id == u.SenderID }) {
			return nil
		}
		if len(found) == 0 {
			time.AfterFunc(settle, stop)
		}
		found = append(found, account{id: u.SenderID, username: u.SenderUsername, name: u.SenderName})
		return nil
	})
	return found, conflict, ctx.Err()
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
