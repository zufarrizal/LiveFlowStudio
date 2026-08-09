//go:build !windows

package updater

import "os"

func replaceFileAtomically(source, destination string) error {
	return os.Rename(source, destination)
}
