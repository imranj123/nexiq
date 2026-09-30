package playerapi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nexiq/signage/protocol/devicewire"
)

type backend struct {
	mu      sync.Mutex
	plays   []devicewire.PlayEvent
	frames  int
	setup   []SetupRequest
	power   []string
	display []bool
	ota     []bool
	enter   int
	full    bool
	file    string
}

func (b *backend) State() State {
	return State{DeviceID: "dev", Name: "Lobby", Setup: &Setup{SSID: "NEXIQ-ABCD", PSK: "psk", PIN: "123456"}}
}

func (b *backend) Program() Program {
	return Program{ManifestVersion: 3, Target: devicewire.Target{Kind: devicewire.TargetNone}}
}

func (b *backend) Manifest() []byte {
	if b.file == "" {
		return nil
	}
	return []byte(`{"v":1}`)
}

func (b *backend) AssetFile(id string) (string, bool) {
	if id != "med_a" || b.file == "" {
		return "", false
	}
	return b.file, true
}

func (b *backend) RecordPlays(ev []devicewire.PlayEvent) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.full {
		return errors.New("journal full")
	}
	b.plays = append(b.plays, ev...)
	return nil
}

func (b *backend) FirstFrame() { b.mu.Lock(); b.frames++; b.mu.Unlock() }

func (b *backend) Setup(r SetupRequest) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.setup = append(b.setup, r)
	return nil
}

func (b *backend) Display(on bool) error {
	b.mu.Lock()
	b.display = append(b.display, on)
	b.mu.Unlock()
	return nil
}

func (b *backend) Power(a string) error {
	b.mu.Lock()
	b.power = append(b.power, a)
	b.mu.Unlock()
	return nil
}

func (b *backend) OTAChoice(d bool) error {
	b.mu.Lock()
	b.ota = append(b.ota, d)
	b.mu.Unlock()
	return nil
}

func (b *backend) EnterSetup() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.enter++
	if b.enter > 1 {
		return errors.New("already in setup")
	}
	return nil
}

