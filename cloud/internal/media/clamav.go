package media

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

// Scanner checks a file with ClamAV's clamd over its INSTREAM command. The
// media worker uses it when NEXIQ_CLAMAV_ADDR is set.
type Scanner struct {
	Addr string // host:port of clamd
}

// Scan streams r to clamd. A signature match is a Refusal (ErrInfected);
// anything else going wrong is an error to retry.
func (s Scanner) Scan(ctx context.Context, r io.Reader) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", s.Addr)
	if err != nil {
		return fmt.Errorf("clamd: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	if _, err := conn.Write([]byte("zINSTREAM\x00")); err != nil {
		return fmt.Errorf("clamd: %w", err)
	}
	buf := make([]byte, 1<<20)
	size := make([]byte, 4)
	for {
		n, rerr := r.Read(buf)
		if n > 0 {
			binary.BigEndian.PutUint32(size, uint32(n)) //nolint:gosec // G115: at most 1 MiB
			if _, err := conn.Write(size); err != nil {
				return fmt.Errorf("clamd: %w", err)
			}
			if _, err := conn.Write(buf[:n]); err != nil {
				return fmt.Errorf("clamd: %w (its StreamMaxLength may be below the upload limit)", err)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if _, err := conn.Write([]byte{0, 0, 0, 0}); err != nil {
		return fmt.Errorf("clamd: %w", err)
	}
	reply, err := bufio.NewReader(conn).ReadString(0)
	if err != nil && reply == "" {
		return fmt.Errorf("clamd: %w", err)
	}
	reply = strings.TrimRight(reply, "\x00\n")
	switch {
	case strings.HasSuffix(reply, " OK"):
		return nil
	case strings.HasSuffix(reply, " FOUND"):
		return refuse(ErrInfected, "%s", strings.TrimPrefix(reply, "stream: "))
	default:
		return fmt.Errorf("clamd: %s", reply)
	}
}
