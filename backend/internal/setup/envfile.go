package setup

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The settings in the .env file.
const (
	tokenKey    = "TELEGRAM_BOT_TOKEN"
	accountKey  = "LUDY_AUTHORIZED_TELEGRAM_ID"
	timezoneKey = "LUDY_TIMEZONE"
	passwordKey = "POSTGRES_PASSWORD"
)

const newEnvFile = `# Ludy configuration, written by the setup assistant. It holds secrets: never
# share or commit it. Every setting is explained in .env.example.
` + tokenKey + `=
` + accountKey + `=
` + timezoneKey + `=
` + passwordKey + `=
`

// assignment matches the ways Compose accepts to set a variable in a .env file.
var assignment = regexp.MustCompile(`^\x{feff}?\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*[=:](.*)$`)

// comment matches a comment after an unquoted value.
var comment = regexp.MustCompile(`\s#.*$`)

// envFile is the content of a .env file. Lines that are not changed stay exactly
// as they were written.
type envFile struct {
	lines []string
}

// readEnv reads the .env file, or starts a new one if there is none.
func readEnv(path string) (env *envFile, exists bool, err error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return &envFile{strings.Split(newEnvFile, "\n")}, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	// Writing would replace a link instead of the file it points to.
	if !info.Mode().IsRegular() {
		return nil, false, errors.New("não é um arquivo comum")
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	return &envFile{strings.Split(string(content), "\n")}, true, nil
}

// find returns the line that sets key and the value as written, or -1. The last
// line wins, as in Compose.
func (e *envFile) find(key string) (int, string) {
	for i := len(e.lines) - 1; i >= 0; i-- {
		if m := assignment.FindStringSubmatch(strings.TrimSuffix(e.lines[i], "\r")); m != nil && m[1] == key {
			return i, m[2]
		}
	}
	return -1, ""
}

// get returns the value of key, or "" if it has none.
func (e *envFile) get(key string) string {
	_, raw := e.find(key)
	value := strings.TrimSpace(raw)
	if value != "" && (value[0] == '"' || value[0] == '\'') {
		if quoted, _, closed := strings.Cut(value[1:], value[:1]); closed {
			return quoted
		}
	}
	return strings.TrimSpace(comment.ReplaceAllString(value, ""))
}

// blank matches a setting without a value.
var blank = regexp.MustCompile(`[=:]\s*(?:""|'')?\s*$`)

// unreadable reports whether the file may give key a value that get does not
// see, because Compose accepts more ways to write it than envFile.
func (e *envFile) unreadable(key string) bool {
	return e.get(key) == "" && slices.ContainsFunc(e.lines, func(line string) bool {
		return strings.Contains(line, key) && !strings.HasPrefix(strings.TrimSpace(line), "#") && !blank.MatchString(line)
	})
}

// set changes the value of key. Values must need no quotes.
func (e *envFile) set(key, value string) {
	line := key + "=" + value
	i, _ := e.find(key)
	if i >= 0 {
		if strings.HasSuffix(e.lines[i], "\r") {
			line += "\r"
		}
		e.lines[i] = line
		return
	}
	// The last element is what follows the last line break, usually nothing.
	if last := len(e.lines) - 1; e.lines[last] == "" {
		e.lines = e.lines[:last]
	}
	e.lines = append(e.lines, line, "")
}

// write saves the file, readable and writable only by its owner. It replaces the
// previous one at once, so a failure never leaves it damaged.
func (e *envFile) write(path string) (err error) {
	// Git ignores this name too.
	f, err := os.CreateTemp(filepath.Dir(path), ".env.*") // created with mode 600
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()
	if _, err := f.WriteString(strings.Join(e.lines, "\n")); err != nil {
		return err
	}
	if err := giveToDirOwner(f); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
