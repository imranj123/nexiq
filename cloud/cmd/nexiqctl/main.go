// Command nexiqctl performs control-plane bootstrap tasks that cannot be done
// from the consoles: creating the first platform administrator, and seeding a
// development database.
package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"strings"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/config"
	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/jobs"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "create-platform-admin", "create-master-admin", "seed-demo", "seed-review", "os-release", "media-optimize-720":
	default:
		usage()
	}
	if err := run(context.Background(), os.Args[1], os.Args[2:]); err != nil {
		log.Fatalf("nexiqctl: %v", err)
	}
}

func run(ctx context.Context, cmd string, args []string) error {
	dbURL := os.Getenv("NEXIQ_DATABASE_URL")
	if dbURL == "" {
		return errors.New("NEXIQ_DATABASE_URL is required")
	}
	pool, err := db.Open(ctx, dbURL, db.Options{MaxConns: 4, AppName: "nexiqctl", Platform: true})
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer pool.Close()
	// A fresh database has no tables yet: bring the schema up first.
	if err := db.Migrate(ctx, pool, slog.New(slog.NewTextHandler(os.Stderr, nil))); err != nil {
		return err
	}
	s := store.New(pool, nil) // a platform tool: it acts across organizations

	switch cmd {
	case "create-platform-admin", "create-master-admin":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		email := fs.String("email", "", "email address")
		password := fs.String("password", "", "password (visible to other processes; prefer stdin)")
		name := fs.String("name", "", "display name")
		_ = fs.Parse(args)
		if *email == "" {
			return errors.New("-email is required")
		}
		if *password == "" {
			pw, err := readPassword(os.Stdin)
			if err != nil {
				return err
			}
			*password = pw
		}
		user, err := createPlatformAdmin(ctx, s, *email, *password, *name)
		if errors.Is(err, store.ErrEmailTaken) {
			// Bootstrap jobs re-run; an existing account is left untouched.
			fmt.Printf("account %s already exists; nothing to do\n", *email)
			return nil
		}
		if err != nil {
			return err
		}
		fmt.Printf("created platform administrator %s (%s); an authenticator app is set up at the first sign-in\n",
			user.Email, user.ID)

	case "seed-demo":
		if env := os.Getenv("NEXIQ_ENV"); env != "" && env != "development" {
			return errors.New("seed-demo uses a published password and TOTP secret: development only")
		}
		if _, err := s.OrgBySlug(ctx, "acme"); err == nil {
			fmt.Println("org acme already exists; nothing to do")
			return nil
		}
		box, err := devSecretBox()
		if err != nil {
			return err
		}
		if err := seedDemo(ctx, s, box); err != nil {
			return err
		}
		fmt.Printf("seeded org acme. Every account's password is %s:\n", DemoPassword)
		for _, m := range demoMembers {
			fmt.Printf("  %-22s %s\n", m.email, m.role)
		}
		fmt.Printf("The owner signs in with an authenticator; add this secret to one: %s\n", DemoTOTPSecret)
		fmt.Printf("  %s\n", auth.TOTPURI("NEXIQ", "owner@acme.test", DemoTOTPSecret))

	case "seed-review":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		email := fs.String("email", "", "the reviewer's email address")
		password := fs.String("password", "", "their password (visible to other processes; prefer stdin)")
		_ = fs.Parse(args)
		if *email == "" {
			return errors.New("-email is required")
		}
		if *password == "" {
			pw, err := readPassword(os.Stdin)
			if err != nil {
				return err
			}
			*password = pw
		}
		org, err := seedReview(ctx, s, *email, *password)
		if err != nil {
			return err
		}
		fmt.Printf("organization %s (%s) is ready; %s signs in to it as an admin, with no second factor.\n"+
			"Claim simulated screens into it (nexiq-sim) so the reviewer has a fleet to look at.\n", org.Slug, org.ID, *email)

	case "os-release":
		if len(args) == 0 || args[0] != "import" {
			usage()
		}
		fs := flag.NewFlagSet("os-release import", flag.ExitOnError)
		file := fs.String("file", "", "the .raucb bundle")
		version := fs.String("version", "", "its version (RAUC_MF_VERSION)")
		compatible := fs.String("compatible", "", "its compatible, e.g. nexiq-signage-rpi4_64")
		channel := fs.String("channel", "dev", "dev, beta or stable")
		notes := fs.String("notes", "", "what changed")
		_ = fs.Parse(args[1:])
		if *file == "" || *version == "" || *compatible == "" {
			return errors.New("-file, -version and -compatible are required")
		}
		cfg, err := config.FromEnvironment()
		if err != nil {
			return err
		}
		objects, err := storage.New(storage.Config{
			Endpoint: cfg.S3.Endpoint, PublicEndpoint: cfg.S3.PublicEndpoint, Region: cfg.S3.Region,
			Bucket: cfg.S3.Bucket, AccessKey: cfg.S3.AccessKey, SecretKey: cfg.S3.SecretKey, PathStyle: cfg.S3.PathStyle,
		})
		if err != nil {
			return err
		}
		rel, err := importRelease(ctx, s, objects, *file, store.NewRelease{
			Version: *version, Compatible: *compatible, Channel: *channel, Notes: *notes,
		})
		if errors.Is(err, store.ErrReleaseExists) {
			fmt.Printf("%s %s is already registered; nothing to do\n", *compatible, *version)
			return nil
		}
		if err != nil {
			return err
		}
		fmt.Printf("registered %s %s on %s: %s (%d bytes, sha256 %s)\n", rel.Compatible, rel.Version, rel.Channel,
			rel.ID, rel.Size, rel.SHA256)

	case "media-optimize-720":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		org := fs.String("org", "", "organization ID")
		asset := fs.String("asset", "", "stored video asset ID")
		_ = fs.Parse(args)
		if *org == "" || *asset == "" {
			return errors.New("-org and -asset are required")
		}
		queue, err := jobs.NewQueue(pool)
		if err != nil {
			return err
		}
		if err := queue.OptimizeVideo720(ctx, s, *org, *asset); err != nil {
			return err
		}
		fmt.Printf("Queued 720p optimization for %s\n", *asset)

	default:
		usage()
	}
	return nil
}

