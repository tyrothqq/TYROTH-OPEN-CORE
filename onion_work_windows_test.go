//go:build windows

package resolver

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestOnionChildCrashReclamation(t *testing.T) {
	if os.Getenv("TYROTH_ONION_TEST_CHILD") == "1" {
		io.Copy(io.Discard, os.Stdin)
		return
	}
	work := t.TempDir()
	dir, guard, err := newOnionWork(work)
	if err != nil {
		t.Fatal(err)
	}
	defer guard.Close()
	cookie := filepath.Join(dir, "control-cookie")
	if err := os.WriteFile(cookie, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	unowned := filepath.Join(work, onionWorkPrefix+"101")
	if err := os.Mkdir(unowned, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(unowned, onionMarker), []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestOnionChildCrashReclamation$")
	onionProcessEnvironment(cmd, dir, guard)
	cmd.Env = append(cmd.Env, "TYROTH_ONION_TEST_CHILD=1")
	pipe, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pipe.Close()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	guard.Close() // The relay has exited. Only the child still owns the handle.
	if err := reclaimOnionWork(work); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cookie); err != nil {
		t.Fatal("live child lost its directory", err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	cmd.Wait()
	if err := reclaimOnionWork(work); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("orphan remains", err)
	}
	if _, err := os.Stat(unowned); err != nil {
		t.Fatal("unowned directory changed", err)
	}
}
