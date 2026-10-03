package bluez

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/nexiq/signage/daemon/internal/hal"
)

func service() hal.BLEService {
	return hal.BLEService{
		UUID: "67fb0001-9609-41ce-8011-b56dd681fc4f",
		CharUUIDs: map[string]string{
			hal.CharInfo: "u-info", hal.CharHandshake: "u-hs", hal.CharRequest: "u-rq", hal.CharReply: "u-rp",
		},
		ServiceData: func() []byte { return []byte{1, 2, 3} },
		LocalName:   "NEXIQ-AB12",
		FastUntil:   time.Now().Add(time.Minute),
		Info:        func() []byte { return []byte(`{"v":1}`) },
		Connect:     func(hal.BLEConn) {},
	}
}

func TestTheObjectTreeIsWhatBlueZExpects(t *testing.T) {
	a := newApp(&Radio{}, service())
	objs := a.managedObjects()
	if len(objs) != 5 {
		t.Fatalf("%d objects", len(objs))
	}
	if objs[servicePath][ifaceService]["UUID"].Value() != "67fb0001-9609-41ce-8011-b56dd681fc4f" {
		t.Fatal("service UUID")
	}
	hs := objs[charPath(hal.CharHandshake)][ifaceChar]
	if hs["UUID"].Value() != "u-hs" || hs["Service"].Value() != servicePath {
		t.Fatalf("handshake %v", hs)
	}
	if flags := hs["Flags"].Value().([]string); len(flags) != 2 || flags[0] != "write" || flags[1] != "notify" {
		t.Fatalf("flags %v", flags)
	}
	if charPath("nope") != "" || charPath(hal.CharReply) != servicePath+"/char3" {
		t.Fatal("paths")
	}
}

func TestAdvertisementValues(t *testing.T) {
	a := newApp(&Radio{}, service())
	v := a.advert.values()
	if v["Type"] != "peripheral" || v["LocalName"] != "NEXIQ-AB12" || v["MinInterval"] != uint32(100) {
		t.Fatalf("fast advertisement %v", v)
	}
	sd := v["ServiceData"].(map[string]dbus.Variant)["67fb0001-9609-41ce-8011-b56dd681fc4f"].Value().([]byte)
	if string(sd) != "\x01\x02\x03" {
		t.Fatalf("service data %x", sd)
	}
	if _, ok := v["ServiceUUIDs"]; ok {
		t.Fatal("service data already names its UUID; listing it too costs 18 bytes")
	}
	s := service()
	s.FastUntil, s.LocalName = time.Time{}, ""
	slow := newApp(&Radio{}, s).advert.values()
	if slow["MaxInterval"] != uint32(1000) {
		t.Fatalf("slow %v", slow)
	}
	if _, ok := slow["LocalName"]; ok {
		t.Fatal("the owner service advertises a name")
	}
}

func TestOptionsAndSignals(t *testing.T) {
	o := parseOptions(map[string]dbus.Variant{
		"device": dbus.MakeVariant(dbus.ObjectPath("/org/bluez/hci0/dev_AA")), "mtu": dbus.MakeVariant(uint16(185)),
		"offset": dbus.MakeVariant(uint16(3)),
	})
	if o.device != "/org/bluez/hci0/dev_AA" || o.mtu != 185 || o.offset != 3 {
		t.Fatalf("options %+v", o)
	}
	if d := parseOptions(nil); d.mtu != defaultMTU {
		t.Fatalf("default MTU %d", d.mtu)
	}
	gone := &dbus.Signal{
		Path: "/org/bluez/hci0/dev_AA", Name: ifaceProps + ".PropertiesChanged",
		Body: []any{ifaceDevice, map[string]dbus.Variant{"Connected": dbus.MakeVariant(false)}, []string{}},
	}
	if dev, ok := disconnected(gone); !ok || dev != "/org/bluez/hci0/dev_AA" {
		t.Fatal("a disconnect")
	}
	back := &dbus.Signal{
		Path: "/x", Name: ifaceProps + ".PropertiesChanged",
		Body: []any{ifaceDevice, map[string]dbus.Variant{"Connected": dbus.MakeVariant(true)}},
	}
	if _, ok := disconnected(back); ok {
		t.Fatal("a connect read as a disconnect")
	}
	if _, ok := disconnected(&dbus.Signal{Name: "other"}); ok {
		t.Fatal("another signal")
	}
	objs := map[dbus.ObjectPath]map[string]map[string]dbus.Variant{
		"/org/bluez/hci1": {ifaceGattMgr: {}, ifaceAdvMgr: {}},
		"/org/bluez/hci0": {ifaceGattMgr: {}, ifaceAdvMgr: {}},
		"/org/bluez":      {"org.bluez.AgentManager1": {}},
	}
	if firstAdapter(objs) != "/org/bluez/hci0" {
		t.Fatal("adapter")
	}
}

func TestReadsAndWritesRouteToTheirPhone(t *testing.T) {
	got := make(chan hal.BLEConn, 2)
	s := service()
	s.Connect = func(c hal.BLEConn) { got <- c }
	a := newApp(&Radio{}, s)
	info := a.chars[hal.CharInfo]
	if v, err := info.ReadValue(map[string]dbus.Variant{"offset": dbus.MakeVariant(uint16(2))}); err != nil || string(v) != `v":1}` {
		t.Fatalf("read %q %v", v, err)
	}
	if _, err := a.chars[hal.CharRequest].ReadValue(nil); err == nil {
		t.Fatal("read a write-only characteristic")
	}
	dev := map[string]dbus.Variant{"device": dbus.MakeVariant(dbus.ObjectPath("/dev_A")), "mtu": dbus.MakeVariant(uint16(100))}
	go func() { _ = a.chars[hal.CharHandshake].WriteValue([]byte("hello"), dev) }()
	c := <-got
	w := <-c.Writes()
	if w.Char != hal.CharHandshake || string(w.Value) != "hello" || c.MTU() != 100-multiNotifyLength {
		t.Fatalf("write %+v mtu %d", w, c.MTU())
	}
	if err := a.chars[hal.CharReply].WriteValue([]byte("x"), dev); err == nil {
		t.Fatal("wrote a notify-only characteristic")
	}
	if err := a.chars[hal.CharRequest].WriteValue([]byte("x"), nil); err == nil {
		t.Fatal("a write with no device")
	}
	a.drop("/dev_A")
	if _, open := <-c.Writes(); open {
		t.Fatal("writes stayed open after the phone left")
	}
}

