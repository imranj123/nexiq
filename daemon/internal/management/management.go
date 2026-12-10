// Package management owns local management authorization. Its credentials are
// private device state; sessions and approval challenges never survive a reboot.
package management

import (
	"crypto/ed25519"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/nexiq/signage/daemon/internal/fsutil"
)

const (
	idleLimit      = 5 * time.Minute
	absoluteLimit  = 15 * time.Minute
	challengeLimit = 2 * time.Minute
	cooldownLimit  = 15 * time.Minute
	iterations     = 600000
)

var (
	ErrDenied    = errors.New("management authorization required")
	ErrNoPIN     = errors.New("service PIN is not configured")
	ErrCooldown  = errors.New("service PIN temporarily locked")
	ErrPINFormat = errors.New("service PIN must contain eight digits")
)

type Options struct {
	Device, Organization string
	Keys                 map[string]ed25519.PublicKey
	Now                  func() time.Time
	// ClockSynced defaults to true. Without a trusted wall clock, approval
	// freshness is bounded by the random, single-use, monotonic challenge.
	ClockSynced func() bool
}

// Grant has a separate signed purpose from setup and BLE owner access.
type Grant struct {
	V            int    `json:"v"`
	KeyID        string `json:"kid"`
	Type         string `json:"typ"`
	Device       string `json:"dev"`
	Organization string `json:"org"`
	Nonce        string `json:"dn"`
	Subject      string `json:"sub"`
	Role         string `json:"role"`
	Expires      int64  `json:"exp"`
}

