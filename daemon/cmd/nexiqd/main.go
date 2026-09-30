// Command nexiqd is the NEXIQ device daemon: it holds the device's identity,
// keeps its link to the cloud, turns the manifest into what the player
// shows, and runs the setup network a phone uses to set the screen up.
//
//	nexiqd                   run (configured by the environment, below)
//	nexiqd identity [--json] print the device id and public key (for inventory)
//	nexiqd rauc post-install RAUC's post-install handler: put the new slot on trial
//	nexiqd system boot       (root, at boot) settle the update state for the booted slot
//	nexiqd system confirm    (root) mark the booted slot good once nexiqd found it healthy
//	nexiqd system deadline   (root, every minute) reboot a slot on trial that never confirmed
//	nexiqd recovery          in the recovery initramfs: keep the unit on the cloud
//	nexiqd version           print the version
//
// Environment:
//
//	NEXIQ_CLOUD_URL       wss://devices.<domain>/v1/connect (from the image's channel)
//	NEXIQ_DATA            data directory (/var/lib/nexiq)
//	NEXIQ_RUN_DIR         power flag directory (/run/nexiq)
//	NEXIQ_PLAYER_API      player API address (127.0.0.1:8090)
//	NEXIQ_SETUP_API       setup API address while the setup network is up (192.168.4.1:8080)
//	NEXIQ_WIFI_IFACE      Wi-Fi interface (wlan0)
//	NEXIQ_HAL             "fake" for hardware that only pretends (development, simulator)
//	NEXIQ_ALLOW_INSECURE  "1" to allow a ws:// cloud URL (development only)
//	NEXIQ_LOG_LEVEL       debug | info | warn | error (info)
//	NEXIQ_OTA_DIR         update state, written by root (/data/nexiq/ota)
//	NEXIQ_CACHE_MAX_BYTES media no manifest names may take this much (70% of free space)
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // schedules name IANA zones; don't depend on the image's zoneinfo

	"github.com/nexiq/signage/daemon/internal/agent"
	"github.com/nexiq/signage/daemon/internal/hal"
	"github.com/nexiq/signage/daemon/internal/hal/bluez"
	"github.com/nexiq/signage/daemon/internal/hal/fake"
	"github.com/nexiq/signage/daemon/internal/hal/netmgr"
	"github.com/nexiq/signage/daemon/internal/hal/power"
	"github.com/nexiq/signage/daemon/internal/identity"
	"github.com/nexiq/signage/daemon/internal/recovery"
	"github.com/nexiq/signage/daemon/internal/sdnotify"
	"github.com/nexiq/signage/daemon/internal/slot"
	"github.com/nexiq/signage/daemon/internal/sysinfo"
)

// version is stamped at build time with -ldflags "-X main.version=…".
var version = "dev"

func main() {
	os.Exit(cli(os.Args[1:], os.Stdout, os.Stderr))
}

func cli(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "identity":
			return identityCmd(args[1:], stdout, stderr)
		case "rauc":
			return raucCmd(args[1:], stdout, stderr)
		case "system":
			return systemCmd(args[1:], stderr)
		case "recovery":
			return recoveryCmd(stderr)
		case "version", "--version":
			_, _ = fmt.Fprintln(stdout, version)
			return 0
		default:
			_, _ = fmt.Fprintf(stderr, "usage: nexiqd [identity [--json] | rauc post-install | system boot|confirm|deadline | recovery | version]\n")
			return 2
		}
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: logLevel()})))
	if err := run(); err != nil {
		slog.Error("nexiqd stopped", "err", err)
		return 1
	}
	return 0
}

