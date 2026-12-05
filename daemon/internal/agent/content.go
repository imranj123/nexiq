package agent

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/nexiq/signage/daemon/internal/hal"

	"github.com/nexiq/signage/daemon/internal/assets"

	"github.com/nexiq/signage/daemon/internal/link"
	"github.com/nexiq/signage/daemon/internal/manifest"
	"github.com/nexiq/signage/daemon/internal/playerapi"
	"github.com/nexiq/signage/daemon/internal/pop"
	"github.com/nexiq/signage/daemon/internal/schedule"
	"github.com/nexiq/signage/daemon/internal/state"
	"github.com/nexiq/signage/daemon/internal/sysinfo"
	"github.com/nexiq/signage/protocol/devicewire"
)

var errOffline = link.ErrOffline

func itoa(n int) string { return strconv.Itoa(n) }

// requestSync asks for the manifest to be fetched: version is what the cloud
// announced (0 when unknown); force refetches even an unchanged one.
func (a *Agent) requestSync(version int64, force bool) {
	a.mu.Lock()
	a.want.pending = true
	a.want.version = max(a.want.version, version)
	a.want.force = a.want.force || force
	a.mu.Unlock()
	kick(a.syncKick)
}

// syncLoop fetches and applies the manifest whenever one is wanted,
// retrying while it can't.
func (a *Agent) syncLoop(ctx context.Context) {
	retry := time.NewTimer(time.Hour)
	retry.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.syncKick:
		case <-retry.C:
		}
		a.mu.Lock()
		want := a.want
		a.want = syncWant{}
		a.mu.Unlock()
		if !want.pending {
			continue
		}
		if err := a.sync(ctx, want); err != nil {
			if ctx.Err() != nil {
				return
			}
			a.log.Warn("manifest sync failed; will retry", "err", err)
			a.mu.Lock()
			a.want.pending = true
			a.want.version = max(a.want.version, want.version)
			a.want.force = a.want.force || want.force
			a.mu.Unlock()
			retry.Reset(a.o.Retry)
		}
	}
}

func (a *Agent) sync(ctx context.Context, want syncWant) error {
	owner := a.state.Get().OrgID
	token := a.link.Token()
	if token == "" {
		return errors.New("no access token (offline)")
	}
	cur := a.manifests.Current()
	etag := ""
	if cur != nil && !want.force {
		etag = cur.ETag
	}
	fctx, cancel := context.WithTimeout(ctx, time.Minute)
	raw, notModified, err := manifest.Fetch(fctx, a.o.HTTP, a.link.BaseURL(), token, etag)
	cancel()
	switch {
	case errors.Is(err, manifest.ErrUnclaimed):
		return nil // nothing to play until claimed
	case err != nil:
		return err
	case notModified:
		if want.version > 0 {
			if err := a.manifests.SetVersion(want.version); err != nil {
				return err
			}
		}
	default:
		m, err := a.manifests.Save(raw)
		if err != nil {
			_ = a.link.Send(devicewire.TypeManifestApplied, devicewire.ManifestAppliedReport{
				Version: max(want.version, 0), Status: devicewire.ManifestFailed, Error: truncate(err.Error(), 500),
			})
			return nil // a bad manifest won't get better by retrying
		}
		a.log.Info("new manifest", "version", m.Version, "etag", m.ETag)
	}
	// Names changed through the app are in the authenticated manifest.
	// Apply them independently of whether the media can be downloaded.
	m := a.manifests.Current()
	if owner != "" && m != nil && m.Device.ID == a.o.Identity.ID() {
		home, homeValid := "", m.Config.Home == nil
		if m.Config.Home != nil && m.Config.Home.Valid() {
			raw, _ := json.Marshal(m.Config.Home)
			home = string(raw)
			homeValid = true
		}
		changed, err := a.state.Update(func(s *state.State) {
			if s.Claimed && s.OrgID == owner {
				if m.Device.Name != "" {
					s.Name = m.Device.Name
				}
				version := int64(0)
				if m.Config.HomeVersion != nil {
					version = *m.Config.HomeVersion
				}
				if homeValid && version >= s.HomeVersion {
					s.ManagedHome = home
					s.HomeVersion = version
				}
			}
		})
		if err != nil {
			return err
		}
		if changed {
			a.publishState()
		}
	}
	return a.apply(ctx)
}

