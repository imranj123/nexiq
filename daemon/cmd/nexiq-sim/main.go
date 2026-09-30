// Command nexiq-sim runs simulated screens: real nexiqd agents on fake
// hardware, each with its own key and data directory, against a cloud. It
// stands in for devices in local development, in the end-to-end tests and
// in load tests.
//
//	nexiq-sim -cloud ws://localhost:8787/v1/connect -n 3
//
// Each screen plays what its program says and reports the plays, as the TV
// player would. GET /devices on the status address lists them, with the
// pairing code an unclaimed one shows:
//
//	curl -s 127.0.0.1:7070/devices
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/nexiq/signage/daemon/internal/agent"
	"github.com/nexiq/signage/daemon/internal/hal/fake"
	"github.com/nexiq/signage/daemon/internal/identity"
	"github.com/nexiq/signage/daemon/internal/playerapi"
	"github.com/nexiq/signage/daemon/internal/sysinfo"
	"github.com/nexiq/signage/protocol/devicewire"
)

var version = "sim"

type options struct {
	cloud    string
	n        int
	dataDir  string
	status   string
	insecure bool
	playEach time.Duration
}

func main() {
	var o options
	flag.StringVar(&o.cloud, "cloud", envOr("NEXIQ_CLOUD_URL", "ws://localhost:8787/v1/connect"), "the cloud's device endpoint")
	flag.IntVar(&o.n, "n", envInt("NEXIQ_SIM_SCREENS", 1), "how many screens")
	flag.StringVar(&o.dataDir, "data", envOr("NEXIQ_SIM_DATA", filepath.Join(os.TempDir(), "nexiq-sim")), "where their keys and state live")
	flag.StringVar(&o.status, "status", envOr("NEXIQ_SIM_STATUS", "127.0.0.1:7070"), "the status API's address")
	flag.BoolVar(&o.insecure, "insecure", os.Getenv("NEXIQ_ALLOW_INSECURE") == "1", "allow a ws:// cloud")
	flag.DurationVar(&o.playEach, "play", 10*time.Second, "how long each simulated slide shows")
	flag.Parse()
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err := run(ctx, o, nil)
	stop()
	if err != nil {
		slog.Error("nexiq-sim stopped", "err", err)
		os.Exit(1)
	}
}

// screen is one simulated unit.
type screen struct {
	index int
	agent *agent.Agent
	id    string
}

// run starts the screens and the status API; ready (when set) gets the
// status API's address once it listens.
func run(ctx context.Context, o options, ready chan<- string) error {
	if o.n < 1 {
		return errors.New("nexiq-sim: -n must be at least 1")
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	screens := make([]*screen, o.n)
	for i := range screens {
		dir := filepath.Join(o.dataDir, fmt.Sprintf("screen-%03d", i))
		id, err := identity.LoadOrCreate(dir)
		if err != nil && !errors.Is(err, identity.ErrReplaced) {
			return err
		}
		sys := &sysinfo.Reader{Root: filepath.Join(dir, "sys")}
		log := quiet
		if o.n <= 5 {
			log = slog.Default().With("screen", i)
		}
		a, err := agent.New(agent.Options{
			DataDir: dir, CloudURL: o.cloud, AllowInsecure: o.insecure, Identity: id,
			Net: fake.NewNet("Venue-WiFi"), Power: &fake.Power{}, Sys: sys, Log: log,
			Version: version, Board: "sim", OSVersion: "sim",
			PlayerURL: "http://" + o.status + "/screens/" + strconv.Itoa(i),
			// Jittered backoff from the start: a fleet of simulated screens
			// must not stampede a cloud that restarts.
			MinBackoff: time.Second, MaxBackoff: time.Minute,
		})
		if err != nil {
			return err
		}
		screens[i] = &screen{index: i, agent: a, id: id.ID()}
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", o.status)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: statusHandler(screens), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	slog.Info("nexiq-sim running", "screens", o.n, "cloud", o.cloud, "status", "http://"+ln.Addr().String()+"/devices")
	if ready != nil {
		ready <- ln.Addr().String()
	}

	var wg sync.WaitGroup
	for _, s := range screens {
		wg.Add(2)
		go func() { defer wg.Done(); _ = s.agent.Run(ctx) }()
		go func() { defer wg.Done(); play(ctx, s, o.playEach) }()
	}
	<-ctx.Done()
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(sctx)
	wg.Wait()
	return nil
}

// play is the TV player: it steps through the program's slides and reports
// each as played.
func play(ctx context.Context, s *screen, each time.Duration) {
	t := time.NewTicker(each)
	defer t.Stop()
	i := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		p := s.agent.Program()
		ev, ok := slide(p, i, each)
		if !ok {
			continue
		}
		i++
		if err := s.agent.RecordPlays([]devicewire.PlayEvent{ev}); err != nil {
			slog.Debug("record a play", "screen", s.index, "err", err)
		}
	}
}

// slide is the i-th play of a program (false when there is nothing to play).
func slide(p playerapi.Program, i int, each time.Duration) (devicewire.PlayEvent, bool) {
	ev := devicewire.PlayEvent{
		StartedAt: time.Now().Add(-each).UTC(), DurationMS: each.Milliseconds(), Outcome: devicewire.PlayPlayed,
	}
	switch p.Target.Kind {
	case devicewire.TargetPlaylist:
		pl, ok := p.Playlists[p.Target.Ref]
		if !ok || len(pl.Items) == 0 {
			return ev, false
		}
		it := pl.Items[i%len(pl.Items)]
		ev.PlaylistID, ev.ItemID, ev.AssetID = p.Target.Ref, it.ItemID, it.Asset
		return ev, true
	case devicewire.TargetLayout:
		ev.LayoutID = p.Target.Ref
		return ev, true
	}
	return ev, false
}

// deviceStatus is one screen as GET /devices lists it.
type deviceStatus struct {
	Index       int               `json:"index"`
	DeviceID    string            `json:"device_id"`
	Name        string            `json:"name"`
	Online      bool              `json:"online"`
	Claimed     bool              `json:"claimed"`
	Org         string            `json:"org,omitempty"`
	PairingCode string            `json:"pairing_code,omitempty"`
	ClaimURL    string            `json:"claim_url,omitempty"`
	Playing     devicewire.Target `json:"playing"`
	Setup       *playerapi.Setup  `json:"setup,omitempty"`
}

func statusHandler(screens []*screen) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /devices", func(w http.ResponseWriter, _ *http.Request) {
		out := make([]deviceStatus, len(screens))
		for i, s := range screens {
			st := s.agent.State()
			out[i] = deviceStatus{
				Index: i, DeviceID: s.id, Name: st.Name, Online: st.CloudOnline, Claimed: st.Claimed,
				Org: st.Org, Playing: s.agent.Program().Target, Setup: st.Setup,
			}
			if st.Pairing != nil {
				out[i].PairingCode, out[i].ClaimURL = st.Pairing.Code, st.Pairing.ClaimURL
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	// Each screen's player API, as its asset URLs name it.
	for i, s := range screens {
		prefix := "/screens/" + strconv.Itoa(i)
		mux.Handle(prefix+"/", http.StripPrefix(prefix, s.agent.PlayerHandler()))
	}
	return mux
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func envInt(k string, d int) int {
	if n, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return n
	}
	return d
}
