package netmgr_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/nexiq/signage/daemon/internal/hal"
	"github.com/nexiq/signage/daemon/internal/hal/netmgr"
)

// recorder answers nmcli calls and remembers them.
type recorder struct {
	mu      sync.Mutex
	calls   [][]string
	secrets []string // the passwd-file contents seen at "connection up"
	answer  func(args []string) ([]byte, error)
}

func (r *recorder) Run(_ context.Context, args ...string) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, args)
	for i, a := range args {
		if a == "passwd-file" && i+1 < len(args) {
			b, _ := os.ReadFile(args[i+1])
			r.secrets = append(r.secrets, string(b))
		}
	}
	if r.answer != nil {
		return r.answer(args)
	}
	return nil, nil
}

func TestParseScan(t *testing.T) {
	out := "Venue\\:Guest:80:WPA2\nOffice:40:WPA3\n:30:WPA2\nVenue\\:Guest:20:WPA2\n\n"
	got := netmgr.ParseScan(out)
	want := []hal.Network{{SSID: "Venue:Guest", Signal: 80, Security: "WPA2"}, {SSID: "Office", Signal: 40, Security: "WPA3"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %+v", got)
	}
}

func TestTheSetupNetworkKeepsItsPassphraseOffTheCommandLine(t *testing.T) {
	r := &recorder{}
	n := &netmgr.NetMgr{Runner: r, Iface: "wlan0", SecretDir: t.TempDir()}
	if err := n.StartAP(context.Background(), "NEXIQ-7KQ4", "S3CRETPASS12"); err != nil {
		t.Fatal(err)
	}
	var added, up bool
	for _, c := range r.calls {
		line := strings.Join(c, " ")
		if strings.Contains(line, "S3CRETPASS12") {
			t.Fatalf("the passphrase is on a command line: %s", line)
		}
		if strings.HasPrefix(line, "connection add") {
			added = strings.Contains(line, "ipv4.addresses 192.168.4.1/24") && strings.Contains(line, "wifi-sec.key-mgmt wpa-psk") &&
				strings.Contains(line, "802-11-wireless.mode ap") && strings.Contains(line, "ssid NEXIQ-7KQ4")
		}
		if strings.HasPrefix(line, "connection up nexiq-ap passwd-file") {
			up = true
		}
	}
	if !added || !up || len(r.secrets) != 1 || r.secrets[0] != "802-11-wireless-security.psk:S3CRETPASS12\n" {
		t.Fatalf("calls %v secrets %q", r.calls, r.secrets)
	}
	entries, _ := os.ReadDir(n.SecretDir)
	if len(entries) != 0 {
		t.Fatalf("the secret file was left behind: %v", entries)
	}
	if err := n.StartAP(context.Background(), "X", "short"); err == nil {
		t.Fatal("a 5-character passphrase was accepted")
	}
}

func TestJoinAndConnected(t *testing.T) {
	failUp := false
	r := &recorder{answer: func(args []string) ([]byte, error) {
		if strings.Join(args, " ") == "-t -f ACTIVE,SSID device wifi" {
			return []byte("no:Other\nyes:Venue\\:Guest\n"), nil
		}
		if failUp && len(args) > 2 && args[1] == "up" && args[2] == netmgr.StationConnection {
			return nil, errors.New("no network")
		}
		return nil, nil
	}}
	n := &netmgr.NetMgr{Runner: r, Iface: "wlan0", SecretDir: t.TempDir()}
	ctx := context.Background()
	if err := n.Join(ctx, "Venue:Guest", "hunter22", true); err != nil {
		t.Fatal(err)
	}
	// Its own profile, rebuilt each time with the security spelled out. On a
	// Pi, "device wifi connect" guessed from a stale scan and failed with
	// "key-mgmt: property is missing" on a network it had just joined.
	want := []string{
		"connection down nexiq-ap",
		"connection delete nexiq-wifi",
		"connection add type wifi ifname wlan0 con-name nexiq-wifi autoconnect yes ssid Venue:Guest 802-11-wireless.hidden yes wifi-sec.key-mgmt wpa-psk",
		"connection up nexiq-wifi passwd-file",
	}
	if len(r.calls) != len(want) {
		t.Fatalf("calls %v", r.calls)
	}
	for i, c := range r.calls {
		if line := strings.Join(c, " "); !strings.HasPrefix(line, want[i]) || strings.Contains(line, "hunter22") {
			t.Fatalf("call %d: %s, want %s (and no passphrase)", i, line, want[i])
		}
	}
	if len(r.secrets) != 1 || r.secrets[0] != "802-11-wireless-security.psk:hunter22\n" {
		t.Fatalf("secrets %q", r.secrets)
	}

	failUp = true
	if err := n.Join(ctx, "Open Cafe", "", false); err == nil {
		t.Fatal("a failed join reported success")
	}
	open := strings.Join(r.calls[len(r.calls)-2], " ")
	if open != "connection add type wifi ifname wlan0 con-name nexiq-wifi autoconnect yes ssid Open Cafe" {
		t.Fatalf("open network: %s", open)
	}
	if up := r.calls[len(r.calls)-1]; len(up) != 3 {
		t.Fatalf("an open network got a password file: %v", up)
	}
	if ssid, err := n.Connected(ctx); err != nil || ssid != "Venue:Guest" {
		t.Fatalf("connected: %q %v", ssid, err)
	}
}

func TestLinkReadsTheSignalAndAddress(t *testing.T) {
	// For the screen's status: device details showed "—" for signal and
	// address because the status carried the SSID alone.
	r := &recorder{answer: func(args []string) ([]byte, error) {
		switch strings.Join(args, " ") {
		case "-t -f ACTIVE,SIGNAL,SSID device wifi":
			return []byte("no:40:Other\nyes:78:Venue\\:Guest\n"), nil
		case "-t -g IP4.ADDRESS device show wlan0":
			return []byte("192.168.1.8/24\n"), nil
		}
		return nil, errors.New("unexpected " + strings.Join(args, " "))
	}}
	n := &netmgr.NetMgr{Runner: r, Iface: "wlan0", SecretDir: t.TempDir()}
	l, err := n.Link(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := (hal.NetLink{Interface: "wlan0", SSID: "Venue:Guest", Signal: 78, IP: "192.168.1.8"}); l != want {
		t.Fatalf("link %+v, want %+v", l, want)
	}

	// Not on Wi-Fi: no SSID or signal, and no address to report.
	off := &netmgr.NetMgr{Runner: &recorder{answer: func([]string) ([]byte, error) { return []byte("no:40:Other\n"), nil }}, Iface: "wlan0"}
	if l, err := off.Link(context.Background()); err != nil || l != (hal.NetLink{Interface: "wlan0"}) {
		t.Fatalf("offline link %+v %v", l, err)
	}
}

// A change of network never deletes the saved one before the new one is
// kept: a wrong password used to leave a screen with no Wi-Fi at all.
func TestStageCommitAndRollBack(t *testing.T) {
	r := &recorder{}
	n := &netmgr.NetMgr{Runner: r, Iface: "wlan0", SecretDir: t.TempDir()}
	ctx := context.Background()
	if err := n.StageJoin(ctx, "Venue-5G", "hunter22", false); err != nil {
		t.Fatal(err)
	}
	if err := n.CommitJoin(ctx); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"connection down nexiq-ap",
		"connection delete nexiq-wifi-next",
		"connection add type wifi ifname wlan0 con-name nexiq-wifi-next autoconnect no ssid Venue-5G wifi-sec.key-mgmt wpa-psk",
		"connection up nexiq-wifi-next passwd-file",
		"connection delete nexiq-wifi",
		"connection modify nexiq-wifi-next connection.id nexiq-wifi connection.autoconnect yes",
	}
	check := func(want []string) {
		t.Helper()
		if len(r.calls) != len(want) {
			t.Fatalf("calls %v", r.calls)
		}
		for i, c := range r.calls {
			if line := strings.Join(c, " "); !strings.HasPrefix(line, want[i]) || strings.Contains(line, "hunter22") {
				t.Fatalf("call %d: %s, want %s (and no passphrase)", i, line, want[i])
			}
		}
	}
	check(want)
	for i, c := range r.calls[:4] {
		if strings.Join(c, " ") == "connection delete nexiq-wifi" {
			t.Fatalf("call %d deleted the saved network before the new one was kept", i)
		}
	}

	r.calls = nil
	if err := n.RollbackJoin(ctx); err != nil {
		t.Fatal(err)
	}
	check([]string{
		"connection down nexiq-wifi-next",
		"connection delete nexiq-wifi-next",
		"connection up nexiq-wifi",
	})
}
