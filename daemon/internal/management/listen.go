package management

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Listen creates only management.sock inside a private daemon-owned directory.
// It refuses foreign paths and active listeners; only its own stale socket can
// be removed. This is also the runtime directory's restart recovery path.
func Listen(directory string) (net.Listener, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, err
	}
	root, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm() != 0o700 || !ownedByProcess(info) {
		return nil, errors.New("management requires a private daemon-owned directory")
	}
	path := filepath.Join(root, "management.sock")
	if old, err := os.Lstat(path); err == nil {
		if old.Mode()&os.ModeSocket == 0 || !ownedByProcess(old) {
			return nil, errors.New("management socket path is occupied")
		}
		dialer := net.Dialer{Timeout: 100 * time.Millisecond}
		connection, err := dialer.DialContext(context.Background(), "unix", path)
		if err == nil {
			_ = connection.Close()
			return nil, errors.New("management socket already in use")
		}
		if !errors.Is(err, syscall.ECONNREFUSED) {
			return nil, errors.New("management socket cannot be established as stale")
		}
		// The containing root, depth and ownership were established above.
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	config := net.ListenConfig{}
	listener, err := config.Listen(context.Background(), "unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = listener.Close()
		return nil, err
	}
	return listener, nil
}
