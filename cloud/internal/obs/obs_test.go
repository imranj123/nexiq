package obs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestContextAttributesAreLogged(t *testing.T) {
	var buf bytes.Buffer
	log := NewLogger(&buf, "json", slog.LevelInfo)

	ctx := With(context.Background(), slog.String("request_id", "req_1"))
	// Annotations made deeper in the request reach records logged later with
	// the outer context — the access log learns the organization this way.
	inner := ctx
	Annotate(inner, slog.String("org_id", "org_1"))
	Annotate(inner, slog.String("org_id", "org_2")) // replaced, not duplicated
	log.InfoContext(ctx, "done")

	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatalf("%v: %s", err, buf.String())
	}
	if rec["request_id"] != "req_1" || rec["org_id"] != "org_2" {
		t.Fatalf("record = %v", rec)
	}
	if strings.Count(buf.String(), "org_id") != 1 {
		t.Fatalf("org_id logged twice: %s", buf.String())
	}
}

func TestWithDoesNotLeakIntoTheParent(t *testing.T) {
	var buf bytes.Buffer
	log := NewLogger(&buf, "json", slog.LevelInfo)
	parent := With(context.Background(), slog.String("a", "1"))
	child := With(parent, slog.String("b", "2"))
	Annotate(child, slog.String("c", "3"))
	log.InfoContext(parent, "parent")
	if s := buf.String(); strings.Contains(s, `"b"`) || strings.Contains(s, `"c"`) {
		t.Fatalf("child attributes leaked into the parent: %s", s)
	}
}

func TestAnnotateWithoutScopeIsHarmless(t *testing.T) {
	Annotate(context.Background(), slog.String("k", "v"))
}

func TestReadiness(t *testing.T) {
	var h Health
	h.Add("database", func(context.Context) error { return nil })
	srv := httptest.NewServer(AdminHandler(NewRegistry(), &h))
	defer srv.Close()

	get := func(path string) (int, map[string]any) {
		t.Helper()
		res, err := http.Get(srv.URL + path) //nolint:noctx // test
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var body map[string]any
		_ = json.NewDecoder(res.Body).Decode(&body)
		return res.StatusCode, body
	}

	if code, _ := get("/livez"); code != http.StatusOK {
		t.Fatalf("livez = %d", code)
	}
	if code, body := get("/readyz"); code != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("readyz = %d %v", code, body)
	}

	h.Add("schema", func(context.Context) error { return errors.New("behind") })
	code, body := get("/readyz")
	if code != http.StatusServiceUnavailable {
		t.Fatalf("readyz with a failing check = %d", code)
	}
	if checks := body["checks"].(map[string]any); checks["schema"] != "behind" || checks["database"] != "ok" {
		t.Fatalf("checks = %v", checks)
	}

	var d Health
	d.SetDraining()
	if ok, res := d.Ready(context.Background()); ok || res["shutdown"] != "draining" {
		t.Fatalf("draining: ok=%v %v", ok, res)
	}
}

func TestMetricsEndpoint(t *testing.T) {
	srv := httptest.NewServer(AdminHandler(NewRegistry(), &Health{}))
	defer srv.Close()
	res, err := http.Get(srv.URL + "/metrics") //nolint:noctx // test
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(res.Body)
	for _, want := range []string{"nexiq_build_info", "go_goroutines", "process_"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("metrics lack %s", want)
		}
	}
}
