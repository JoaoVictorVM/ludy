package setup

import (
	"errors"
	"fmt"
	"os"
)

// writeEnv creates the .env file, readable and writable only by its owner. It
// fails if the file exists, and leaves nothing behind when it fails.
func writeEnv(path, token string, authorizedID int64) (err error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, f.Close())
		if err != nil {
			_ = os.Remove(path)
		}
	}()
	if _, err := fmt.Fprintf(f, `# Ludy configuration, written by the setup assistant. It holds secrets: never
# share or commit it. Every setting is explained in .env.example.
TELEGRAM_BOT_TOKEN=%s
LUDY_AUTHORIZED_TELEGRAM_ID=%d
POSTGRES_PASSWORD=
`, token, authorizedID); err != nil {
		return err
	}
	return giveToDirOwner(f)
}
