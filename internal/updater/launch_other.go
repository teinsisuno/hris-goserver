//go:build !windows

package updater

import "errors"

func defaultLaunchScript(string) error {
	return errors.New("update otomatis hanya didukung di Windows")
}