// importRelease uploads a bundle file and registers it ready, with the
// checksum screens verify.
func importRelease(ctx context.Context, s *store.Store, objects *storage.Store, path string, n store.NewRelease) (*store.Release, error) {
	f, err := os.Open(path) //nolint:gosec // G304: an operator's own file
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	n.DeclaredSize = st.Size()
	n.BundleKey = "ota/" + n.Compatible + "/" + n.Version + ".raucb"
	rel, err := s.CreateRelease(ctx, n)
	if err != nil {
		return nil, err
	}
	// Hash it, then send the file itself: the upload needs a body it can
	// rewind.
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	if err := objects.Put(ctx, rel.BundleKey, f, st.Size(), "application/octet-stream"); err != nil {
		_, _ = s.MarkReleaseFailed(ctx, rel.ID, "upload failed: "+err.Error())
		return nil, err
	}
	if _, err := s.MarkReleaseVerifying(ctx, rel.ID); err != nil {
		return nil, err
	}
	return s.MarkReleaseReady(ctx, rel.ID, hex.EncodeToString(h.Sum(nil)), st.Size())
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: nexiqctl create-platform-admin -email <e> [-name <n>] < password-file")
	fmt.Fprintln(os.Stderr, "       nexiqctl seed-demo      (development only)")
	fmt.Fprintln(os.Stderr, "       nexiqctl seed-review -email <address> [-password <p>]   (password on stdin by default)")
	fmt.Fprintln(os.Stderr, "       nexiqctl os-release import -file <bundle.raucb> -version <v> -compatible <c> [-channel dev|beta|stable] [-notes <n>]")
	fmt.Fprintln(os.Stderr, "       nexiqctl media-optimize-720 -org <org> -asset <id>")
	os.Exit(2)
}

// readPassword reads the first line of r, so a password never has to appear
// on the command line.
func readPassword(r io.Reader) (string, error) {
	line, err := bufio.NewReader(io.LimitReader(r, 4096)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read the password from stdin: %w", err)
	}
	pw := strings.TrimRight(line, "\r\n")
	if pw == "" {
		return "", errors.New("no password: pass it on stdin (or -password)")
	}
	return pw, nil
}

