package media_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nexiq/signage/cloud/internal/media"
)

func tool(t *testing.T) *media.Tool {
	t.Helper()
	m, err := media.New(t.TempDir())
	if err != nil {
		t.Skip("needs ffmpeg and ffprobe:", err)
	}
	return m
}

// fixture makes a file with ffmpeg's built-in sources (lavfi).
func fixture(t *testing.T, name string, args ...string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), name)
	cmd := exec.Command("ffmpeg", append(append([]string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}, args...), out)...) //nolint:gosec // G204: test fixtures
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture %s: %v %s", name, err, b)
	}
	// As the pipeline sees files: no extension to go by.
	bare := strings.TrimSuffix(out, filepath.Ext(out))
	if err := os.Rename(out, bare); err != nil {
		t.Fatal(err)
	}
	return bare
}

func refused(t *testing.T, err error, code string) {
	t.Helper()
	if got, ok := media.RefusalCode(err); !ok || got != code {
		t.Fatalf("want refusal %s, got %v", code, err)
	}
}

func TestAVideoGetsBothRenditionsAndAThumbnail(t *testing.T) {
	m := tool(t)
	ctx := context.Background()
	src := fixture(t, "clip.mov", "-f", "lavfi", "-i", "testsrc=size=640x360:rate=25:duration=2",
		"-f", "lavfi", "-i", "sine=duration=2", "-c:v", "libx264", "-c:a", "aac", "-shortest")
	info, err := m.Probe(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	if info.Kind != "video" || info.Width != 640 || info.Height != 360 || !info.HasAudio || info.DurationMs < 1900 {
		t.Fatalf("probe: %+v", info)
	}
	for _, p := range []string{media.ProfileH264, media.ProfileHEVC} {
		out, err := m.Video(ctx, src, info, p)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		codec := probeCodec(t, out.Path)
		if out.Width != 640 || out.Height != 360 || out.ContentType != "video/mp4" || codec != p {
			t.Fatalf("%s: %+v codec %s", p, out, codec)
		}
	}
	thumb, err := m.Thumbnail(ctx, src, info)
	if err != nil {
		t.Fatal(err)
	}
	ti, err := m.Probe(ctx, thumb)
	if err != nil || ti.Kind != "image" || ti.Width != 480 || ti.Height != 270 {
		t.Fatalf("thumbnail: %+v %v", ti, err)
	}
}

func TestLargeVideosAreScaledIntoTheirBoxPortraitToo(t *testing.T) {
	m := tool(t)
	ctx := context.Background()
	src := fixture(t, "tall.mp4", "-f", "lavfi", "-i", "testsrc=size=1440x2560:rate=10:duration=1", "-c:v", "libx264", "-preset", "ultrafast")
	info, err := m.Probe(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	out, err := m.Video(ctx, src, info, media.ProfileH264)
	if err != nil {
		t.Fatal(err)
	}
	// A portrait source fits 1080×1920, not 1920×1080.
	if out.Width != 1080 || out.Height != 1920 {
		t.Fatalf("h264 of a 1440×2560 source: %d×%d", out.Width, out.Height)
	}
	out, err = m.Video(ctx, src, info, media.ProfileH264720)
	if err != nil {
		t.Fatal(err)
	}
	if out.Width != 720 || out.Height != 1280 {
		t.Fatalf("h264-720 of a 1440×2560 source: %d×%d", out.Width, out.Height)
	}
}

func TestPicturesAreShownAsTheyAreUnlessTooLarge(t *testing.T) {
	m := tool(t)
	ctx := context.Background()
	small := fixture(t, "small.jpg", "-f", "lavfi", "-i", "color=c=blue:size=800x600", "-frames:v", "1")
	info, err := m.Probe(ctx, small)
	if err != nil {
		t.Fatal(err)
	}
	if info.Kind != "image" || info.ContentType != "image/jpeg" {
		t.Fatalf("probe: %+v", info)
	}
	if _, made, err := m.Image(ctx, small, info); err != nil || made {
		t.Fatalf("a small JPEG was converted: %v %v", made, err)
	}
	big := fixture(t, "big.png", "-f", "lavfi", "-i", "color=c=red:size=5000x3000", "-frames:v", "1")
	info, err = m.Probe(ctx, big)
	if err != nil {
		t.Fatal(err)
	}
	out, made, err := m.Image(ctx, big, info)
	if err != nil || !made || out.ContentType != "image/jpeg" || out.Width != 3600 || out.Height != 2160 {
		t.Fatalf("a 5000×3000 PNG: %+v %v %v", out, made, err)
	}
	transparent := fixture(t, "alpha.png", "-f", "lavfi", "-i", "color=c=red@0.5:size=4000x100,format=rgba", "-frames:v", "1")
	info, err = m.Probe(ctx, transparent)
	if err != nil {
		t.Fatal(err)
	}
	if out, _, err := m.Image(ctx, transparent, info); err != nil || out.ContentType != "image/png" {
		t.Fatalf("a transparent PNG kept its transparency: %+v %v", out, err)
	}
}

// Nothing but the listed demuxers and plain files: a playlist naming a local
// file is not followed.
func TestOnlyPlainImagesAndVideosAreAccepted(t *testing.T) {
	m := tool(t)
	ctx := context.Background()
	dir := t.TempDir()
	for name, body := range map[string]string{
		"notes.txt":     "just some text",
		"list.m3u8":     "#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXTINF:1,\nfile:/etc/passwd\n#EXT-X-ENDLIST\n",
		"list.ffconcat": "ffconcat version 1.0\nfile /etc/hostname\n",
		"page.html":     "<html><body>hello</body></html>",
	} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := m.Probe(ctx, p)
		refused(t, err, media.ErrUnsupported)
	}
	audio := fixture(t, "tone.m4a", "-f", "lavfi", "-i", "sine=duration=1", "-c:a", "aac")
	_, err := m.Probe(ctx, audio)
	refused(t, err, media.ErrUnsupported)
}

func probeCodec(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=codec_name", "-of", "csv=p=0", path).Output() //nolint:gosec // G204: test
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// ---- importing -------------------------------------------------------------------

func TestPublicAddresses(t *testing.T) {
	for addr, public := range map[string]bool{
		"93.184.216.34": true, "2606:2800:220:1:248:1893:25c8:1946": true,
		"127.0.0.1": false, "10.1.2.3": false, "172.16.0.1": false, "192.168.1.1": false, "169.254.169.254": false,
		"100.64.0.1": false, "0.0.0.0": false, "::1": false, "fd00::1": false, "fe80::1": false, "::ffff:10.0.0.1": false,
		"64:ff9b::a00:1": false, "224.0.0.1": false,
	} {
		if got := media.Public(netip.MustParseAddr(addr)); got != public {
			t.Errorf("Public(%s) = %v", addr, got)
		}
	}
}

func TestImportsNeverReachPrivateAddresses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("secret")) }))
	defer srv.Close()
	var buf bytes.Buffer
	_, err := media.NewFetcher(1<<20, false).Fetch(context.Background(), srv.URL+"/x.png", &buf)
	refused(t, err, media.ErrFetch)
	if buf.Len() != 0 {
		t.Fatal("read from a private address")
	}
	// A public-looking name redirecting inside is refused on the hop.
	pub := httptest.NewServer(http.RedirectHandler(srv.URL, http.StatusFound))
	defer pub.Close()
	_, err = media.NewFetcher(1<<20, false).Fetch(context.Background(), pub.URL, &buf)
	refused(t, err, media.ErrFetch)
	for _, u := range []string{"file:///etc/passwd", "gopher://x", "ftp://example.com/a"} {
		_, err := media.NewFetcher(1<<20, true).Fetch(context.Background(), u, &buf)
		refused(t, err, media.ErrFetch)
	}
}

