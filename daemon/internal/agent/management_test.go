package agent

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nexiq/signage/daemon/internal/management"
	"github.com/nexiq/signage/daemon/internal/setup"
	"github.com/nexiq/signage/daemon/internal/state"
	"github.com/nexiq/signage/protocol/devicewire"
)

func TestManagementSeparatesTrustedShellFromLoopbackContent(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keys := filepath.Join(t.TempDir(), "keys")
	if err := os.WriteFile(keys, []byte("test "+base64.StdEncoding.EncodeToString(public)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runtimeDir, err := os.MkdirTemp("/tmp", "nexiq-agent-mgmt-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })
	r := newRig(t, "Venue-WiFi", func(o *Options) {
		o.ManagementDir = runtimeDir
		o.ManagementUID = uint32(os.Geteuid())
		o.GrantKeysPath = keys
		o.FactoryReset = true
	})
	socket := filepath.Join(runtimeDir, "management.sock")
	eventually(t, "private management socket", func() bool { _, err := os.Stat(socket); return err == nil })
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 10 * time.Second}
	request := func(path, body, token string) (int, []byte) {
		t.Helper()
		q, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "http://localhost"+path, strings.NewReader(body))
		if token != "" {
			q.Header.Set("Authorization", "Bearer "+token)
		}
		response, err := client.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		raw, _ := io.ReadAll(response.Body)
		return response.StatusCode, raw
	}
	if code, body := request("/v1/player/frame", `{}`, ""); code != 204 {
		t.Fatalf("trusted boot frame: %d %s", code, body)
	}
	if code, _ := call(t, http.MethodPost, r.player.URL+"/v1/player/frame", "", `{}`); code != 403 {
		t.Fatalf("content forged UI health: %d", code)
	}
	output := `{"port":"HDMI-A-1","connected":true,"primary":true,"active_mode":"1920 × 1080 · 60 Hz"}`
	if code, body := request("/v1/player/outputs", "["+output+"]", ""); code != 204 {
		t.Fatalf("trusted display inventory: %d %s", code, body)
	}
	if code, _ := request("/v1/player/outputs", "["+output+","+output+"]", ""); code != 400 {
		t.Fatalf("duplicate port accepted: %d", code)
	}
	if code, _ := call(t, http.MethodPost, r.player.URL+"/v1/player/outputs", "", "[]"); code != 403 {
		t.Fatalf("content forged HDMI telemetry: %d", code)
	}
	if got := r.agent.status().Display.Outputs; len(got) != 1 || got[0].ActiveMode != "1920 × 1080 · 60 Hz" {
		t.Fatalf("display status dropped the inventory: %+v", got)
	}
	r.agent.mu.Lock()
	r.agent.outputsAt = time.Now().Add(-2 * outputStatusTTL)
	r.agent.mu.Unlock()
	if got := r.agent.status().Display.Outputs; len(got) != 0 {
		t.Fatalf("display status retained a stopped shell's inventory: %+v", got)
	}
	if code, body := request("/v1/player/network-setup", `{}`, ""); code != 204 {
		t.Fatalf("trusted bootstrap AP: %d %s", code, body)
	}
	if code, body := request("/v1/player/setup", `{"region":"US","done":true}`, ""); code != 200 {
		t.Fatalf("trusted first-run setup: %d %s", code, body)
	}
	session := r.cloud.Next()
	session.Send(devicewire.TypeClaimed, devicewire.Claimed{Org: devicewire.Org{ID: "org_1", Name: "Acme"}, DeviceName: "Lobby"})
	eventually(t, "claimed management binding", func() bool { return r.state().Claimed })
	if code, body := request("/v1/player/outputs", "["+output+"]", ""); code != 204 {
		t.Fatalf("refreshed display inventory: %d %s", code, body)
	}
	resultIdentify := devicewire.CommandResult{Status: devicewire.CommandSucceeded}
	r.agent.run(devicewire.Command{Name: devicewire.CommandIdentify, Args: json.RawMessage(`{"output":"HDMI-A-2"}`)}, &resultIdentify)()
	if resultIdentify.Status != devicewire.CommandFailed || r.state().IdentifyUntil != nil {
		t.Fatalf("inactive output changed Identify: %+v", resultIdentify)
	}
	resultIdentify.Status = devicewire.CommandSucceeded
	r.agent.run(devicewire.Command{Name: devicewire.CommandIdentify, Args: json.RawMessage(`{"output":"HDMI-A-1"}`)}, &resultIdentify)()
	if resultIdentify.Status != devicewire.CommandSucceeded || r.state().IdentifyPort != "HDMI-A-1" {
		t.Fatalf("active output was not identified: %+v", resultIdentify)
	}
	secondary := `{"port":"HDMI-A-2","connected":true,"primary":false,"active_mode":"1280 × 720 · 60 Hz"}`
	if code, body := request("/v1/player/outputs", "["+output+","+secondary+"]", ""); code != 204 {
		t.Fatalf("second output inventory: %d %s", code, body)
	}
	keyResult := func(key, port string) string {
		args, _ := json.Marshal(map[string]string{"key": key, "output": port})
		result := devicewire.CommandResult{Status: devicewire.CommandSucceeded}
		r.agent.run(devicewire.Command{Name: devicewire.CommandKey, Args: args}, &result)()
		return result.Status
	}
	if got := keyResult("left", "HDMI-A-2"); got != devicewire.CommandFailed {
		t.Fatalf("mirrored secondary accepted a key: %s", got)
	}
	secondary = strings.TrimSuffix(secondary, "}") + `,"worker":"presenting"}`
	if code, body := request("/v1/player/outputs", "["+output+","+secondary+"]", ""); code != 204 {
		t.Fatalf("independent output inventory: %d %s", code, body)
	}
	r.agent.mu.Lock()
	r.agent.program.Outputs = devicewire.OutputAssignments{"HDMI-A-2": {Kind: devicewire.TargetNone}}
	r.agent.mu.Unlock()
	if got := keyResult("left", "HDMI-A-2"); got != devicewire.CommandAccepted {
		t.Fatalf("independent output refused a key: %s", got)
	}
	if got := keyResult("settings", "HDMI-A-2"); got != devicewire.CommandFailed {
		t.Fatalf("independent output accepted a system key: %s", got)
	}
	if code, body := request("/v1/player/outputs", "["+output+"]", ""); code != 204 {
		t.Fatalf("disconnected output inventory: %d %s", code, body)
	}
	if got := keyResult("left", "HDMI-A-2"); got != devicewire.CommandFailed {
		t.Fatalf("disconnected output accepted a key: %s", got)
	}
	if !r.state().CanBootRecovery {
		t.Fatal("managed device did not advertise recovery")
	}
	if code, _ := request("/v1/player/power", `{"action":"recovery"}`, ""); code != 403 {
		t.Fatalf("locked shell reached recovery: %d", code)
	}
	if code, _ := call(t, http.MethodPost, r.player.URL+"/v1/player/power", "", `{"action":"reboot"}`); code != 403 {
		t.Fatalf("loopback content power: %d", code)
	}
	if code, _ := request("/v1/player/setup", `{"region":"GB"}`, ""); code != 403 {
		t.Fatalf("claimed settings without authorization: %d", code)
	}
	for _, authorization := range []string{"management", ""} {
		session.Send(devicewire.TypeOtaOffer, devicewire.OtaOffer{OfferID: "manual-locked", Version: "1.0.1", Channel: "dev", Compatible: "nexiq-signage-rpi4_64", Bundle: devicewire.Bundle{SHA256: strings.Repeat("a", 64), Size: 1}, Mandatory: true, Authorization: authorization})
		var rejection devicewire.OtaState
		session.Expect(devicewire.TypeOtaState, &rejection)
		if rejection.Phase != "failed" || rejection.ErrorCode != "management_required" {
			t.Fatalf("manual update bypass: %+v", rejection)
		}
	}
	code, raw := request("/v1/management/challenge", `{}`, "")
	if code != 200 {
		t.Fatalf("challenge: %d %s", code, raw)
	}
	var challenge management.Challenge
	if err := json.Unmarshal(raw, &challenge); err != nil {
		t.Fatal(err)
	}
	grant := management.Grant{V: 1, KeyID: "test", Type: "management", Device: r.id.ID(), Organization: "org_1", Nonce: challenge.Nonce, Subject: "owner", Role: "owner", Expires: time.Now().Add(time.Minute).Unix()}
	payload, _ := json.Marshal(grant)
	approval := base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(private, payload))
	args, _ := json.Marshal(map[string]string{"grant": approval})
	var result devicewire.CommandResult
	r.agent.run(devicewire.Command{Name: devicewire.CommandReboot}, &result)()
	if result.Status != devicewire.CommandFailed {
		t.Fatal("locked cloud command bypassed management")
	}
	for _, command := range []devicewire.Command{
		{Name: devicewire.CommandDisplayMode, Args: json.RawMessage(`{"action":"test","output":"HDMI-A-1","mode":"720p"}`), ExpiresAt: time.Now().Add(2 * time.Second)},
		{Name: devicewire.CommandFactoryReset, Args: json.RawMessage(`{"confirm":"erase-display"}`)},
	} {
		denied := devicewire.CommandResult{Status: devicewire.CommandSucceeded}
		r.agent.run(command, &denied)()
		if denied.Status != devicewire.CommandFailed {
			t.Fatalf("locked protected control: %+v", denied)
		}
	}
	result = devicewire.CommandResult{Status: devicewire.CommandSucceeded}
	r.agent.run(devicewire.Command{Name: devicewire.CommandManagementApprove, Args: args}, &result)()
	if result.Status != devicewire.CommandSucceeded {
		t.Fatalf("phone approval: %+v", result)
	}
	code, raw = request("/v1/management/session", `{}`, "")
	if code != 200 {
		t.Fatalf("private approval claim: %d %s", code, raw)
	}
	var unlocked struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &unlocked); err != nil {
		t.Fatal(err)
	}
	for _, expires := range []time.Time{{}, time.Now().Add(time.Minute)} {
		rejected := devicewire.CommandResult{Status: devicewire.CommandSucceeded}
		r.agent.run(devicewire.Command{Name: devicewire.CommandDisplayMode, Args: json.RawMessage(`{"action":"test"}`), ExpiresAt: expires}, &rejected)()
		if rejected.Status != devicewire.CommandFailed {
			t.Fatalf("non-live mode accepted: %+v", rejected)
		}
	}
	accepted := devicewire.CommandResult{Status: devicewire.CommandSucceeded}
	r.agent.run(devicewire.Command{CommandID: "cmd_mode1", Name: devicewire.CommandDisplayMode, Args: json.RawMessage(`{"action":"test","output":"HDMI-A-1","mode":"720p","request_id":"forged"}`), ExpiresAt: time.Now().Add(2 * time.Second)}, &accepted)()
	if accepted.Status != devicewire.CommandAccepted {
		t.Fatalf("live authorized mode: %+v", accepted)
	}
	const homeEdit = `{"version":2,"preferences":{"show_home":false,"show_top_shelf":false,"tiles":["settings"]}}`
	if code, _ := request("/v1/player/home", homeEdit, ""); code != 403 {
		t.Fatalf("locked shell changed Home: %d", code)
	}
	if code, _ := call(t, http.MethodPost, r.player.URL+"/v1/player/home", "", homeEdit); code != 403 {
		t.Fatalf("loopback content changed Home: %d", code)
	}
	_, err = r.agent.state.Update(func(s *state.State) {
		s.ManagedHome = `{"show_home":true,"show_top_shelf":false,"tiles":["settings"]}`
		s.HomeVersion = 2
	})
	if err != nil {
		t.Fatal(err)
	}
	q, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "http://localhost/v1/player/home", strings.NewReader(homeEdit))
	if err != nil {
		t.Fatal(err)
	}
	q.Header.Set("Authorization", "Bearer "+unlocked.Token)
	resultStatus := make(chan int, 1)
	go func() {
		resp, err := client.Do(q)
		if err != nil {
			resultStatus <- 0
			return
		}
		_ = resp.Body.Close()
		resultStatus <- resp.StatusCode
	}()
	var edit devicewire.HomePreferencesSet
	envelope := session.Expect(devicewire.TypeHomePreferencesSet, &edit)
	if edit.Version != 2 || edit.OrganizationID != "org_1" || edit.Preferences.ShowHome || !r.state().Home.ShowHome {
		t.Fatalf("pending Home edit changed the confirmed state: %+v", edit)
	}
	session.Reply(devicewire.NewULID(), devicewire.TypeHomePreferencesResult, devicewire.HomePreferencesResult{Status: devicewire.HomeSaved, Version: 3})
	session.Reply(envelope.ID, devicewire.TypeHomePreferencesResult, devicewire.HomePreferencesResult{Status: devicewire.HomeSaved, Version: 3})
	if code := <-resultStatus; code != 204 || r.state().Home.ShowHome || r.state().Home.Version != 3 {
		t.Fatalf("confirmed Home was not applied: %d %+v", code, r.state().Home)
	}
	if code, body := request("/v1/player/setup", `{"region":"GB"}`, unlocked.Token); code != 200 {
		t.Fatalf("authorized settings: %d %s", code, body)
	}
	if code, body := request("/v1/management/pin", `{"pin":"24681357"}`, unlocked.Token); code != 204 {
		t.Fatalf("owner sets PIN: %d %s", code, body)
	}
	status := r.state().Management
	if status == nil || !status.Required || !status.Unlocked || !status.PINConfigured {
		t.Fatalf("management UI state: %+v", status)
	}
	state, _ := json.Marshal(r.state())
	if strings.Contains(string(state), unlocked.Token) || strings.Contains(string(state), "24681357") {
		t.Fatal("credential leaked into player state")
	}

	// A transport PIN, even during an unlocked management session, must not
	// authorize content/another phone to change configuration or install updates.
	if err := r.agent.enterSetup(context.Background(), true); err != nil && !errors.Is(err, errSetupOn) {
		t.Fatal(err)
	}
	r.agent.mu.Lock()
	setupPIN := r.agent.setupPIN
	r.agent.mu.Unlock()
	local := func(method, path, body, token string) (int, []byte) {
		return call(t, method, r.setup.URL+path, token, body)
	}
	openPhone := func() string {
		code, raw := local(http.MethodPost, "/v1/session", `{"pin":"`+setupPIN+`"}`, "")
		if code != 200 {
			t.Fatalf("setup session: %d %s", code, raw)
		}
		var session struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(raw, &session); err != nil {
			t.Fatal(err)
		}
		return session.Token
	}
	phone, content := openPhone(), openPhone()
	for _, token := range []string{phone, content} {
		if code, _ := local(http.MethodPost, "/v1/ota/uploads", `{}`, token); code != 403 {
			t.Fatalf("setup PIN bypassed update authorization: %d", code)
		}
		if code, _ := local(http.MethodPost, "/v1/provision", `{"timezone":"UTC"}`, token); code != 403 {
			t.Fatalf("setup PIN bypassed configuration: %d", code)
		}
	}
	if err := (*ownerBackend)(r.agent).ChangeWifi(context.Background(), setup.Wifi{SSID: "Venue"}, ""); err == nil {
		t.Fatal("BLE owner access bypassed management")
	}
	code, raw = local(http.MethodPost, "/v1/management/challenge", `{}`, phone)
	if code != 200 {
		t.Fatalf("phone challenge: %d %s", code, raw)
	}
	var phoneChallenge setup.ManagementInfo
	if err := json.Unmarshal(raw, &phoneChallenge); err != nil {
		t.Fatal(err)
	}
	grant.Nonce = phoneChallenge.Nonce
	payload, _ = json.Marshal(grant)
	proof := base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(private, payload))
	body, _ := json.Marshal(map[string]string{"grant": proof})
	if code, raw := local(http.MethodPost, "/v1/management/approve", string(body), phone); code != 204 || len(raw) != 0 {
		t.Fatalf("phone approval: %d %s", code, raw)
	}
	if code, _ := local(http.MethodPost, "/v1/ota/uploads", `{}`, phone); code != 400 {
		t.Fatalf("approved phone did not reach upload validation: %d", code)
	}
	if code, _ := local(http.MethodPost, "/v1/ota/uploads", `{}`, content); code != 403 {
		t.Fatalf("other setup session inherited approval: %d", code)
	}
	if code, _ := request("/v1/management/lock", `{}`, ""); code != 204 {
		t.Fatal("could not lock")
	}
	if code, _ := local(http.MethodPost, "/v1/ota/uploads", `{}`, phone); code != 403 {
		t.Fatalf("lock did not revoke phone setup upgrade: %d", code)
	}
	if code, _ := request("/v1/player/power", `{"action":"reboot"}`, unlocked.Token); code != 403 {
		t.Fatal("locked bearer retained power authority")
	}
	code, raw = request("/v1/management/unlock-pin", `{"pin":"24681357"}`, "")
	if code != 200 {
		t.Fatalf("offline PIN: %d %s", code, raw)
	}
	if err := json.Unmarshal(raw, &unlocked); err != nil {
		t.Fatal(err)
	}
	if code, body := request("/v1/player/power", `{"action":"reboot"}`, unlocked.Token); code != 204 {
		t.Fatalf("authorized power: %d %s", code, body)
	}
	eventually(t, "authorized reboot", func() bool { return len(r.power.Actions()) == 1 })
	if code, _ := call(t, http.MethodPost, r.player.URL+"/v1/player/power", unlocked.Token, `{"action":"recovery"}`); code != 403 {
		t.Fatalf("loopback borrowed the owner's recovery authority: %d", code)
	}
	if code, body := request("/v1/player/power", `{"action":"recovery"}`, unlocked.Token); code != 204 {
		t.Fatalf("authorized recovery: %d %s", code, body)
	}
	eventually(t, "authorized recovery", func() bool {
		actions := r.power.Actions()
		return len(actions) == 2 && actions[1] == "boot_recovery"
	})
	reset := `{"action":"factory-reset","confirm":"erase-display"}`
	if code, _ := request("/v1/player/power", reset, ""); code != 403 {
		t.Fatalf("locked factory reset: %d", code)
	}
	if code, _ := request("/v1/player/power", `{"action":"factory-reset"}`, unlocked.Token); code != 409 {
		t.Fatalf("unconfirmed factory reset: %d", code)
	}
	if code, _ := request("/v1/player/power", reset, unlocked.Token); code != 204 {
		t.Fatalf("confirmed factory reset: %d", code)
	}
	eventually(t, "authorized reset asks for physical confirmation", func() bool {
		actions := r.power.Actions()
		return len(actions) == 3 && actions[2] == "boot_factory_reset"
	})
	session.Send(devicewire.TypeReleased, struct{}{})
	eventually(t, "released ownership", func() bool { return !r.agent.state.Get().Claimed })
	if r.agent.state.Get().SetupDone {
		t.Fatal("release retained completed setup")
	}
	if access := r.agent.managementState(); access.Unlocked || access.PINConfigured {
		t.Fatal("previous owner authority survived release")
	}
	if code, _ := request("/v1/player/setup", `{"region":"US","done":true}`, ""); code != 200 {
		t.Fatalf("released bootstrap: %d", code)
	}
	if err := (*setupBackend)(r.agent).Provision(setup.Request{Timezone: "UTC"}); err != nil {
		t.Fatalf("new owner provisioning: %v", err)
	}
}
