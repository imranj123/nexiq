// Package pop is the proof-of-play journal: every play the player reports is
// appended to a file on the data partition with a sequence number, sent to
// the cloud in batches, and dropped once the cloud acknowledges it. Plays
// made offline wait in the journal; a crash loses at most a torn last line.
package pop

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/nexiq/signage/daemon/internal/fsutil"
	"github.com/nexiq/signage/protocol/devicewire"
)

// Files in the data directory.
const (
	journalFile = "pop.jsonl"
	ackedFile   = "pop.acked"
)

// BatchSize is the most events a batch carries.
const BatchSize = 500

// DefaultMaxBytes caps the journal: past it, new plays are dropped (and the
// caller told) rather than filling the disk while the screen is offline.
const DefaultMaxBytes = 50 << 20

// ErrFull reports a play dropped because the journal is at its cap.
var ErrFull = errors.New("pop: the journal is full")

// Journal is the device's play journal. It is safe for concurrent use.
type Journal struct {
	dir string
	max int64

	mu      sync.Mutex
	f       *os.File
	size    int64
	pending []devicewire.PlayEvent // not yet acknowledged, in order
	next    int64
	acked   int64
}

// Open opens the journal in dir, capped at maxBytes (0 for the default).
func Open(dir string, maxBytes int64) (*Journal, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	j := &Journal{dir: dir, max: maxBytes}
	if raw, err := os.ReadFile(filepath.Join(dir, ackedFile)); err == nil { //nolint:gosec // G304: the daemon's own data directory
		j.acked, _ = strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	}
	path := filepath.Join(dir, journalFile)
	raw, err := os.ReadFile(path) //nolint:gosec // G304: the daemon's own data directory
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	// Keep every whole line; a torn last line (power cut mid-write) is cut.
	var good int64
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	maxSeq := j.acked
	for sc.Scan() {
		line := sc.Bytes()
		var e devicewire.PlayEvent
		if json.Unmarshal(line, &e) != nil || e.Seq <= 0 {
			break
		}
		good += int64(len(line)) + 1
		maxSeq = max(maxSeq, e.Seq)
		if e.Seq > j.acked {
			j.pending = append(j.pending, e)
		}
	}
	if good > int64(len(raw)) {
		good = int64(len(raw)) // a last line without its newline
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // G304: as above
	if err != nil {
		return nil, err
	}
	if err := f.Truncate(good); err != nil {
		_ = f.Close()
		return nil, err
	}
	if _, err := f.Seek(good, 0); err != nil {
		_ = f.Close()
		return nil, err
	}
	j.f, j.size, j.next = f, good, maxSeq+1
	return j, nil
}

// Close closes the journal file.
func (j *Journal) Close() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.f.Close()
}

// Append records a play, numbering it. It returns ErrFull, and keeps
// nothing, when the journal is at its cap.
func (j *Journal) Append(e devicewire.PlayEvent) (devicewire.PlayEvent, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	e.Seq = j.next
	line, err := json.Marshal(e)
	if err != nil {
		return e, err
	}
	line = append(line, '\n')
	if j.size+int64(len(line)) > j.max {
		return e, ErrFull
	}
	if _, err := j.f.Write(line); err != nil {
		return e, err
	}
	if err := j.f.Sync(); err != nil {
		return e, err
	}
	j.size += int64(len(line))
	j.next++
	j.pending = append(j.pending, e)
	return e, nil
}

// Pending returns up to limit unacknowledged plays, oldest first.
func (j *Journal) Pending(limit int) []devicewire.PlayEvent {
	j.mu.Lock()
	defer j.mu.Unlock()
	n := min(limit, len(j.pending))
	return append([]devicewire.PlayEvent(nil), j.pending[:n]...)
}

// Len is how many plays wait for the cloud.
func (j *Journal) Len() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.pending)
}

// Acked is the highest sequence number the cloud acknowledged.
func (j *Journal) Acked() int64 {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.acked
}

// Ack drops every play up to and including upTo. Once nothing is pending
// the file is emptied; otherwise it is rewritten when most of it is acked.
func (j *Journal) Ack(upTo int64) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if upTo <= j.acked {
		return nil
	}
	upTo = min(upTo, j.next-1)
	if err := fsutil.WriteFileAtomic(filepath.Join(j.dir, ackedFile), []byte(strconv.FormatInt(upTo, 10)), 0o600); err != nil {
		return err
	}
	j.acked = upTo
	i := 0
	for i < len(j.pending) && j.pending[i].Seq <= upTo {
		i++
	}
	j.pending = j.pending[i:]
	if len(j.pending) == 0 || i > len(j.pending) {
		return j.compact()
	}
	return nil
}

// compact rewrites the journal with only the pending plays.
func (j *Journal) compact() error {
	var buf bytes.Buffer
	for _, e := range j.pending {
		line, err := json.Marshal(e)
		if err != nil {
			return err
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	path := filepath.Join(j.dir, journalFile)
	if err := fsutil.WriteFileAtomic(path, buf.Bytes(), 0o600); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND, 0o600) //nolint:gosec // G304: the daemon's own data directory
	if err != nil {
		return err
	}
	_ = j.f.Close()
	j.f, j.size = f, int64(buf.Len())
	return nil
}
