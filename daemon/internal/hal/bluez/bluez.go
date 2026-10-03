// Package bluez is hal.BLE on BlueZ, over the system D-Bus: nexiqd exports
// a GATT application and an LE advertisement and registers them with the
// adapter (org.bluez.GattManager1, org.bluez.LEAdvertisingManager1).
//
// BlueZ tells which phone wrote a value ("device" in WriteValue's options),
// so writes are routed to a connection per phone. Notifications go to every
// phone subscribed to a characteristic; the setup service lets one phone at
// a time through (internal/blesetup), and its records are encrypted, so a
// second phone overhearing them learns nothing. A phone going away shows up
// as its Device1's Connected turning false.
//
// nexiqd runs as the unprivileged nexiq user: the D-Bus policy in the OS
// image (etc/dbus-1/system.d/nexiq-bluetooth.conf) lets it talk to org.bluez.
package bluez

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"

	"github.com/nexiq/signage/daemon/internal/hal"
)

const (
	bluezBus       = "org.bluez"
	ifaceAdapter   = "org.bluez.Adapter1"
	ifaceDevice    = "org.bluez.Device1"
	ifaceGattMgr   = "org.bluez.GattManager1"
	ifaceAdvMgr    = "org.bluez.LEAdvertisingManager1"
	ifaceService   = "org.bluez.GattService1"
	ifaceChar      = "org.bluez.GattCharacteristic1"
	ifaceAdv       = "org.bluez.LEAdvertisement1"
	ifaceObjMgr    = "org.freedesktop.DBus.ObjectManager"
	ifaceProps     = "org.freedesktop.DBus.Properties"
	appPath        = dbus.ObjectPath("/io/nexiq/ble")
	servicePath    = appPath + "/service0"
	advertPath     = appPath + "/advert0"
	defaultMTU     = 23
	advertRefresh  = time.Minute
	errNotPermited = "org.bluez.Error.NotPermitted"
)

// charFlags are each characteristic's GATT properties.
var charFlags = map[string][]string{
	hal.CharInfo:      {"read"},
	hal.CharHandshake: {"write", "notify"},
	hal.CharRequest:   {"write"},
	hal.CharReply:     {"notify"},
}

// charOrder fixes the characteristics' object paths.
var charOrder = []string{hal.CharInfo, hal.CharHandshake, hal.CharRequest, hal.CharReply}

func charPath(name string) dbus.ObjectPath {
	for i, n := range charOrder {
		if n == name {
			return servicePath + dbus.ObjectPath(fmt.Sprintf("/char%d", i))
		}
	}
	return ""
}

// Radio is the first Bluetooth adapter BlueZ has.
type Radio struct {
	conn    *dbus.Conn
	adapter dbus.ObjectPath
	addr    string // the adapter's address, for the TV's About page
	log     *slog.Logger
}

var _ hal.BLEInfo = (*Radio)(nil)

// Address implements hal.BLEInfo.
func (r *Radio) Address() string { return r.addr }

// adapterAddress is an adapter's Address property from GetManagedObjects.
func adapterAddress(objects map[dbus.ObjectPath]map[string]map[string]dbus.Variant, adapter dbus.ObjectPath) string {
	if v, ok := objects[adapter][ifaceAdapter]["Address"]; ok {
		if s, ok := v.Value().(string); ok {
			return s
		}
	}
	return ""
}

// sysClassBluetooth is where the kernel lists its Bluetooth adapters.
const sysClassBluetooth = "/sys/class/bluetooth"

// openTimeout bounds asking BlueZ for its adapters, so a slow or missing
// bluetoothd never holds up nexiqd (and with it the player) starting.
const openTimeout = 10 * time.Second

// Open connects to BlueZ and powers the adapter on. It returns
// hal.ErrUnsupported when there is no adapter (or no BlueZ).
func Open(log *slog.Logger) (*Radio, error) { return open(log, sysClassBluetooth) }

// hasAdapter reports whether the kernel has a Bluetooth adapter (hci0, ...).
func hasAdapter(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "hci") {
			return true
		}
	}
	return false
}

