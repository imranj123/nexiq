// Package netmgr drives the network through NetworkManager's nmcli.
package netmgr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nexiq/signage/daemon/internal/hal"
)

// Deadlines: nmcli can hang on a wedged Wi-Fi driver, and the daemon must not.
const (
	QueryTimeout   = 15 * time.Second
	ConnectTimeout = 60 * time.Second
)

// APConnection is the setup network's NetworkManager profile.
const APConnection = "nexiq-ap"

// StationConnection is the venue network's NetworkManager profile.
const StationConnection = "nexiq-wifi"

// StagedConnection is a network being tried beside StationConnection.
const StagedConnection = "nexiq-wifi-next"

// Runner runs nmcli; tests replace it.
type Runner interface {
	Run(ctx context.Context, args ...string) ([]byte, error)
}

// Exec runs the real nmcli. Errors carry nmcli's stderr but never its
// arguments, which may include a passphrase.
type Exec struct{}

// Run implements Runner.
func (Exec) Run(ctx context.Context, args ...string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "nmcli", args...) //nolint:gosec // G204: fixed binary, argv only (no shell)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		op := ""
		if len(args) > 0 {
			op = args[0]
		}
		return out, fmt.Errorf("nmcli %s: %w (%s)", op, err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// NetMgr is hal.Net over NetworkManager.
type NetMgr struct {
	Runner Runner
	// Iface is the Wi-Fi interface (wlan0).
	Iface string
	// SecretDir holds the short-lived file that hands the setup network's
	// passphrase to nmcli, so it never appears on a command line.
	SecretDir string
}

// New returns a NetMgr for the real nmcli.
func New(iface, secretDir string) *NetMgr {
	return &NetMgr{Runner: Exec{}, Iface: iface, SecretDir: secretDir}
}

var _ hal.Net = (*NetMgr)(nil)

func (n *NetMgr) run(ctx context.Context, timeout time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return n.Runner.Run(ctx, args...)
}

// Scan implements hal.Net.
func (n *NetMgr) Scan(ctx context.Context) ([]hal.Network, error) {
	out, err := n.run(ctx, QueryTimeout, "-t", "-f", "SSID,SIGNAL,SECURITY", "device", "wifi", "list", "--rescan", "auto")
	if err != nil {
		return nil, fmt.Errorf("wifi scan: %w", err)
	}
	return ParseScan(string(out)), nil
}

// Join implements hal.Net. The screen keeps one station profile, rebuilt on
// each join with its security spelled out: "device wifi connect" guesses it
// from the scan cache, and on a Pi fresh off the setup network it failed with
// "key-mgmt: property is missing" on a network it had just joined. The
// passphrase reaches nmcli in a private file, never on a command line, and
// NetworkManager stores it (root-only keyfiles on the data partition) so the
// screen rejoins after a reboot.
func (n *NetMgr) Join(ctx context.Context, ssid, psk string, hidden bool) error {
	_, _ = n.run(ctx, QueryTimeout, "connection", "down", APConnection)
	_, _ = n.run(ctx, QueryTimeout, "connection", "delete", StationConnection)
	return n.connect(ctx, StationConnection, true, ssid, psk, hidden)
}

// StageJoin implements hal.Net: the new network gets its own profile, with
// autoconnect off until CommitJoin, so a reboot mid-change comes back on
// the saved network.
func (n *NetMgr) StageJoin(ctx context.Context, ssid, psk string, hidden bool) error {
	_, _ = n.run(ctx, QueryTimeout, "connection", "down", APConnection)
	_, _ = n.run(ctx, QueryTimeout, "connection", "delete", StagedConnection)
	return n.connect(ctx, StagedConnection, false, ssid, psk, hidden)
}

// CommitJoin implements hal.Net: the staged profile replaces the saved one.
func (n *NetMgr) CommitJoin(ctx context.Context) error {
	_, _ = n.run(ctx, QueryTimeout, "connection", "delete", StationConnection)
	if _, err := n.run(ctx, QueryTimeout, "connection", "modify", StagedConnection,
		"connection.id", StationConnection, "connection.autoconnect", "yes"); err != nil {
		return fmt.Errorf("wifi commit: %w", err)
	}
	return nil
}

// RollbackJoin implements hal.Net.
func (n *NetMgr) RollbackJoin(ctx context.Context) error {
	_, _ = n.run(ctx, QueryTimeout, "connection", "down", StagedConnection)
	_, _ = n.run(ctx, QueryTimeout, "connection", "delete", StagedConnection)
	if _, err := n.run(ctx, ConnectTimeout, "connection", "up", StationConnection); err != nil {
		return fmt.Errorf("wifi rollback: %w", err)
	}
	return nil
}

// connect adds a station profile with its security spelled out and brings
// it up.
func (n *NetMgr) connect(ctx context.Context, name string, autoconnect bool, ssid, psk string, hidden bool) error {
	auto := "no"
	if autoconnect {
		auto = "yes"
	}
	args := []string{
		"connection", "add", "type", "wifi", "ifname", n.Iface,
		"con-name", name, "autoconnect", auto, "ssid", ssid,
	}
	if hidden {
		args = append(args, "802-11-wireless.hidden", "yes")
	}
	if psk != "" {
		args = append(args, "wifi-sec.key-mgmt", "wpa-psk")
	}
	if _, err := n.run(ctx, QueryTimeout, args...); err != nil {
		return fmt.Errorf("wifi join: %w", err)
	}
	up := []string{"connection", "up", name}
	if psk != "" {
		file, err := n.secretFile(psk)
		if err != nil {
			return fmt.Errorf("wifi join: %w", err)
		}
		defer func() { _ = os.Remove(file) }()
		up = append(up, "passwd-file", file)
	}
	if _, err := n.run(ctx, ConnectTimeout, up...); err != nil {
		return fmt.Errorf("wifi join: %w", err)
	}
	return nil
}

// secretFile writes a passwd-file for nmcli holding a Wi-Fi passphrase. The
// caller removes it.
func (n *NetMgr) secretFile(psk string) (string, error) {
	f, err := os.CreateTemp(n.SecretDir, ".wifi-secret-*")
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString("802-11-wireless-security.psk:" + psk + "\n"); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return filepath.Clean(f.Name()), nil
}

// Connected implements hal.Net.
func (n *NetMgr) Connected(ctx context.Context) (string, error) {
	out, err := n.run(ctx, QueryTimeout, "-t", "-f", "ACTIVE,SSID", "device", "wifi")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(out), "\n") {
		if parts := SplitTerse(strings.TrimSpace(line)); len(parts) >= 2 && parts[0] == "yes" {
			return parts[1], nil
		}
	}
	return "", nil
}

