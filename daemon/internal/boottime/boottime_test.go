package boottime

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeShow(values map[string]string) Show {
	return func(unit string, props ...string) (string, error) {
		if v, ok := values[unit]; ok {
			return v, nil
		}
		return "", errors.New("no unit " + unit)
	}
}

func TestStagesFromSystemdAndTheShellsMarks(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "first-frame"), []byte("3100000\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "first-content"), []byte("6400000\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := Collect(fakeShow(map[string]string{
		"":                    "UserspaceTimestampMonotonic=1800000\n",
		"nexiq-shell.service": "ExecMainStartTimestampMonotonic=2500000\n",
		"nexiqd.service":      "ActiveEnterTimestampMonotonic=4200000\n",
	}), dir)
	if err != nil {
		t.Fatal(err)
	}
	want := Report{
		Kernel: 1800 * time.Millisecond, ToShell: 700 * time.Millisecond, FirstFrame: 600 * time.Millisecond,
		ToContent: 3300 * time.Millisecond, NexiqdReady: 4200 * time.Millisecond, Total: 6400 * time.Millisecond,
	}
	if r != want {
		t.Fatalf("got %+v, want %+v", r, want)
	}
	text := r.Text(10 * time.Second)
	for _, s := range []string{"stopwatch", "1.80 s", "Within the 10 s budget"} {
		if !strings.Contains(text, s) {
			t.Errorf("text lacks %q:\n%s", s, text)
		}
	}
	if !strings.Contains(r.Text(5*time.Second), "Over the 5 s budget by 1.40 s") {
		t.Error("over budget not said")
	}
}

func TestMissingMarksAndUnitsLeaveStagesEmpty(t *testing.T) {
	r, err := Collect(fakeShow(map[string]string{
		"":                    "UserspaceTimestampMonotonic=1800000\n",
		"nexiq-shell.service": "ExecMainStartTimestampMonotonic=0\n",
		"nexiqd.service":      "ActiveEnterTimestampMonotonic=garbage\n",
	}), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if r.Kernel != 1800*time.Millisecond || r.ToShell != 0 || r.FirstFrame != 0 || r.Total != 0 || r.NexiqdReady != 0 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.Text(10*time.Second), "No content shown yet") {
		t.Error("an unfinished boot should say so")
	}
	if _, err := Collect(fakeShow(map[string]string{}), t.TempDir()); err == nil {
		t.Fatal("systemctl failing is an error")
	}
}