func open(log *slog.Logger, sysDir string) (*Radio, error) {
	// No adapter in the kernel: say so now. Asking D-Bus would make it try
	// to activate org.bluez, which systemd skips without an adapter, and
	// the call would wait out D-Bus's ~25 s activation timeout.
	if !hasAdapter(sysDir) {
		return nil, fmt.Errorf("%w: no Bluetooth adapter in %s", hal.ErrUnsupported, sysDir)
	}
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, fmt.Errorf("%w: no system bus: %w", hal.ErrUnsupported, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), openTimeout)
	defer cancel()
	var objects map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	if err := conn.Object(bluezBus, "/").CallWithContext(ctx, ifaceObjMgr+".GetManagedObjects", 0).Store(&objects); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("%w: BlueZ isn't answering: %w", hal.ErrUnsupported, err)
	}
	adapter := firstAdapter(objects)
	if adapter == "" {
		_ = conn.Close()
		return nil, fmt.Errorf("%w: no Bluetooth adapter", hal.ErrUnsupported)
	}
	if err := conn.Object(bluezBus, adapter).SetProperty(ifaceAdapter+".Powered", dbus.MakeVariant(true)); err != nil {
		log.Warn("power the Bluetooth adapter on", "err", err)
	}
	return &Radio{conn: conn, adapter: adapter, addr: adapterAddress(objects, adapter), log: log}, nil
}

// firstAdapter picks the adapter with the lowest path (hci0 before hci1).
func firstAdapter(objects map[dbus.ObjectPath]map[string]map[string]dbus.Variant) dbus.ObjectPath {
	var best dbus.ObjectPath
	for path, ifaces := range objects {
		if _, ok := ifaces[ifaceGattMgr]; !ok {
			continue
		}
		if _, ok := ifaces[ifaceAdvMgr]; !ok {
			continue
		}
		if best == "" || path < best {
			best = path
		}
	}
	return best
}

// Close drops the bus connection.
func (r *Radio) Close() error { return r.conn.Close() }

// Serve implements hal.BLE.
func (r *Radio) Serve(ctx context.Context, s hal.BLEService) error {
	app := newApp(r, s)
	if err := app.export(); err != nil {
		return err
	}
	defer app.unexport()

	gatt := r.conn.Object(bluezBus, r.adapter)
	if err := gatt.CallWithContext(ctx, ifaceGattMgr+".RegisterApplication", 0, appPath, map[string]dbus.Variant{}).Err; err != nil {
		return fmt.Errorf("bluez: register the GATT application: %w", err)
	}
	defer func() {
		_ = gatt.Call(ifaceGattMgr+".UnregisterApplication", 0, appPath).Err
	}()

	signals := make(chan *dbus.Signal, 16)
	r.conn.Signal(signals)
	defer r.conn.RemoveSignal(signals)
	_ = r.conn.AddMatchSignal(dbus.WithMatchInterface(ifaceProps), dbus.WithMatchMember("PropertiesChanged"),
		dbus.WithMatchArg(0, ifaceDevice))

	advertise := func() error {
		return gatt.CallWithContext(ctx, ifaceAdvMgr+".RegisterAdvertisement", 0, advertPath, map[string]dbus.Variant{}).Err
	}
	if err := advertise(); err != nil {
		return fmt.Errorf("bluez: advertise: %w", err)
	}
	refresh := time.NewTicker(advertRefresh)
	defer refresh.Stop()
	defer func() { _ = gatt.Call(ifaceAdvMgr+".UnregisterAdvertisement", 0, advertPath).Err }()

	for {
		select {
		case <-ctx.Done():
			app.dropAll()
			return nil
		case <-refresh.C:
			// Advertisement data can't be changed in place: register it
			// again with what ServiceData says now (the owner token rotates;
			// the busy flag flips).
			_ = gatt.Call(ifaceAdvMgr+".UnregisterAdvertisement", 0, advertPath).Err
			app.advert.refresh()
			if err := advertise(); err != nil {
				r.log.Warn("re-advertise", "err", err)
			}
		case sig := <-signals:
			if dev, gone := disconnected(sig); gone {
				app.drop(dev)
			}
		}
	}
}

// disconnected reports a Device1 whose Connected turned false.
func disconnected(sig *dbus.Signal) (dbus.ObjectPath, bool) {
	if sig == nil || sig.Name != ifaceProps+".PropertiesChanged" || len(sig.Body) < 2 {
		return "", false
	}
	if iface, _ := sig.Body[0].(string); iface != ifaceDevice {
		return "", false
	}
	changed, _ := sig.Body[1].(map[string]dbus.Variant)
	v, ok := changed["Connected"]
	if !ok {
		return "", false
	}
	if connected, _ := v.Value().(bool); connected {
		return "", false
	}
	return sig.Path, true
}