// createPlatformAdmin makes a platform administrator. It has no second
// factor yet: the first sign-in sets one up, as staff must have one.
func createPlatformAdmin(ctx context.Context, s *store.Store, email, password, name string) (*store.User, error) {
	if err := auth.CheckPassword(password, email); err != nil {
		return nil, err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	return s.CreateAccount(ctx, store.NewAccount{
		Email: email, PasswordHash: hash, Name: name,
		PlatformRole: store.PlatformAdmin, EmailVerified: true,
	})
}

// ReviewSlug is the organization app store reviewers are given.
const ReviewSlug = "app-review"

// seedReview makes, or brings back to a known state, the organization app
// store reviewers sign in to: on the enterprise plan (no trial cap, no
// dunning), no second factor required, and one admin whose password is
// reset to password. Running it again is how the password is rotated.
func seedReview(ctx context.Context, s *store.Store, email, password string) (*store.Organization, error) {
	if err := auth.CheckPassword(password, email); err != nil {
		return nil, err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	var org *store.Organization
	err = s.InTx(ctx, func(tx *store.Store) error {
		org, err = tx.OrgBySlug(ctx, ReviewSlug)
		if errors.Is(err, store.ErrNotFound) {
			if org, err = tx.CreateOrg(ctx, "App Review", ReviewSlug); err != nil {
				return err
			}
			if _, err := tx.CreateWorkspace(ctx, org.ID, "Showroom"); err != nil {
				return err
			}
		}
		if err != nil {
			return err
		}
		if org, err = tx.SetOrgPlan(ctx, org.ID, "enterprise"); err != nil {
			return err
		}
		if org.MFARequired {
			if org, err = tx.SetOrgMFARequired(ctx, org.ID, false); err != nil {
				return err
			}
		}
		u, err := tx.UserByEmail(ctx, email)
		switch {
		case errors.Is(err, store.ErrNotFound):
			u, err = tx.CreateAccount(ctx, store.NewAccount{Email: email, PasswordHash: hash, Name: "App Review", EmailVerified: true})
			if err != nil {
				return err
			}
		case err != nil:
			return err
		case u.IsStaff():
			return fmt.Errorf("%s is platform staff: use another address for the reviewer", email)
		default:
			if err := tx.SetPassword(ctx, u.ID, hash); err != nil {
				return err
			}
		}
		if _, err := tx.MembershipOf(ctx, org.ID, u.ID); errors.Is(err, store.ErrNotFound) {
			_, err = tx.AddMembership(ctx, org.ID, u.ID, store.RoleAdmin, nil)
			return err
		} else if err != nil {
			return err
		}
		_, err = tx.UpdateMembership(ctx, org.ID, u.ID, store.RoleAdmin, nil)
		return err
	})
	return org, err
}

// The demo organization's published credentials. seed-demo refuses to run
// outside development.
const (
	DemoPassword   = "nexiq-demo-password"              //nolint:gosec // G101: a published development password
	DemoTOTPSecret = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP" //nolint:gosec // G101: a published development secret
)

var demoMembers = []struct{ email, name, role string }{
	{"owner@acme.test", "Ada Owner", store.RoleOwner},
	{"admin@acme.test", "Alan Admin", store.RoleAdmin},
	{"publisher@acme.test", "Grace Publisher", store.RolePublisher},
	{"editor@acme.test", "Edsger Editor", store.RoleEditor},
	{"viewer@acme.test", "Vint Viewer", store.RoleViewer},
}

// devSecretBox seals with the data key the cloud uses, so the seeded
// owner's authenticator works when the cloud signs them in.
func devSecretBox() (*auth.SecretBox, error) {
	cfg, err := config.FromEnvironment()
	if err != nil {
		return nil, err
	}
	return auth.NewSecretBox(cfg.DataKey, cfg.DataKeyPrevious...)
}

func seedDemo(ctx context.Context, s *store.Store, box *auth.SecretBox) error {
	hash, err := auth.HashPassword(DemoPassword)
	if err != nil {
		return err
	}
	sealed, err := box.Seal(DemoTOTPSecret, "totp")
	if err != nil {
		return err
	}
	return s.InTx(ctx, func(tx *store.Store) error {
		org, err := tx.CreateOrg(ctx, "Acme Coffee", "acme")
		if err != nil {
			return err
		}
		for _, m := range demoMembers {
			u, err := tx.CreateAccount(ctx, store.NewAccount{Email: m.email, PasswordHash: hash, Name: m.name, EmailVerified: true})
			if err != nil {
				return err
			}
			if _, err := tx.AddMembership(ctx, org.ID, u.ID, m.role, nil); err != nil {
				return err
			}
			if m.role == store.RoleOwner {
				if err := tx.EnableMFA(ctx, u.ID, sealed, nil); err != nil {
					return err
				}
			}
		}
		_, err = tx.CreateWorkspace(ctx, org.ID, "Lobby")
		return err
	})
}
