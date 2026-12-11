//go:build windows

package resolver

import (
	"errors"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const onionWorkPrefix = "tyroth-onion-session-"
const onionMarker = ".tyroth-runtime-v1"
const onionMarkerText = "TYROTH Tor session directory v1\n"

func sessionGuard(dir string, create bool) (*os.File, error) {
	path, err := windows.UTF16PtrFromString(filepath.Join(dir, onionMarker))
	if err != nil {
		return nil, err
	}
	mode := uint32(windows.OPEN_EXISTING)
	if create {
		mode = windows.CREATE_NEW
	}
	sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), InheritHandle: 1}
	h, err := windows.CreateFile(path, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_DELETE, &sa, mode, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(h), onionMarker)
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(h, &info) != nil || info.NumberOfLinks != 1 ||
		info.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 {
		file.Close()
		return nil, errOnionUnavailable
	}
	if create {
		if _, err = file.WriteString(onionMarkerText); err == nil {
			err = file.Sync()
		}
	} else {
		var b []byte
		b, err = io.ReadAll(io.LimitReader(file, int64(len(onionMarkerText)+1)))
		if err == nil && string(b) != onionMarkerText {
			err = errOnionUnavailable
		}
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func reclaimOnionWork(work string) error {
	root, err := os.OpenRoot(work)
	if err != nil {
		return err
	}
	defer root.Close()
	entries, err := os.ReadDir(work)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		suffix, owned := strings.CutPrefix(name, onionWorkPrefix)
		if _, e := strconv.ParseUint(suffix, 10, 32); !owned || e != nil || !entry.IsDir() {
			continue
		}
		item := filepath.Join(work, name)
		path, e := windows.UTF16PtrFromString(item)
		if e != nil {
			return e
		}
		attr, e := windows.GetFileAttributes(path)
		if errors.Is(e, windows.ERROR_FILE_NOT_FOUND) {
			continue
		}
		if e != nil {
			return e
		}
		if attr&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			continue
		}
		guard, e := sessionGuard(item, false)
		// A running relay or its Tor child holds the marker. Unmarked
		// directories (including earlier versions) have no ownership proof.
		if errors.Is(e, windows.ERROR_SHARING_VIOLATION) || errors.Is(e, os.ErrNotExist) || errors.Is(e, errOnionUnavailable) {
			continue
		}
		if e != nil {
			return e
		}
		// A runtime creates its directory and marker with CREATE_NEW; it
		// never reopens a claimed directory. Close before removing on NTFS.
		guard.Close()
		e = root.RemoveAll(name)
		if e != nil {
			return e
		}
	}
	return nil
}

func newOnionWork(root string) (string, *os.File, error) {
	if err := reclaimOnionWork(root); err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp(root, onionWorkPrefix)
	if err != nil {
		return "", nil, err
	}
	guard, err := sessionGuard(dir, true)
	if err != nil {
		os.RemoveAll(dir)
		return "", nil, err
	}
	return dir, guard, nil
}
func onionProcessEnvironment(cmd *exec.Cmd, work string, guard *os.File) {
	root := os.Getenv("SystemRoot")
	cmd.Env = []string{"SystemRoot=" + root, "WINDIR=" + root, "PATH=" + filepath.Join(root, "System32"), "TEMP=" + work, "TMP=" + work}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.SysProcAttr.AdditionalInheritedHandles = []syscall.Handle{syscall.Handle(guard.Fd())}
}