// identityCmd prints the device's id and public key, making the key if
// there is none yet (the factory reads it to register the unit).
func identityCmd(args []string, stdout, stderr io.Writer) int {
	id, err := identity.LoadOrCreate(envOr("NEXIQ_DATA", "/var/lib/nexiq"))
	if err != nil && !errors.Is(err, identity.ErrReplaced) {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if len(args) > 0 && args[0] == "--json" {
		_ = json.NewEncoder(stdout).Encode(map[string]string{"device_id": id.ID(), "public_key": id.PublicBase64()})
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "device_id  %s\npublic_key %s\n", id.ID(), id.PublicBase64())
	return 0
}

// raucCmd is RAUC's handler (system.conf [handlers]). It runs as root, from
// RAUC, with the install described in its environment.
//
//	NEXIQ_OTA_DIR  update state directory (/data/nexiq/ota)
func raucCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] != "post-install" {
		_, _ = fmt.Fprintln(stderr, "usage: nexiqd rauc post-install")
		return 2
	}
	store := slot.Store{Dir: envOr("NEXIQ_OTA_DIR", slot.DefaultDir)}
	t, err := slot.PostInstall(os.Getenv, store, time.Now())
	switch {
	case errors.Is(err, slot.ErrNoRootfsTarget):
		// A boot-region-only bundle: no slot changes, nothing to confirm.
		_, _ = fmt.Fprintln(stdout, "no root filesystem installed; nothing on trial")
		return 0
	case err != nil:
		// Without the trial record the new slot would be marked good on its
		// first boot, however it behaves: fail the install instead.
		_, _ = fmt.Fprintln(stderr, "nexiqd: recording the trial:", err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "slot %s (%s) is on trial until it confirms\n", t.Slot, t.Version)
	return 0
}

// systemCmd is the root side of the A/B health gate, run by systemd units
// (see internal/slot.System).
func systemCmd(args []string, stderr io.Writer) int {
	if len(args) != 1 {
		_, _ = fmt.Fprintln(stderr, "usage: nexiqd system boot|confirm|deadline|install")
		return 2
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: logLevel()})))
	sys := slot.System{
		Store:       slot.Store{Dir: envOr("NEXIQ_OTA_DIR", slot.DefaultDir)},
		Run:         slot.Exec{},
		Booted:      slot.BootedFromProc(),
		ConfirmFlag: filepath.Join(envOr("NEXIQ_RUN_DIR", "/run/nexiq"), "confirm"),
	}
	ctx := context.Background()
	step := args[0]
	var err error
	switch step {
	case "boot":
		err = sys.Boot(ctx)
	case "confirm":
		err = sys.Confirm(ctx)
	case "deadline":
		up := time.Duration((&sysinfo.Reader{Root: "/"}).Uptime()) * time.Second
		_, err = sys.Deadline(ctx, up)
	case "install":
		// nexiq-install.path: nexiqd asked for a bundle to be installed.
		runDir := envOr("NEXIQ_RUN_DIR", "/run/nexiq")
		err = slot.Installer{
			Run:       slot.Exec{},
			BundleDir: filepath.Join(envOr("NEXIQ_DATA", "/data/nexiq/daemon"), "ota"),
			Request:   filepath.Join(runDir, "install"),
			Status:    filepath.Join(runDir, "install-status.json"),
		}.Install(ctx)
	default:
		_, _ = fmt.Fprintln(stderr, "usage: nexiqd system boot|confirm|deadline|install")
		return 2
	}
	if err != nil {
		slog.Error("nexiqd system failed", "step", step, "err", err)
		return 1
	}
	return 0
}

