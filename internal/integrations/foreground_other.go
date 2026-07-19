//go:build !windows

package integrations

import "errors"

func foregroundProcessName() (string, error) {
	return "", errors.New("foreground process protection is only supported on Windows")
}