func TestImportsAreCappedAndDataURLsDecoded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(bytes.Repeat([]byte("x"), 2000))
	}))
	defer srv.Close()
	f := media.NewFetcher(1000, true)
	var buf bytes.Buffer
	_, err := f.Fetch(context.Background(), srv.URL+"/big", &buf)
	refused(t, err, media.ErrTooLarge)
	_, err = f.Fetch(context.Background(), srv.URL+"/missing", io.Discard)
	refused(t, err, media.ErrFetch)
	buf.Reset()
	n, err := f.Fetch(context.Background(), "data:image/png;base64,aGVsbG8=", &buf)
	if err != nil || n != 5 || buf.String() != "hello" {
		t.Fatalf("data: URL: %d %q %v", n, buf.String(), err)
	}
	buf.Reset()
	if _, err := f.Fetch(context.Background(), "DATA:text/plain,a%20b", &buf); err != nil || buf.String() != "a b" {
		t.Fatalf("percent-encoded data: URL: %q %v", buf.String(), err)
	}
}

// ---- scanning --------------------------------------------------------------------

// fakeClamd answers INSTREAM like clamd, finding "EICAR" in the stream.
func fakeClamd(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				r := bufio.NewReader(c)
				if cmd, _ := r.ReadString(0); cmd != "zINSTREAM\x00" {
					return
				}
				var data []byte
				for {
					var n uint32
					if binary.Read(r, binary.BigEndian, &n) != nil {
						return
					}
					if n == 0 {
						break
					}
					chunk := make([]byte, n)
					if _, err := io.ReadFull(r, chunk); err != nil {
						return
					}
					data = append(data, chunk...)
				}
				if bytes.Contains(data, []byte("EICAR")) {
					_, _ = c.Write([]byte("stream: Eicar-Test-Signature FOUND\x00"))
				} else {
					_, _ = c.Write([]byte("stream: OK\x00"))
				}
			}(c)
		}
	}()
	return ln.Addr().String()
}

func TestScanningWithClamd(t *testing.T) {
	s := media.Scanner{Addr: fakeClamd(t)}
	if err := s.Scan(context.Background(), strings.NewReader(strings.Repeat("clean ", 300000))); err != nil {
		t.Fatalf("clean file: %v", err)
	}
	refused(t, s.Scan(context.Background(), strings.NewReader("X5O!P%@AP EICAR test")), media.ErrInfected)
	if err := (media.Scanner{Addr: "127.0.0.1:1"}).Scan(context.Background(), strings.NewReader("x")); err == nil {
		t.Fatal("no clamd, no error")
	} else if _, ok := media.RefusalCode(err); ok {
		t.Fatal("clamd being down refused the file instead of retrying")
	}
}

// A work directory that does not exist yet is made, so a worker pointed at a
// fresh path (a container's /tmp/media-work) can convert its first file.
func TestNewMakesWorkDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "media-work")
	_, _ = media.New(dir) // the dir is made before ffmpeg is looked for
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Fatalf("work dir %s not made: %v", dir, err)
	}
}
