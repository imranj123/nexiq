//go:build !linux && !darwin

package management

import (
	"errors"
	"net"
	"os"
)

func connectionUID(net.Conn) (uint32, error) {
	return 0, errors.New("management peer credentials unsupported on this platform")
}
func ownedByProcess(os.FileInfo) bool { return false }