// ── The exported objects ─────────────────────────────────────────────────

type app struct {
	r      *Radio
	s      hal.BLEService
	chars  map[string]*characteristic
	advert *advertisement

	mu    sync.Mutex
	conns map[dbus.ObjectPath]*conn
}

func newApp(r *Radio, s hal.BLEService) *app {
	a := &app{r: r, s: s, chars: map[string]*characteristic{}, conns: map[dbus.ObjectPath]*conn{}}
	for _, name := range charOrder {
		a.chars[name] = &characteristic{app: a, name: name, path: charPath(name)}
	}
	a.advert = &advertisement{app: a}
	return a
}

// managedObjects is the application's object tree, as BlueZ asks for it.
func (a *app) managedObjects() map[dbus.ObjectPath]map[string]map[string]dbus.Variant {
	out := map[dbus.ObjectPath]map[string]map[string]dbus.Variant{
		servicePath: {ifaceService: {
			"UUID":    dbus.MakeVariant(a.s.UUID),
			"Primary": dbus.MakeVariant(true),
		}},
	}
	for _, name := range charOrder {
		out[charPath(name)] = map[string]map[string]dbus.Variant{ifaceChar: {
			"UUID":    dbus.MakeVariant(a.s.CharUUIDs[name]),
			"Service": dbus.MakeVariant(servicePath),
			"Flags":   dbus.MakeVariant(charFlags[name]),
		}}
	}
	return out
}

// GetManagedObjects implements org.freedesktop.DBus.ObjectManager.
func (a *app) GetManagedObjects() (map[dbus.ObjectPath]map[string]map[string]dbus.Variant, *dbus.Error) {
	return a.managedObjects(), nil
}

func (a *app) export() error {
	c := a.r.conn
	if err := c.Export(a, appPath, ifaceObjMgr); err != nil {
		return err
	}
	if _, err := prop.Export(c, servicePath, prop.Map{ifaceService: {
		"UUID":    {Value: a.s.UUID},
		"Primary": {Value: true},
	}}); err != nil {
		return err
	}
	for _, ch := range a.chars {
		if err := c.Export(ch, ch.path, ifaceChar); err != nil {
			return err
		}
		props, err := prop.Export(c, ch.path, prop.Map{ifaceChar: {
			"UUID":    {Value: a.s.CharUUIDs[ch.name]},
			"Service": {Value: servicePath},
			"Flags":   {Value: charFlags[ch.name]},
			"Value":   {Value: []byte{}, Emit: prop.EmitTrue},
		}})
		if err != nil {
			return err
		}
		ch.props = props
	}
	if err := c.Export(a.advert, advertPath, ifaceAdv); err != nil {
		return err
	}
	return a.advert.exportProps()
}

func (a *app) unexport() {
	c := a.r.conn
	_ = c.Export(nil, appPath, ifaceObjMgr)
	_ = c.Export(nil, servicePath, ifaceProps)
	for _, ch := range a.chars {
		_ = c.Export(nil, ch.path, ifaceChar)
		_ = c.Export(nil, ch.path, ifaceProps)
	}
	_ = c.Export(nil, advertPath, ifaceAdv)
	_ = c.Export(nil, advertPath, ifaceProps)
}

// connFor returns the connection for a phone, making it (and calling the
// service's Connect) on its first write.
func (a *app) connFor(dev dbus.ObjectPath, mtu int) *conn {
	a.mu.Lock()
	defer a.mu.Unlock()
	if c, ok := a.conns[dev]; ok {
		if mtu > c.mtu {
			c.mtu = mtu
		}
		return c
	}
	c := newConn(a, dev, mtu)
	a.conns[dev] = c
	go a.s.Connect(c)
	return c
}

func (a *app) drop(dev dbus.ObjectPath) {
	a.mu.Lock()
	c := a.conns[dev]
	delete(a.conns, dev)
	a.mu.Unlock()
	if c != nil {
		c.end()
	}
}

