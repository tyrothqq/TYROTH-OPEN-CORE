//go:build !windows

package resolver

import (
	"os"
	"os/exec"
)

func newOnionWork(root string) (string, *os.File, error) {
	dir, err := os.MkdirTemp(root, "onion-")
	return dir, nil, err
}
func onionProcessEnvironment(_ *exec.Cmd, _ string, _ *os.File) {}
