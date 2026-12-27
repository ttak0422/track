//go:build !darwin && !linux

package newdir

import (
	"errors"
	"os"
)

func renameExclusive(*os.File, string, string) error {
	return errors.New("exclusive directory rename is unsupported on this platform")
}