func (a *app) dropAll() {
	a.mu.Lock()
	conns := a.conns
	a.conns = map[dbus.ObjectPath]*conn{}
	a.mu.Unlock()
	for _, c := range conns {
		c.end()
	}
}

// notify sets a characteristic's value, which BlueZ sends to subscribers.
func (a *app) notify(name string, value []byte) error {
	ch := a.chars[name]
	if ch == nil || ch.props == nil {
		return fmt.Errorf("bluez: no characteristic %q", name)
	}
	return setValue(ch.props, value)
}

// valueSetter is the part of *prop.Properties that setValue uses.
type valueSetter interface {
	SetMust(iface, property string, v any)
}

var _ valueSetter = (*prop.Properties)(nil)

// setValue updates a characteristic's Value and emits PropertiesChanged.
// Not Properties.Set: that is the D-Bus callers' setter, and refuses Value
// because it's read-only to them ("Properties.Error.ReadOnly").
func setValue(p valueSetter, value []byte) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("bluez: setting Value: %v", r)
		}
	}()
	p.SetMust(ifaceChar, "Value", value)
	return nil
}

// ── Characteristics ──────────────────────────────────────────────────────

type characteristic struct {
	app   *app
	name  string
	path  dbus.ObjectPath
	props *prop.Properties
}

// options are what BlueZ passes with a read or a write.
type options struct {
	device dbus.ObjectPath
	offset int
	mtu    int
}

func parseOptions(opts map[string]dbus.Variant) options {
	o := options{mtu: defaultMTU}
	if v, ok := opts["device"]; ok {
		o.device, _ = v.Value().(dbus.ObjectPath)
	}
	if v, ok := opts["offset"]; ok {
		if n, ok := v.Value().(uint16); ok {
			o.offset = int(n)
		}
	}
	if v, ok := opts["mtu"]; ok {
		if n, ok := v.Value().(uint16); ok && n >= defaultMTU {
			o.mtu = int(n)
		}
	}
	return o
}

// ReadValue implements org.bluez.GattCharacteristic1.
func (ch *characteristic) ReadValue(opts map[string]dbus.Variant) ([]byte, *dbus.Error) {
	if ch.name != hal.CharInfo || ch.app.s.Info == nil {
		return nil, dbus.NewError(errNotPermited, nil)
	}
	o := parseOptions(opts)
	v := ch.app.s.Info()
	if o.offset > len(v) {
		return nil, dbus.NewError("org.bluez.Error.InvalidOffset", nil)
	}
	return v[o.offset:], nil
}

// WriteValue implements org.bluez.GattCharacteristic1.
func (ch *characteristic) WriteValue(value []byte, opts map[string]dbus.Variant) *dbus.Error {
	if ch.name != hal.CharHandshake && ch.name != hal.CharRequest {
		return dbus.NewError(errNotPermited, nil)
	}
	o := parseOptions(opts)
	if o.device == "" {
		return dbus.NewError("org.bluez.Error.Failed", []any{"no device in the write's options"})
	}
	c := ch.app.connFor(o.device, o.mtu)
	if !c.deliver(hal.BLEWrite{Char: ch.name, Value: append([]byte(nil), value...)}) {
		return dbus.NewError("org.bluez.Error.Failed", []any{"the connection is closing"})
	}
	return nil
}

// StartNotify implements org.bluez.GattCharacteristic1.
func (ch *characteristic) StartNotify() *dbus.Error { return nil }

// StopNotify implements org.bluez.GattCharacteristic1.
func (ch *characteristic) StopNotify() *dbus.Error { return nil }

// ── The advertisement ────────────────────────────────────────────────────

type advertisement struct {
	app   *app
	props *prop.Properties
}

// legacyAdvData is what a legacy advertisement leaves for our data: 31
// bytes, less the 3 of the flags BlueZ adds. A Pi 3's controller only does
// legacy advertising; BlueZ asks for extended advertising when the data is
// longer, and such a controller answers "Invalid Parameters".
const legacyAdvData = 31 - 3

// advDataLen is the size of an advertisement's data (values), as BlueZ lays
// it out: 128-bit UUIDs, and the local name, which goes in the scan response.
func advDataLen(v map[string]any) int {
	n := 0
	if uuids, ok := v["ServiceUUIDs"].([]string); ok && len(uuids) > 0 {
		n += 2 + 16*len(uuids)
	}
	if sd, ok := v["ServiceData"].(map[string]dbus.Variant); ok {
		for _, d := range sd {
			b, _ := d.Value().([]byte)
			n += 2 + 16 + len(b)
		}
	}
	return n
}

