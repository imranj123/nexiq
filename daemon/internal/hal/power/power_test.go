package power_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nexiq/signage/daemon/internal/hal/power"
)

func TestFlagsAreWhatThePathUnitsWatch(t *testing.T) {
	dir := t.TempDir()
	p := power.Flags{Dir: dir}
	if err := p.Reboot(); err != nil {
		t.Fatal(err)
	}
	if err := p.Poweroff(); err != nil {
		t.Fatal(err)
	}
	if err := p.Confirm(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"reboot", "poweroff", "confirm"} {
		if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != "1" {
			t.Errorf("%s: %q %v", name, b, err)
		}
	}
}