func post(t *testing.T, url, body string) *http.Response {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, url, strings.NewReader(body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp
}

func get(t *testing.T, url string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestRoutes(t *testing.T) {
	b := &backend{}
	srv := httptest.NewServer(New(b).Handler())
	defer srv.Close()

	if _, body := get(t, srv.URL+"/v1/player/program"); !strings.Contains(body, `"manifest_version":3`) {
		t.Fatalf("program = %s", body)
	}
	if resp, _ := get(t, srv.URL+"/v1/player/manifest"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("manifest before any = %d", resp.StatusCode)
	}
	if resp, _ := get(t, srv.URL+"/v1/player/assets/med_a"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("asset before any = %d", resp.StatusCode)
	}
	b.file = filepath.Join(t.TempDir(), "a")
	if err := os.WriteFile(b.file, []byte("PNGDATA"), 0o600); err != nil {
		t.Fatal(err)
	}
	if resp, body := get(t, srv.URL+"/v1/player/assets/med_a"); resp.StatusCode != http.StatusOK || body != "PNGDATA" {
		t.Fatalf("asset = %d %q", resp.StatusCode, body)
	}
	if _, body := get(t, srv.URL+"/v1/player/manifest"); body != `{"v":1}` {
		t.Fatalf("manifest = %s", body)
	}

	cases := []struct {
		path, body string
		want       int
	}{
		{"/v1/player/pop", `{"events":[{"started_at":"2026-09-26T12:00:00Z","duration_ms":5000,"item_id":"i1","outcome":"played"}]}`, 200},
		{"/v1/player/pop", `{"events":[{"duration_ms":5000,"outcome":"played"}]}`, 400},
		{"/v1/player/pop", `{"events":[{"started_at":"2026-09-26T12:00:00Z","duration_ms":1,"outcome":"maybe"}]}`, 400},
		{"/v1/player/pop", `not json`, 400},
		{"/v1/player/pop", `{"events":[{"started_at":"2026-09-26T12:00:00Z","duration_ms":86400001,"outcome":"played"}]}`, 400},
		{"/v1/player/pop", `{"events":[{"started_at":"2026-09-26T12:00:00Z","asset_sha256":"ABC","outcome":"played"}]}`, 400},
		{"/v1/player/pop", `{"events":[{"started_at":"2026-09-26T12:00:00Z","item_id":"` + strings.Repeat("i", 129) + `","outcome":"played"}]}`, 400},
		{"/v1/player/pop", `{"events":[` + strings.Repeat(`{"started_at":"2026-09-26T12:00:00Z","outcome":"played"},`, MaxPlays) + `{"started_at":"2026-09-26T12:00:00Z","outcome":"played"}]}`, 413},
		{"/v1/player/frame", ``, 204},
		{"/v1/player/setup", `{"region":"US","language":"en_US","done":true}`, 200},
		{"/v1/player/setup", `{"name":"` + strings.Repeat("x", 121) + `"}`, 400},
		{"/v1/player/setup", strings.Repeat("x", 5<<10), 400},
		{"/v1/player/display", `{"on":false}`, 204},
		{"/v1/player/display", `{}`, 400},
		{"/v1/player/power", `{"action":"reboot"}`, 204},
		{"/v1/player/power", `{"action":"explode"}`, 400},
		{"/v1/player/ota", `{"download":true}`, 200},
		{"/v1/player/network-setup", ``, 204},
		{"/v1/player/network-setup", ``, 409},
	}
	for _, c := range cases {
		if resp := post(t, srv.URL+c.path, c.body); resp.StatusCode != c.want {
			t.Errorf("POST %s %.40s = %d, want %d", c.path, c.body, resp.StatusCode, c.want)
		}
	}
	b.full = true
	if resp := post(t, srv.URL+"/v1/player/pop", `{"events":[{"started_at":"2026-09-26T12:00:00Z","outcome":"played"}]}`); resp.StatusCode != http.StatusInsufficientStorage {
		t.Errorf("full journal = %d", resp.StatusCode)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.plays) != 1 || b.frames != 1 || len(b.setup) != 1 || !b.setup[0].Done || len(b.power) != 1 || len(b.ota) != 1 {
		t.Fatalf("backend saw %+v", b)
	}
}

type sse struct {
	name string
	data string
}

func readEvents(t *testing.T, r *bufio.Reader, n int) []sse {
	t.Helper()
	var out []sse
	var cur sse
	for len(out) < n {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("stream ended: %v", err)
		}
		line = strings.TrimRight(line, "\n")
		switch {
		case strings.HasPrefix(line, "event: "):
			cur.name = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			cur.data = strings.TrimPrefix(line, "data: ")
		case line == "" && cur.name != "":
			out = append(out, cur)
			cur = sse{}
		}
	}
	return out
}

func TestEvents(t *testing.T) {
	s := New(&backend{})
	s.keepalive = 20 * time.Millisecond
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/v1/player/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	r := bufio.NewReader(resp.Body)
	first := readEvents(t, r, 2)
	names := map[string]bool{first[0].name: true, first[1].name: true}
	if !names[EventState] || !names[EventProgram] {
		t.Fatalf("first events = %+v", first)
	}
	for s.Streams() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // a keepalive or two
	s.Publish(EventCommand, Command{Name: devicewire.CommandIdentify, Args: json.RawMessage(`{"seconds":30}`)})
	ev := readEvents(t, r, 1)[0]
	if ev.name != EventCommand || !strings.Contains(ev.data, `"identify"`) {
		t.Fatalf("event = %+v", ev)
	}

	cancel()
	for s.Streams() != 0 {
		time.Sleep(time.Millisecond)
	}

	// A stream that stops reading is dropped rather than blocking others.
	stalled := make(chan event, 1)
	s.mu.Lock()
	s.subs[stalled] = struct{}{}
	s.mu.Unlock()
	s.Publish(EventState, State{})
	s.Publish(EventState, State{})
	if s.Streams() != 0 {
		t.Fatal("a stalled stream was kept")
	}
	if _, open := <-stalled; !open {
		t.Fatal("the first event should have been delivered")
	}
	if _, open := <-stalled; open {
		t.Fatal("a dropped stream's channel is not closed")
	}
}