// apply fetches the current manifest's assets, updates what plays and
// reports the result. Missing assets are retried later.
func (a *Agent) apply(ctx context.Context) error {
	m := a.manifests.Current()
	if m == nil {
		return nil
	}
	kick(a.resolveKick) // show what is cached already
	missing, errs := a.assets.Sync(ctx, m.Assets, assets.Source{Base: a.link.BaseURL(), Token: a.link.Token()})
	kick(a.resolveKick)
	a.checkDecoders(m)
	report := devicewire.ManifestAppliedReport{Version: m.Version, Status: devicewire.ManifestApplied}
	if len(missing) > 0 {
		report.Status, report.MissingAssets = devicewire.ManifestPartial, missing[:min(len(missing), 1000)]
		report.Error = truncate(errs[missing[0]].Error(), 500)
		a.log.Warn("some assets could not be fetched", "missing", len(missing), "first", report.Error)
	}
	if err := a.link.Send(devicewire.TypeManifestApplied, report); err != nil && !errors.Is(err, errOffline) {
		return err
	}
	if len(missing) > 0 {
		return errors.New("assets missing")
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// resolve works out what plays now and tells the player if it changed. It
// returns when that may next change.
func (a *Agent) resolve() time.Time {
	m := a.manifests.Current()
	now := time.Now()
	r := schedule.Resolve(m, now)
	p := playerapi.Program{
		Target: r.Target, ScheduleID: r.ScheduleID,
		Playlists: map[string]devicewire.ManifestPlaylist{}, Layouts: map[string]devicewire.ManifestLayout{},
		Widgets: map[string]devicewire.ManifestWidget{}, Assets: map[string]playerapi.Asset{},
	}
	if !r.Until.IsZero() {
		p.Until = &r.Until
	}
	if m != nil {
		p.ManifestVersion = m.Version
		p.Outputs = m.Outputs
		p.Playlists, p.Layouts, p.Widgets = m.Playlists, m.Layouts, m.Widgets
		for id, asset := range m.Assets {
			path, cached := a.assets.Path(asset)
			pa := playerapi.Asset{Kind: asset.Kind, Name: asset.Name, URL: a.o.PlayerURL + "/v1/player/assets/" + id, Cached: cached}
			if cached {
				pa.Path = path
			}
			p.Assets[id] = pa
		}
	}
	raw, _ := json.Marshal(p)
	a.mu.Lock()
	changed := string(raw) != a.programJSON
	a.program, a.programJSON = p, string(raw)
	a.mu.Unlock()
	if changed {
		a.publishPlayer(playerapi.EventProgram, p)
		a.publishState()
		kick(a.statusKick)
	}
	return r.Until
}

// programLoop re-resolves at every schedule boundary, and at least every
// minute (the clock may have been set meanwhile).
func (a *Agent) programLoop(ctx context.Context) {
	t := time.NewTimer(0)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.resolveKick:
		case <-t.C:
		}
		wait := time.Minute
		if until := a.resolve(); !until.IsZero() {
			wait = min(max(time.Until(until), 10*time.Millisecond), time.Minute)
		}
		t.Reset(wait)
	}
}

// recordPlays journals plays from the player.
func (a *Agent) recordPlays(events []devicewire.PlayEvent) error {
	unsynced := !a.o.Sys.NTPSynced()
	for _, e := range events {
		e.Seq, e.ClockUnsynced = 0, unsynced
		if _, err := a.journal.Append(e); err != nil {
			if errors.Is(err, pop.ErrFull) {
				a.mu.Lock()
				first := !a.journalFull
				a.journalFull = true
				a.mu.Unlock()
				if first {
					a.sendEvent(devicewire.LevelWarn, "pop.journal_full", map[string]any{"pending": a.journal.Len()})
				}
			}
			return err
		}
	}
	a.mu.Lock()
	a.journalFull = false
	a.mu.Unlock()
	if a.journal.Len() >= 100 {
		kick(a.popKick)
	}
	return nil
}

// popLoop sends journalled plays while online, one batch at a time.
func (a *Agent) popLoop(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	var batchSeq int64
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.popKick:
		case <-t.C:
		}
		for a.link.Online() && a.journal.Len() > 0 {
			events := a.journal.Pending(pop.BatchSize)
			batchSeq++
			if err := a.link.Send(devicewire.TypePopBatch, devicewire.PopBatch{BatchSeq: batchSeq, Events: events}); err != nil {
				break
			}
			select {
			case <-ctx.Done():
				return
			case <-a.acks:
			case <-time.After(30 * time.Second):
			}
			if a.journal.Acked() < events[len(events)-1].Seq {
				break // no ack: try again later
			}
		}
	}
}

const outputStatusTTL = 90 * time.Second