func (ad *advertisement) values() map[string]any {
	s := ad.app.s
	v := map[string]any{"Type": "peripheral"}
	// Service data carries its UUID, so the UUID isn't listed as well: both
	// together don't fit a legacy advertisement.
	if s.ServiceData != nil {
		v["ServiceData"] = map[string]dbus.Variant{s.UUID: dbus.MakeVariant(s.ServiceData())}
	} else {
		v["ServiceUUIDs"] = []string{s.UUID}
	}
	if s.LocalName != "" {
		v["LocalName"] = s.LocalName
	}
	// Intervals are milliseconds (BlueZ 5.66+ with experimental features).
	interval := uint32(1000)
	if time.Now().Before(s.FastUntil) {
		interval = 100
	}
	v["MinInterval"], v["MaxInterval"] = interval, interval
	return v
}

func (ad *advertisement) exportProps() error {
	m := prop.Map{ifaceAdv: {}}
	for k, val := range ad.values() {
		m[ifaceAdv][k] = &prop.Prop{Value: val}
	}
	p, err := prop.Export(ad.app.r.conn, advertPath, m)
	ad.props = p
	return err
}

func (ad *advertisement) refresh() {
	if ad.props == nil {
		return
	}
	for k, val := range ad.values() {
		ad.props.SetMust(ifaceAdv, k, val)
	}
}

// Release implements org.bluez.LEAdvertisement1: BlueZ dropped it.
func (ad *advertisement) Release() *dbus.Error { return nil }

// ── Connections ──────────────────────────────────────────────────────────

type conn struct {
	app    *app
	device dbus.ObjectPath
	mtu    int

	in     chan hal.BLEWrite
	writes chan hal.BLEWrite
	done   chan struct{}
	once   sync.Once
}

func newConn(a *app, dev dbus.ObjectPath, mtu int) *conn {
	c := &conn{app: a, device: dev, mtu: mtu, in: make(chan hal.BLEWrite), writes: make(chan hal.BLEWrite), done: make(chan struct{})}
	go func() {
		defer close(c.writes)
		for {
			select {
			case <-c.done:
				return
			case w := <-c.in:
				select {
				case c.writes <- w:
				case <-c.done:
					return
				}
			}
		}
	}()
	return c
}

// deliver hands a write to the service; false once the connection ended.
func (c *conn) deliver(w hal.BLEWrite) bool {
	select {
	case c.in <- w:
		return true
	case <-c.done:
		return false
	case <-time.After(5 * time.Second):
		return false
	}
}

func (c *conn) end() { c.once.Do(func() { close(c.done) }) }

// Writes implements hal.BLEConn.
func (c *conn) Writes() <-chan hal.BLEWrite { return c.writes }

// multiNotifyLength is the length field BlueZ puts before each value in a
// Multiple Handle Value Notification.
const multiNotifyLength = 2

// MTU implements hal.BLEConn: the ATT MTU less multiNotifyLength. A phone
// that turns Multiple Handle Value Notifications on (Android does) gets
// BlueZ's notifications batched, each value led by a 2-byte length, and
// BlueZ cuts a value to MTU-5 to fit it (src/shared/gatt-server.c,
// bt_gatt_server_send_notification). A full MTU-3 fragment lost its last
// 2 bytes, and the phone's record didn't authenticate.
func (c *conn) MTU() int {
	c.app.mu.Lock()
	defer c.app.mu.Unlock()
	return c.mtu - multiNotifyLength
}

// Notify implements hal.BLEConn.
func (c *conn) Notify(char string, value []byte) error {
	select {
	case <-c.done:
		return errors.New("bluez: the phone went away")
	default:
	}
	return c.app.notify(char, value)
}

// Close implements hal.BLEConn: it disconnects the phone.
func (c *conn) Close() error {
	c.app.drop(c.device)
	err := c.app.r.conn.Object(bluezBus, c.device).Call(ifaceDevice+".Disconnect", 0).Err
	if err != nil && !strings.Contains(err.Error(), "NotConnected") {
		return err
	}
	return nil
}

var _ hal.BLE = (*Radio)(nil)
