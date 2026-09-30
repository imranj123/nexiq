package link

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/nexiq/signage/daemon/internal/cloudtest"
	"github.com/nexiq/signage/daemon/internal/identity"
	"github.com/nexiq/signage/protocol/devicewire"
)

type recorder struct {
	mu       sync.Mutex
	welcomes []devicewire.Welcome
	frames   []devicewire.Envelope
	downs    []error
	intent   string
	got      chan string
}

func newRecorder() *recorder { return &recorder{got: make(chan string, 64)} }

func (r *recorder) Hello() devicewire.Hello {
	r.mu.Lock()
	defer r.mu.Unlock()
	return devicewire.Hello{Versions: devicewire.Versions{Daemon: "test"}, Board: "rpi4_64", ClaimIntent: r.intent}
}

func (r *recorder) Welcomed(w devicewire.Welcome) {
	r.mu.Lock()
	r.welcomes = append(r.welcomes, w)
	r.mu.Unlock()
	r.got <- "welcome"
}

func (r *recorder) Handle(env devicewire.Envelope) {
	r.mu.Lock()
	r.frames = append(r.frames, env)
	r.mu.Unlock()
	r.got <- env.Type
}

func (r *recorder) Down(err error) {
	r.mu.Lock()
	r.downs = append(r.downs, err)
	r.mu.Unlock()
	r.got <- "down"
}

func (r *recorder) wait(t *testing.T, what string) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case g := <-r.got:
			if g == what {
				return
			}
		case <-deadline:
			t.Fatalf("no %s", what)
		}
	}
}

func start(t *testing.T, cloud *cloudtest.Cloud, rec *recorder, edit func(*Options)) *Link {
	t.Helper()
	id, err := identity.LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	o := Options{
		URL: cloud.URL(), AllowInsecure: true, Signer: id, Handler: rec, BootID: "boot-1",
		MinBackoff: 20 * time.Millisecond, MaxBackoff: 100 * time.Millisecond, LongWait: time.Hour,
	}
	if edit != nil {
		edit(&o)
	}
	l, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { l.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return l
}

func TestHandshakeFramesAndToken(t *testing.T) {
	cloud := cloudtest.New(t)
	rec := newRecorder()
	rec.intent = "ci_intent_0000000001"
	l := start(t, cloud, rec, nil)
	s := cloud.Next()
	rec.wait(t, "welcome")
	if s.Hello.ClaimIntent != "ci_intent_0000000001" || s.Hello.BootID != "boot-1" || s.Hello.Versions.Proto != devicewire.Version {
		t.Fatalf("hello = %+v", s.Hello)
	}
	if !l.Online() || l.Token() != cloud.Token() {
		t.Fatalf("online %v token %q", l.Online(), l.Token())
	}
	if l.BaseURL() != cloud.Server.URL {
		t.Fatalf("base = %s", l.BaseURL())
	}

	s.Send(devicewire.TypeAccessToken, devicewire.AccessToken{Token: "fresh-token-000000001", ExpiresAt: time.Now().Add(time.Hour).UTC()})
	s.Send(devicewire.TypePairingCode, devicewire.PairingCode{Code: "ABCD-EFGH", ClaimURL: "https://app.example/claim?c=x", ExpiresAt: time.Now().Add(time.Minute).UTC()})
	rec.wait(t, devicewire.TypePairingCode)
	if l.Token() != "fresh-token-000000001" {
		t.Fatalf("token after refresh = %q", l.Token())
	}
	if err := l.Send(devicewire.TypePairingCodeRequest, nil); err != nil {
		t.Fatal(err)
	}
	s.Next(devicewire.TypePairingCodeRequest)
	s.Send(devicewire.TypeAccessToken, devicewire.AccessToken{Token: "stale-token-000000001", ExpiresAt: time.Now().Add(-time.Minute).UTC()})
	s.Send(devicewire.TypeReleased, nil)
	rec.wait(t, devicewire.TypeReleased)
	if l.Token() != "" {
		t.Fatal("an expired token is still handed out")
	}
}

func TestGoawayReconnectsWhenAsked(t *testing.T) {
	cloud := cloudtest.New(t)
	rec := newRecorder()
	start(t, cloud, rec, func(o *Options) { o.MinBackoff, o.MaxBackoff = time.Hour, time.Hour })
	s := cloud.Next()
	s.Send(devicewire.TypeGoaway, devicewire.Goaway{ReconnectAfterMS: 10})
	s.Ended()
	rec.wait(t, "down")
	cloud.Next() // well before the hour-long backoff
	var ga *GoawayError
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if !errors.As(rec.downs[0], &ga) || ga.After != 10*time.Millisecond {
		t.Fatalf("down = %v", rec.downs)
	}
}

func TestCloseCodes(t *testing.T) {
	cases := []struct {
		code  int
		want  error
		again bool
	}{
		{devicewire.CloseRetired, ErrRetired, false},
		{devicewire.CloseUpgradeRequired, ErrUpgradeRequired, false},
		{devicewire.CloseAuth, ErrAuth, true},
	}
	for _, c := range cases {
		cloud := cloudtest.New(t)
		calls := 0
		var mu sync.Mutex
		cloud.Welcome = func(devicewire.Hello) (devicewire.Welcome, int) {
			mu.Lock()
			defer mu.Unlock()
			calls++
			return devicewire.Welcome{}, c.code
		}
		start(t, cloud, newRecorder(), nil)
		deadline := time.Now().Add(500 * time.Millisecond)
		for time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		mu.Lock()
		n := calls
		mu.Unlock()
		if c.again && n < 2 {
			t.Errorf("close %d: %d attempts, want retries", c.code, n)
		}
		if !c.again && n != 1 {
			t.Errorf("close %d: %d attempts, want one then a long wait", c.code, n)
		}
	}
}

func TestKickEndsTheLongWait(t *testing.T) {
	cloud := cloudtest.New(t)
	cloud.RefuseUpgrade(http.StatusUpgradeRequired)
	l := start(t, cloud, newRecorder(), nil)
	time.Sleep(100 * time.Millisecond)
	cloud.RefuseUpgrade(0)
	cloud.NoSession(200 * time.Millisecond)
	l.Kick()
	cloud.Next()
}

func TestReconnectPresentsANewHello(t *testing.T) {
	cloud := cloudtest.New(t)
	rec := newRecorder()
	l := start(t, cloud, rec, func(o *Options) { o.MinBackoff = time.Hour })
	cloud.Next()
	rec.mu.Lock()
	rec.intent = "ci_second_000000002"
	rec.mu.Unlock()
	l.Reconnect()
	if s := cloud.Next(); s.Hello.ClaimIntent != "ci_second_000000002" {
		t.Fatalf("hello after reconnect = %+v", s.Hello)
	}
}

func TestNewRefusesBadURLs(t *testing.T) {
	id, _ := identity.LoadOrCreate(t.TempDir())
	rec := newRecorder()
	for _, u := range []string{"ws://cloud/v1/connect", "https://cloud/v1/connect", "::", "wss://"} {
		if _, err := New(Options{URL: u, Signer: id, Handler: rec}); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
	if _, err := New(Options{URL: "wss://cloud/v1/connect"}); err == nil {
		t.Error("no signer accepted")
	}
	l, err := New(Options{URL: "wss://cloud/v1/connect", Signer: id, Handler: rec})
	if err != nil || l.BaseURL() != "https://cloud" {
		t.Fatal(err)
	}
	if err := l.Send(devicewire.TypeEvent, nil); !errors.Is(err, ErrOffline) {
		t.Fatalf("send offline = %v", err)
	}
}
