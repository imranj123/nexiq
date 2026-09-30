// Command nexiq-cloud runs the NEXIQ control plane.
//
//	nexiq-cloud api        HTTP API and admin web app
//	nexiq-cloud gateway    device websockets
//	nexiq-cloud worker     background jobs
//	nexiq-cloud all        all three in one process (development, small installs)
//	nexiq-cloud migrate    apply database migrations, then exit
//	nexiq-cloud openapi    print the API's OpenAPI document (YAML) and exit
//	nexiq-cloud check URL  GET URL; exit 0 on a 2xx (health checks: the image has no curl)
//	nexiq-cloud version    print the release and exit
//
// Configuration comes from NEXIQ_* environment variables; see cloud/README.md.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/app"
	"github.com/nexiq/signage/cloud/internal/config"
	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/obs"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 2 && args[0] == "check" {
		return check(args[1], stdout, stderr) //nolint:gosec // G602: len(args) == 2 is checked above
	}
	if len(args) != 1 {
		usage(stderr)
		return 2
	}
	var roles []app.Role
	switch cmd := args[0]; cmd {
	case "version":
		b, _ := json.Marshal(obs.BuildInfo())
		fmt.Fprintln(stdout, string(b))
		return 0
	case "migrate":
		return migrate(stderr)
	case "openapi":
		b, err := api.SpecYAML()
		if err != nil {
			fmt.Fprintf(stderr, "nexiq-cloud: openapi: %v\n", err)
			return 1
		}
		_, _ = stdout.Write(b)
		return 0
	case "api", "gateway", "worker", "media-worker":
		roles = []app.Role{app.Role(cmd)}
	case "all":
		roles = app.DefaultRoles()
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	default:
		usage(stderr)
		return 2
	}

	cfg, log, ok := setup(stderr)
	if !ok {
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := app.Run(ctx, cfg, log, roles); err != nil {
		log.Error("exiting", "err", err)
		return 1
	}
	return 0
}

func migrate(stderr io.Writer) int {
	cfg, log, ok := setup(stderr)
	if !ok {
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	pool, err := db.Open(ctx, cfg.DatabaseURL, db.Options{MaxConns: 4, AppName: "nexiq-cloud-migrate", Platform: true})
	if err != nil {
		log.Error("connect", "err", err)
		return 1
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool, log); err != nil {
		log.Error("migrate", "err", err)
		return 1
	}
	log.Info("database schema is current")
	return 0
}

func setup(stderr io.Writer) (*config.Config, *slog.Logger, bool) {
	cfg, err := config.FromEnvironment()
	if err != nil {
		fmt.Fprintf(stderr, "nexiq-cloud: configuration:\n%v\n", err)
		return nil, nil, false
	}
	log := obs.NewLogger(stderr, cfg.LogFormat, cfg.LogLevel)
	slog.SetDefault(log)
	// Before anything sizes itself from the memory limit (password hashing).
	if n := obs.SetMemoryLimit(); n > 0 {
		log.Info("memory limit from the container", "gomemlimit_bytes", n)
	}
	return cfg, log, true
}

// check GETs url and succeeds on a 2xx answer within five seconds. The image
// is distroless, so Helm tests and health checks use this instead of curl.
func check(url string, stdout, stderr io.Writer) int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil) //nolint:gosec // G704: the operator names the URL to probe
	if err != nil {
		fmt.Fprintf(stderr, "check: %v\n", err)
		return 2
	}
	res, err := http.DefaultClient.Do(req) //nolint:gosec // G704: as above
	if err != nil {
		fmt.Fprintf(stderr, "check %s: %v\n", url, err)
		return 1
	}
	defer func() { _ = res.Body.Close() }()
	fmt.Fprintf(stdout, "%s %s\n", url, res.Status)
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return 1
	}
	return 0
}

func usage(w io.Writer) {
	fmt.Fprint(w, `usage: nexiq-cloud <command>

  api        serve the HTTP API and the admin web app
  gateway    hold device websocket connections
  worker     run background jobs
  media-worker  check and convert uploaded media (needs ffmpeg)
  all        run api, gateway and worker in one process (and the media
             worker where ffmpeg is installed)
  migrate    apply database migrations and exit
  openapi    print the API's OpenAPI document (YAML) and exit
  check URL  GET URL and exit 0 on a 2xx answer
  version    print the release and exit
`)
}