// telemetryLoop sends status when it changes (and each new session) and
// metrics every config.metrics_interval_s.
func (a *Agent) telemetryLoop(ctx context.Context) {
	a.mu.Lock()
	every := time.Duration(a.config.MetricsIntervalS) * time.Second
	a.mu.Unlock()
	metrics := time.NewTicker(every)
	defer metrics.Stop()
	var (
		last        devicewire.Status
		lastSent    time.Time
		lastSession int
	)
	for {
		select {
		case <-ctx.Done():
			return
		case <-metrics.C:
			if a.link.Online() {
				m := a.o.Sys.Metrics()
				m.CPUPct = min(max(m.CPUPct, 0), 100)
				_ = a.link.Send(devicewire.TypeMetrics, m)
			}
			a.mu.Lock()
			next := time.Duration(a.config.MetricsIntervalS) * time.Second
			a.mu.Unlock()
			if next != every && next > 0 {
				every = next
				metrics.Reset(every)
			}
			if time.Since(lastSent) >= 15*time.Minute {
				last = devicewire.Status{} // resend now and then
			}
		case <-a.statusKick:
		}
		if !a.link.Online() {
			last = devicewire.Status{}
			continue
		}
		a.mu.Lock()
		session := a.sessions
		a.mu.Unlock()
		if session != lastSession {
			last, lastSession = devicewire.Status{}, session
		}
		s := a.status()
		cmp := s
		cmp.Storage = nil
		// Nor is a new signal: it goes out with the next status.
		if cmp.Net != nil {
			n := *cmp.Net
			n.Signal = 0
			cmp.Net = &n
		}
		if reflect.DeepEqual(cmp, last) {
			continue
		}
		if err := a.link.Send(devicewire.TypeStatus, s); err == nil {
			last, lastSent = cmp, time.Now()
		}
	}
}

func (a *Agent) status() devicewire.Status {
	access := a.managementState()
	st := a.state.Get()
	_, canRecovery := a.o.Power.(hal.Recoverer)
	_, canReset := a.o.Power.(hal.FactoryResetter)
	a.mu.Lock()
	defer a.mu.Unlock()
	s := devicewire.Status{
		System: &devicewire.SystemStatus{
			ManagementUnlocked: access != nil && access.Unlocked,
			CanBootRecovery:    a.managementAPI != nil && canRecovery,
			CanFactoryReset:    st.Claimed && a.managementAPI != nil && a.o.FactoryReset && canReset,
			Power:              a.power, HomeVersion: st.HomeVersion,
		},
		Display:   &devicewire.DisplayStatus{On: a.displayOn},
		NTPSynced: a.o.Sys.NTPSynced(),
		Storage:   sysinfo.Storage(a.o.DataDir),
		Playing:   &devicewire.Playing{Kind: a.program.Target.Kind, Ref: a.program.Target.Ref},
	}
	if time.Since(a.outputsAt) <= outputStatusTTL {
		s.Display.Outputs = a.outputs
		for _, port := range a.outputs {
			if target, assigned := a.program.Outputs[port.Port]; port.Primary && assigned {
				s.Playing = &devicewire.Playing{Kind: target.Kind, Ref: target.Ref}
			}
		}
	}
	change := a.wifiChangeLocked()
	if a.ssid != "" || a.netLink.IP != "" || change != nil {
		s.Net = &devicewire.NetStatus{
			Interface: a.netLink.Interface, SSID: a.ssid, Signal: a.netLink.Signal, IP: a.netLink.IP,
			WifiChange: change,
		}
	}
	return s
}

// checkDecoders tells the cloud, once a boot, when the manifest has video
// this board can only decode in software (a missing firmware overlay, or a
// kernel without the codec driver): it plays, but may stutter.
func (a *Agent) checkDecoders(m *devicewire.Manifest) {
	a.mu.Lock()
	done := a.decodersChecked
	a.mu.Unlock()
	if done {
		return
	}
	video := false
	for _, as := range m.Assets {
		if as.Kind == "video" {
			video = true
			break
		}
	}
	if !video {
		return
	}
	a.mu.Lock()
	a.decodersChecked = true
	a.mu.Unlock()
	need := "h264"
	if strings.HasPrefix(a.o.Board, "rpi5") {
		need = "hevc"
	}
	have := a.o.Sys.HardwareDecoders()
	for _, c := range have {
		if c == need {
			return
		}
	}
	a.log.Warn("no hardware decoder for this board's video; playing in software", "codec", need, "decoders", have)
	a.sendEvent(devicewire.LevelWarn, "playback.software_decode", map[string]any{"codec": need, "board": a.o.Board, "decoders": have})
}