// recoveryCmd runs in the recovery initramfs: every slot failed, and the
// unit stays reachable under its own identity (internal/recovery).
func recoveryCmd(stderr io.Writer) int {
	slog.SetDefault(slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: logLevel()})))
	cloudURL := os.Getenv("NEXIQ_CLOUD_URL")
	if cloudURL == "" {
		slog.Error("NEXIQ_CLOUD_URL is not set (the recovery init reads channel.env)")
		return 1
	}
	id, err := identity.LoadOrCreate(envOr("NEXIQ_DATA", "/var/lib/nexiq"))
	if err != nil && !errors.Is(err, identity.ErrReplaced) {
		slog.Error("device identity", "err", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	err = recovery.Run(ctx, recovery.Options{
		URL: cloudURL, AllowInsecure: os.Getenv("NEXIQ_ALLOW_INSECURE") == "1", Signer: id,
		BootID: (&sysinfo.Reader{Root: "/"}).BootID(), Version: version,
		Board: osRelease("/etc/os-release")["NEXIQ_BOARD"],
	})
	if err != nil {
		slog.Error("recovery link", "err", err)
		return 1
	}
	return 0
}

func run() error {
	dataDir := envOr("NEXIQ_DATA", "/var/lib/nexiq")
	cloudURL := os.Getenv("NEXIQ_CLOUD_URL")
	if cloudURL == "" {
		return errors.New("NEXIQ_CLOUD_URL is not set (the image's channel.env sets it)")
	}
	id, err := identity.LoadOrCreate(dataDir)
	if errors.Is(err, identity.ErrReplaced) {
		// The old key was moved aside; this is a new device to the cloud.
		slog.Error("the device key was unreadable; made a new identity (the screen must be claimed again)", "device_id", id.ID())
	} else if err != nil {
		return err
	}

	var (
		network    hal.Net
		pw         hal.Power
		updater    hal.Updater
		compatible string
		radio      hal.BLE = hal.NoBLE{}
	)
	if os.Getenv("NEXIQ_HAL") == "fake" {
		// NEXIQ_FAKE_OTA=<compatible> pretends to install updates.
		compatible = os.Getenv("NEXIQ_FAKE_OTA")
		fp := &fake.Power{Updates: compatible != ""}
		network, pw, updater = fake.NewNet("Venue-WiFi"), fp, fp
		slog.Warn("using fake hardware (NEXIQ_HAL=fake)")
	} else {
		runDir := envOr("NEXIQ_RUN_DIR", "/run/nexiq")
		network = &netmgr.NetMgr{Runner: netmgr.Exec{}, Iface: envOr("NEXIQ_WIFI_IFACE", "wlan0"), SecretDir: runDir}
		flags := power.Flags{Dir: runDir}
		pw, updater = flags, flags
		compatible = raucCompatible("/etc/rauc/system.conf")
		// Bluetooth setup when there's an adapter (ADR 0018); without one
		// the setup network is how phones set the screen up.
		if os.Getenv("NEXIQ_BLE") != "off" {
			if r, err := bluez.Open(slog.Default()); err != nil {
				slog.Info("no Bluetooth: setup uses the setup network", "err", err)
			} else {
				defer func() { _ = r.Close() }()
				radio = r
			}
		}
	}
	osr := osRelease("/etc/os-release")
	a, err := agent.New(agent.Options{
		DataDir: dataDir, CloudURL: cloudURL, AllowInsecure: os.Getenv("NEXIQ_ALLOW_INSECURE") == "1",
		Identity: id, Net: network, Power: pw, Sys: &sysinfo.Reader{Root: "/"},
		Updater: updater, OTADir: envOr("NEXIQ_OTA_DIR", slot.DefaultDir), Compatible: compatible,
		BLE: radio, GrantKeysPath: envOr("NEXIQ_BLE_GRANT_KEYS", "/etc/nexiq/setup-grant-keys"),
		Version: version, OSVersion: osr["VERSION_ID"], Board: osr["NEXIQ_BOARD"],
		Slot:        slot.BootedFromProc(),
		PlayerAddr:  envOr("NEXIQ_PLAYER_API", "127.0.0.1:8090"),
		SetupAddr:   envOr("NEXIQ_SETUP_API", hal.SetupAddress+":8080"),
		CacheBudget: cacheBudget(),
	})
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	slog.Info("nexiqd started", "version", version, "device_id", id.ID())
	sdnotify.Ready()
	go watchdog(ctx, a)

	err = <-done
	sdnotify.Stopping()
	return err
}

// watchdog pets systemd's watchdog while the agent's loop is alive, so a
// wedged daemon is restarted.
func watchdog(ctx context.Context, a *agent.Agent) {
	every := sdnotify.WatchdogInterval()
	if every <= 0 {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if a.Healthy() {
				sdnotify.Watchdog()
			}
		}
	}
}

// raucCompatible is the compatible in RAUC's system.conf ([system]
// compatible=…), or "" when there is none (no RAUC: no updates).
func raucCompatible(path string) string {
	f, err := os.Open(path) //nolint:gosec // G304: a fixed system path
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	section := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.Trim(line, "[]")
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && section == "system" && strings.TrimSpace(k) == "compatible" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// osRelease reads KEY=value pairs from an os-release file.
func osRelease(path string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(path) //nolint:gosec // G304: a fixed system path
	if err != nil {
		return out
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if ok && !strings.HasPrefix(k, "#") {
			out[k] = strings.Trim(v, `"'`)
		}
	}
	return out
}

func logLevel() slog.Level {
	var l slog.Level
	if err := l.UnmarshalText([]byte(envOr("NEXIQ_LOG_LEVEL", "info"))); err != nil {
		return slog.LevelInfo
	}
	return l
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// cacheBudget is NEXIQ_CACHE_MAX_BYTES, or 0 for the default.
func cacheBudget() int64 {
	n, err := strconv.ParseInt(os.Getenv("NEXIQ_CACHE_MAX_BYTES"), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}