// Link implements hal.Net. The signal is nmcli's 0-100 for the active
// network; the address is the interface's first IPv4 one, without its prefix.
func (n *NetMgr) Link(ctx context.Context) (hal.NetLink, error) {
	l := hal.NetLink{Interface: n.Iface}
	out, err := n.run(ctx, QueryTimeout, "-t", "-f", "ACTIVE,SIGNAL,SSID", "device", "wifi")
	if err != nil {
		return l, err
	}
	for _, line := range strings.Split(string(out), "\n") {
		if parts := SplitTerse(strings.TrimSpace(line)); len(parts) >= 3 && parts[0] == "yes" {
			l.Signal, _ = strconv.Atoi(parts[1])
			l.SSID = parts[2]
			break
		}
	}
	if l.SSID == "" {
		return l, nil
	}
	if out, err := n.run(ctx, QueryTimeout, "-t", "-g", "IP4.ADDRESS", "device", "show", n.Iface); err == nil {
		first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
		l.IP, _, _ = strings.Cut(first, "/")
	}
	return l, nil
}

// StartAP implements hal.Net: a WPA2 (RSN, CCMP) access point at
// hal.SetupAddress. The passphrase is not saved in the profile; it is handed
// to nmcli in a private file when the network is brought up.
func (n *NetMgr) StartAP(ctx context.Context, ssid, psk string) error {
	if len(psk) < 8 || len(psk) > 63 {
		return errors.New("setup network: the passphrase must be 8 to 63 characters")
	}
	_ = n.StopAP(ctx)
	if _, err := n.run(ctx, QueryTimeout, "connection", "add", "type", "wifi", "ifname", n.Iface,
		"con-name", APConnection, "autoconnect", "no", "ssid", ssid,
		"802-11-wireless.mode", "ap", "802-11-wireless.band", "bg",
		"ipv4.method", "shared", "ipv4.addresses", hal.SetupAddress+"/24", "ipv6.method", "disabled",
		"wifi-sec.key-mgmt", "wpa-psk", "wifi-sec.proto", "rsn", "wifi-sec.pairwise", "ccmp", "wifi-sec.group", "ccmp",
		"wifi-sec.psk-flags", "2"); err != nil {
		return fmt.Errorf("setup network: %w", err)
	}
	secret, err := n.secretFile(psk)
	if err != nil {
		return fmt.Errorf("setup network: %w", err)
	}
	defer func() { _ = os.Remove(secret) }()
	if _, err := n.run(ctx, ConnectTimeout, "connection", "up", APConnection, "passwd-file", secret); err != nil {
		return fmt.Errorf("setup network: %w", err)
	}
	return nil
}

// StopAP implements hal.Net.
func (n *NetMgr) StopAP(ctx context.Context) error {
	_, _ = n.run(ctx, QueryTimeout, "connection", "down", APConnection)
	_, _ = n.run(ctx, QueryTimeout, "connection", "delete", APConnection)
	return nil
}

// ParseScan reads `nmcli -t -f SSID,SIGNAL,SECURITY device wifi list`,
// dropping hidden networks and repeated SSIDs (nmcli lists the strongest
// first).
func ParseScan(out string) []hal.Network {
	nets := []hal.Network{}
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := SplitTerse(line)
		if len(parts) < 3 || parts[0] == "" || seen[parts[0]] {
			continue
		}
		seen[parts[0]] = true
		sig, _ := strconv.Atoi(parts[1])
		nets = append(nets, hal.Network{SSID: parts[0], Signal: sig, Security: parts[2]})
	}
	return nets
}

// SplitTerse splits one line of nmcli terse output on unescaped colons
// (nmcli writes a ':' inside a field as '\:').
func SplitTerse(line string) []string {
	var fields []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line):
			i++
			cur.WriteByte(line[i])
		case line[i] == ':':
			fields = append(fields, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(line[i])
		}
	}
	return append(fields, cur.String())
}