type Challenge struct {
	Nonce     string    `json:"nonce"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Status never contains a session bearer, challenge, PIN, salt or hash.
type Status struct {
	Unlocked          bool `json:"unlocked"`
	PINConfigured     bool `json:"pin_configured"`
	RetryAfterSeconds int  `json:"retry_after_s,omitempty"`
}

type pinRecord struct {
	Salt string `json:"salt"`
	Hash string `json:"hash"`
}

type diskState struct {
	Version      int        `json:"v"`
	Device       string     `json:"device"`
	Organization string     `json:"organization"`
	PIN          *pinRecord `json:"pin,omitempty"`
	Failures     int        `json:"failures,omitempty"`
	Cooling      bool       `json:"cooling,omitempty"`
}

type session struct {
	token        [sha256.Size]byte
	issued, used time.Time
}

type Manager struct {
	mu                   sync.Mutex
	path                 string
	options              Options
	disk                 diskState
	session              session
	nonce                string
	challenged, cooldown time.Time
	failed               bool
}

func Open(dir string, options Options) (*Manager, error) {
	if options.Device == "" {
		return nil, errors.New("management: device identity is required")
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.ClockSynced == nil {
		options.ClockSynced = func() bool { return true }
	}
	keys := make(map[string]ed25519.PublicKey, len(options.Keys))
	for id, key := range options.Keys {
		if len(key) != ed25519.PublicKeySize {
			return nil, errors.New("management: invalid approval key")
		}
		keys[id] = append(ed25519.PublicKey(nil), key...)
	}
	options.Keys = keys
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	m := &Manager{path: filepath.Join(dir, "management.json"), options: options, disk: diskState{Version: 1, Device: options.Device, Organization: options.Organization}}
	info, err := os.Lstat(m.path)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 || info.Size() > 4096 {
		return nil, errors.New("management: unsafe credential file")
	}
	raw, err := os.ReadFile(m.path)
	if err != nil {
		return nil, err
	}
	var stored diskState
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, errors.New("management: unreadable credential state")
	}
	if stored.Version != 1 || stored.Device == "" || stored.Failures < 0 || stored.Failures > 5 || stored.Cooling != (stored.Failures == 5) {
		return nil, errors.New("management: invalid credential state")
	}
	if stored.PIN != nil {
		salt, e1 := base64.RawStdEncoding.DecodeString(stored.PIN.Salt)
		hash, e2 := base64.RawStdEncoding.DecodeString(stored.PIN.Hash)
		if e1 != nil || e2 != nil || len(salt) != 32 || len(hash) != sha256.Size {
			return nil, errors.New("management: invalid PIN record")
		}
	} else if stored.Failures != 0 {
		return nil, errors.New("management: invalid failure state")
	}
	if stored.Device != options.Device || stored.Organization != options.Organization {
		if err := m.save(m.disk); err != nil {
			return nil, err
		}
		return m, nil
	}
	m.disk = stored
	// An RTC-less appliance cannot trust wall-clock elapsed time across boots.
	// Conservatively restart an outstanding cooldown, never shorten it by reboot.
	if stored.Cooling {
		m.cooldown = options.Now().Add(cooldownLimit)
	}
	return m, nil
}

func (m *Manager) save(next diskState) error {
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := fsutil.WriteFileAtomic(m.path, raw, 0o600); err != nil {
		// A failed directory sync can follow a successful rename. Never keep
		// authorizing against an in-memory credential whose durable state is unknown.
		m.failed = true
		m.session = session{}
		m.nonce = ""
		return fmt.Errorf("management: persist authorization state: %w", err)
	}
	m.disk = next
	return nil
}

func (m *Manager) Bind(device, organization string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if device == "" {
		return ErrDenied
	}
	if m.disk.Device == device && m.disk.Organization == organization {
		return nil
	}
	m.session = session{}
	m.nonce = ""
	m.cooldown = time.Time{}
	// Change the expected binding even if persistence fails, so an old owner
	// cannot regain authority after a failed write. Every operation checks it.
	m.options.Device = device
	m.options.Organization = organization
	return m.save(diskState{Version: 1, Device: device, Organization: organization})
}

func (m *Manager) bound() bool {
	return !m.failed && m.disk.Device == m.options.Device && m.disk.Organization != "" && m.disk.Organization == m.options.Organization
}

func (m *Manager) authorized(token string, touch bool) bool {
	now := m.options.Now()
	if !m.bound() || m.session.issued.IsZero() || now.Sub(m.session.issued) >= absoluteLimit || now.Sub(m.session.used) >= idleLimit {
		m.session = session{}
		return false
	}
	if token == "" {
		return false
	}
	hash := sha256.Sum256([]byte(token))
	if subtle.ConstantTimeCompare(hash[:], m.session.token[:]) != 1 {
		return false
	}
	if touch {
		m.session.used = now
	}
	return true
}

func (m *Manager) Authorize(token string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.authorized(token, true) {
		return ErrDenied
	}
	return nil
}

// Check validates a bearer without extending the idle deadline. Background
// status checks must not keep an unattended management session alive.
func (m *Manager) Check(token string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.authorized(token, false) {
		return ErrDenied
	}
	return nil
}

func (m *Manager) Lock() { m.mu.Lock(); defer m.mu.Unlock(); m.session = session{}; m.nonce = "" }

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.options.Now()
	s := Status{PINConfigured: m.bound() && m.disk.PIN != nil, Unlocked: m.bound() && !m.session.issued.IsZero() && now.Sub(m.session.issued) < absoluteLimit && now.Sub(m.session.used) < idleLimit}
	if now.Before(m.cooldown) {
		s.RetryAfterSeconds = int((m.cooldown.Sub(now) + time.Second - 1) / time.Second)
	}
	return s
}

func randomToken() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw)
}

func (m *Manager) Challenge() (Challenge, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.bound() {
		return Challenge{}, ErrDenied
	}
	m.nonce = randomToken()
	m.challenged = m.options.Now()
	return Challenge{Nonce: m.nonce, ExpiresAt: m.challenged.Add(challengeLimit)}, nil
}

// CurrentChallenge is displayable routing information, not an authorization.
func (m *Manager) CurrentChallenge() *Challenge {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.nonce == "" || m.options.Now().Sub(m.challenged) >= challengeLimit {
		return nil
	}
	return &Challenge{Nonce: m.nonce, ExpiresAt: m.challenged.Add(challengeLimit)}
}

func (m *Manager) startSession() (string, error) {
	next := m.disk
	next.Failures = 0
	next.Cooling = false
	if err := m.save(next); err != nil {
		return "", err
	}
	m.cooldown = time.Time{}
	m.nonce = ""
	token := randomToken()
	now := m.options.Now()
	m.session = session{token: sha256.Sum256([]byte(token)), issued: now, used: now}
	return token, nil
}

func (m *Manager) UnlockGrant(token string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.bound() || m.nonce == "" || m.options.Now().Sub(m.challenged) >= challengeLimit || len(token) > 4096 {
		return "", ErrDenied
	}
	payload64, signature64, ok := strings.Cut(token, ".")
	if !ok {
		return "", ErrDenied
	}
	payload, e1 := base64.RawURLEncoding.DecodeString(payload64)
	signature, e2 := base64.RawURLEncoding.DecodeString(signature64)
	if e1 != nil || e2 != nil {
		return "", ErrDenied
	}
	var grant Grant
	if json.Unmarshal(payload, &grant) != nil {
		return "", ErrDenied
	}
	key := m.options.Keys[grant.KeyID]
	if len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, payload, signature) {
		return "", ErrDenied
	}
	if grant.V != 1 || grant.Type != "management" || grant.Device != m.disk.Device || grant.Organization != m.disk.Organization || grant.Nonce != m.nonce || grant.Subject == "" || (grant.Role != "owner" && grant.Role != "admin") || grant.Expires <= 0 {
		return "", ErrDenied
	}
	if m.options.ClockSynced() && (m.options.Now().Unix() >= grant.Expires || grant.Expires > m.options.Now().Add(challengeLimit+30*time.Second).Unix()) {
		return "", ErrDenied
	}
	return m.startSession()
}

func validPIN(pin string) bool {
	if len(pin) != 8 {
		return false
	}
	for _, c := range pin {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func (m *Manager) SetPIN(token, pin string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.authorized(token, true) {
		return ErrDenied
	}
	if !validPIN(pin) {
		return ErrPINFormat
	}
	salt := make([]byte, 32)
	_, _ = rand.Read(salt)
	hash, err := pbkdf2.Key(sha256.New, pin, salt, iterations, sha256.Size)
	if err != nil {
		return err
	}
	next := m.disk
	next.PIN = &pinRecord{Salt: base64.RawStdEncoding.EncodeToString(salt), Hash: base64.RawStdEncoding.EncodeToString(hash)}
	next.Failures = 0
	next.Cooling = false
	if err := m.save(next); err != nil {
		return err
	}
	m.cooldown = time.Time{}
	return nil
}

func (m *Manager) UnlockPIN(pin string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.bound() {
		return "", ErrDenied
	}
	if m.disk.PIN == nil {
		return "", ErrNoPIN
	}
	if m.options.Now().Before(m.cooldown) {
		return "", ErrCooldown
	}
	if validPIN(pin) {
		salt, _ := base64.RawStdEncoding.DecodeString(m.disk.PIN.Salt)
		expected, _ := base64.RawStdEncoding.DecodeString(m.disk.PIN.Hash)
		actual, err := pbkdf2.Key(sha256.New, pin, salt, iterations, sha256.Size)
		if err != nil {
			return "", err
		}
		if subtle.ConstantTimeCompare(actual, expected) == 1 {
			return m.startSession()
		}
	}
	next := m.disk
	if next.Cooling {
		next.Failures = 0
	}
	next.Failures++
	next.Cooling = next.Failures >= 5
	if next.Cooling {
		m.cooldown = m.options.Now().Add(cooldownLimit)
	}
	if err := m.save(next); err != nil {
		m.session = session{}
		m.cooldown = m.options.Now().Add(cooldownLimit)
		return "", err
	}
	return "", ErrDenied
}
