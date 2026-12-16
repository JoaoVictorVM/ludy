//go:build unix

package setup

import (
	"os"
	"path/filepath"
	"syscall"
)

// giveToDirOwner makes the owner of the directory own f too. The assistant runs
// as root in its container, and the installer must be able to read the file.
func giveToDirOwner(f *os.File) error {
	if os.Geteuid() != 0 {
		return nil
	}
	dir, err := os.Stat(filepath.Dir(f.Name()))
	if err != nil {
		return err
	}
	owner := dir.Sys().(*syscall.Stat_t)
	return f.Chown(int(owner.Uid), int(owner.Gid))
}