// Android turns Multiple Handle Value Notifications on, and BlueZ then cuts
// each value to ATT MTU - 1 (the opcode) - 2 (handle) - 2 (length).
func TestValuesFitABatchedNotification(t *testing.T) {
	for _, att := range []int{defaultMTU, 185, 247, 517} {
		c := newConn(&app{}, "/dev_A", att)
		if room := c.MTU() - 3; room > att-1-2-2 {
			t.Errorf("ATT MTU %d: values of %d bytes, BlueZ batches at most %d", att, room, att-5)
		}
		c.end()
	}
}

func TestNoAdapterAnswersAtOnceWithoutBlueZ(t *testing.T) {
	// A kernel with no Bluetooth adapter: an empty /sys/class/bluetooth, or
	// none at all. Asking D-Bus for org.bluez then waits ~25 s for an
	// activation systemd will never do, which held up a Pi 3's boot.
	for _, dir := range []string{t.TempDir(), filepath.Join(t.TempDir(), "missing")} {
		start := time.Now()
		_, err := open(slog.Default(), dir)
		if !errors.Is(err, hal.ErrUnsupported) {
			t.Fatalf("open(%s) = %v, want hal.ErrUnsupported", dir, err)
		}
		if d := time.Since(start); d > time.Second {
			t.Fatalf("open(%s) took %v: it went to the bus", dir, d)
		}
	}
}

func TestAnHCIEntryIsAnAdapter(t *testing.T) {
	dir := t.TempDir()
	if hasAdapter(dir) {
		t.Fatal("an empty directory has an adapter")
	}
	if err := os.WriteFile(filepath.Join(dir, "hci0"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !hasAdapter(dir) {
		t.Fatal("hci0 isn't an adapter")
	}
}

func TestAdvertisementsFitALegacyController(t *testing.T) {
	// A Pi 3's controller only advertises legacy PDUs: 31 bytes, 3 of them
	// the flags BlueZ adds. Anything longer, BlueZ asks for extended
	// advertising and the controller refuses ("Invalid Parameters").
	setup := service()
	setup.ServiceData = nil
	sv := newApp(&Radio{}, setup).advert.values()
	if uuids, ok := sv["ServiceUUIDs"].([]string); !ok || len(uuids) != 1 {
		t.Fatalf("the setup advertisement lists %v", sv["ServiceUUIDs"])
	}
	if n := advDataLen(sv); n > legacyAdvData {
		t.Fatalf("setup advertisement: %d bytes of %d", n, legacyAdvData)
	}

	owner := service()
	owner.UUID, owner.LocalName = "67fb0002-9609-41ce-8011-b56dd681fc4f", ""
	owner.ServiceData = func() []byte { return make([]byte, 10) } // version, flags, 8-byte token
	ov := newApp(&Radio{}, owner).advert.values()
	if n := advDataLen(ov); n > legacyAdvData {
		t.Fatalf("owner advertisement: %d bytes of %d", n, legacyAdvData)
	}

	// Both at once is what failed on the Pi.
	both := map[string]any{"ServiceUUIDs": []string{setup.UUID}, "ServiceData": map[string]dbus.Variant{setup.UUID: dbus.MakeVariant(make([]byte, 9))}}
	if n := advDataLen(both); n <= legacyAdvData {
		t.Fatalf("the old setup advertisement measures %d bytes, which would fit", n)
	}
}

// valueProps stands in for a characteristic's prop.Properties.
type valueProps struct{ set []byte }

func (p *valueProps) SetMust(_, _ string, v any) { p.set = v.([]byte) }

func TestANotificationSetsTheReadOnlyValue(t *testing.T) {
	// On a Pi every reply failed with "Properties.Error.ReadOnly": the
	// notification went through the setter D-Bus callers use, which refuses
	// a read-only property, and nexiqd dropped the phone.
	p := &valueProps{}
	if err := setValue(p, []byte("commit")); err != nil {
		t.Fatalf("setValue: %v", err)
	}
	if string(p.set) != "commit" {
		t.Fatalf("value %q", p.set)
	}
}

func TestTheAdaptersAddressIsKept(t *testing.T) {
	// For the TV's About page.
	objs := map[dbus.ObjectPath]map[string]map[string]dbus.Variant{
		"/org/bluez/hci0": {ifaceGattMgr: {}, ifaceAdvMgr: {}, ifaceAdapter: {"Address": dbus.MakeVariant("B8:27:EB:DC:E3:8B")}},
	}
	if got := adapterAddress(objs, "/org/bluez/hci0"); got != "B8:27:EB:DC:E3:8B" {
		t.Fatalf("address %q", got)
	}
	if got := adapterAddress(objs, "/org/bluez/hci1"); got != "" {
		t.Fatalf("another adapter's address %q", got)
	}
	if (&Radio{addr: "B8:27:EB:DC:E3:8B"}).Address() != "B8:27:EB:DC:E3:8B" {
		t.Fatal("Radio.Address")
	}
}
