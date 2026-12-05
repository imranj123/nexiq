// Package media checks and converts what people upload into what screens
// play: ffprobe to learn what a file really is, ffmpeg to make the
// renditions (docs/superpowers/plans/2026-09-27-p8-media-and-playback.md).
//
// Uploads are untrusted input to a large C parser. ffprobe and ffmpeg run
// with the file protocol only and a fixed list of demuxers, so no file can
// make them open another (an HLS or concat playlist naming local paths), in
// their own process, bounded in time, in the media worker's own pod.
package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Reasons a file is refused, stored as media_assets.error.
const (
	ErrUnsupported = "unsupported_type"
	ErrTooLarge    = "too_large"
	ErrUnreadable  = "unreadable"
	ErrInfected    = "infected"
	ErrFetch       = "fetch_failed"
	ErrInternal    = "internal"
)

// Refusal is a file the pipeline will not take; Code is one of the Err*
// reasons. Anything else that fails is worth retrying.
type Refusal struct {
	Code   string
	Detail string
}

func (r *Refusal) Error() string { return "media: " + r.Code + ": " + r.Detail }

func refuse(code, format string, args ...any) error {
	return &Refusal{Code: code, Detail: fmt.Sprintf(format, args...)}
}

// RefusalCode is err's reason when it is a Refusal.
func RefusalCode(err error) (string, bool) {
	var r *Refusal
	if errors.As(err, &r) {
		return r.Code, true
	}
	return "", false
}

// Limits on what is accepted.
const (
	// MaxPixels refuses decompression bombs: a 16K square.
	MaxPixels   = 16384 * 16384
	MaxDuration = 4 * time.Hour
)

// Demuxers ffprobe and ffmpeg may use: stills and the containers phones and
// editors write. Nothing that reads other files or URLs.
var (
	imageFormats = map[string]string{
		"png_pipe": "image/png", "jpeg_pipe": "image/jpeg", "webp_pipe": "image/webp", "gif": "image/gif",
	}
	videoFormats = map[string]string{"mov": "video/mp4", "matroska": "video/x-matroska"}
	formatList   = "png_pipe,jpeg_pipe,webp_pipe,gif,mov,matroska"
)

// Info is what a file turned out to be.
type Info struct {
	Kind        string // image or video
	ContentType string
	Width       int // as displayed: rotation applied
	Height      int
	DurationMs  int64
	HasAudio    bool
	HasAlpha    bool
	Format      string // the demuxer's short name
}

// Tool runs ffprobe and ffmpeg.
type Tool struct {
	FFprobe, FFmpeg string
	// WorkDir holds intermediate files; os.TempDir when empty.
	WorkDir string
}

// New finds ffprobe and ffmpeg on the PATH and makes workDir if it is set and
// missing, so a bad path fails at start rather than on every job.
func New(workDir string) (*Tool, error) {
	if workDir != "" {
		if err := os.MkdirAll(workDir, 0o700); err != nil {
			return nil, fmt.Errorf("media: work dir: %w", err)
		}
	}
	probe, err := exec.LookPath("ffprobe")
	if err != nil {
		return nil, fmt.Errorf("media: ffprobe not found: %w", err)
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, fmt.Errorf("media: ffmpeg not found: %w", err)
	}
	return &Tool{FFprobe: probe, FFmpeg: ffmpeg, WorkDir: workDir}, nil
}

// safeInput is how every input is opened.
var safeInput = []string{"-protocol_whitelist", "file", "-format_whitelist", formatList}

type probeOut struct {
	Format struct {
		FormatName string `json:"format_name"`
		Duration   string `json:"duration"`
	} `json:"format"`
	Streams []struct {
		CodecType   string `json:"codec_type"`
		CodecName   string `json:"codec_name"`
		Width       int    `json:"width"`
		Height      int    `json:"height"`
		PixFmt      string `json:"pix_fmt"`
		Disposition struct {
			AttachedPic int `json:"attached_pic"`
		} `json:"disposition"`
		SideData []struct {
			Rotation float64 `json:"rotation"`
		} `json:"side_data_list"`
	} `json:"streams"`
}

// Probe says what the file at path is, or refuses it.
func (t *Tool) Probe(ctx context.Context, path string) (Info, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	args := append([]string{"-v", "error"}, safeInput...)
	args = append(args, "-print_format", "json", "-show_format", "-show_streams", "file:"+path)
	out, err := t.run(ctx, t.FFprobe, args...)
	if err != nil {
		return Info{}, refuse(ErrUnsupported, "not an image or video this system reads")
	}
	var p probeOut
	if err := json.Unmarshal(out, &p); err != nil {
		return Info{}, refuse(ErrUnreadable, "ffprobe output: %v", err)
	}
	demuxer := strings.Split(p.Format.FormatName, ",")[0]
	info := Info{Format: demuxer}
	if ct, ok := imageFormats[demuxer]; ok {
		info.Kind, info.ContentType = "image", ct
	} else if ct, ok := videoFormats[demuxer]; ok {
		info.Kind, info.ContentType = "video", ct
	} else {
		return Info{}, refuse(ErrUnsupported, "format %q", p.Format.FormatName)
	}
	video := false
	for _, s := range p.Streams {
		switch {
		case s.CodecType == "video" && s.Disposition.AttachedPic == 0 && !video:
			video = true
			info.Width, info.Height = s.Width, s.Height
			info.HasAlpha = hasAlpha(s.PixFmt)
			for _, sd := range s.SideData {
				if r := int(sd.Rotation) % 180; r == 90 || r == -90 {
					info.Width, info.Height = info.Height, info.Width
				}
			}
		case s.CodecType == "audio":
			info.HasAudio = true
		}
	}
	if !video || info.Width <= 0 || info.Height <= 0 {
		return Info{}, refuse(ErrUnsupported, "no picture in it")
	}
	if info.Width*info.Height > MaxPixels {
		return Info{}, refuse(ErrTooLarge, "%d×%d pixels", info.Width, info.Height)
	}
	if info.Kind == "video" {
		d, _ := strconv.ParseFloat(p.Format.Duration, 64)
		info.DurationMs = int64(d * 1000)
		if info.DurationMs <= 0 {
			return Info{}, refuse(ErrUnreadable, "a video without a length")
		}
		if time.Duration(info.DurationMs)*time.Millisecond > MaxDuration {
			return Info{}, refuse(ErrTooLarge, "longer than %s", MaxDuration)
		}
	}
	return info, nil
}

// Temp makes an empty work file for a caller's input (a downloaded
// original), named the way the tool needs.
func (t *Tool) Temp() (string, error) { return t.temp() }

// hasAlpha: pixel formats that carry transparency (a palette may).
func hasAlpha(pix string) bool {
	for _, p := range []string{"yuva", "ya", "gbrap"} {
		if strings.HasPrefix(pix, p) {
			return true
		}
	}
	for _, p := range []string{"rgba", "bgra", "argb", "abgr"} {
		if strings.Contains(pix, p) {
			return true
		}
	}
	return pix == "pal8"
}

// Output is a file ffmpeg made.
type Output struct {
	Path          string
	ContentType   string
	Width, Height int
}

// box is the largest picture a profile makes, landscape; a portrait source
// gets the same box turned (portrait screens are common in signage).
func box(info Info, long, short int) (int, int) {
	if info.Height > info.Width {
		return short, long
	}
	return long, short
}

func scaleFilter(w, h int) string {
	return fmt.Sprintf("scale=w='min(%d,iw)':h='min(%d,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2", w, h)
}

// Profiles of the video renditions: what each screen family decodes in
// hardware.
const (
	ProfileH264720 = "h264-720" // Pi 3 and Zero 2 W: up to 720p30
	ProfileH264    = "h264"     // Pi 4: up to 1080p30
	ProfileHEVC    = "hevc"     // Pi 5 decoder: up to 2160p60
)

// Video makes a rendition of the video at in.
func (t *Tool) Video(ctx context.Context, in string, info Info, profile string) (Output, error) {
	var codec []string
	var w, h int
	fps := "30"
	switch profile {
	case ProfileH264, ProfileH264720:
		maxWidth, maxHeight, level := 1920, 1080, "4.1"
		if profile == ProfileH264720 {
			maxWidth, maxHeight, level = 1280, 720, "3.1"
		}
		w, h = box(info, maxWidth, maxHeight)
		codec = []string{"-c:v", "libx264", "-profile:v", "high", "-level:v", level, "-preset", "medium", "-crf", "21"}
	case ProfileHEVC:
		w, h = box(info, 3840, 2160)
		fps = "60"
		// x265's own CPU detection exits with "Failed to genrate CPU mask" when
		// the container's affinity mask is empty (Docker Desktop). An explicit
		// pool uses the count Go already sees.
		codec = []string{
			"-c:v", "libx265", "-profile:v", "main", "-preset", "medium", "-crf", "24",
			"-tag:v", "hvc1", "-x265-params", "log-level=error:pools=" + strconv.Itoa(runtime.NumCPU()),
		}
	default:
		return Output{}, fmt.Errorf("media: no profile %q", profile)
	}
	out, err := t.temp()
	if err != nil {
		return Output{}, err
	}
	args := append([]string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}, safeInput...)
	args = append(args, "-i", "file:"+in, "-map", "0:v:0", "-map", "0:a:0?", "-sn", "-dn", "-map_metadata", "-1",
		"-vf", scaleFilter(w, h), "-fpsmax", fps, "-pix_fmt", "yuv420p")
	args = append(args, codec...)
	args = append(args, "-c:a", "aac", "-b:a", "128k", "-ac", "2", "-movflags", "+faststart", "-f", "mp4", "file:"+out)
	// Up to four times real time plus ten minutes: a slow node, not a hang.
	limit := 10*time.Minute + 4*time.Duration(info.DurationMs)*time.Millisecond
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if _, err := t.run(ctx, t.FFmpeg, args...); err != nil {
		_ = os.Remove(out)
		return Output{}, refuse(ErrUnreadable, "%s: %v", profile, err)
	}
	return t.describe(ctx, out, "video/mp4")
}

// Image makes what screens show of a picture: the original when it is a
// JPEG, PNG or WebP within 3840×2160 (ok=false, nothing made), else a
// JPEG (a PNG when it has transparency) scaled to fit.
func (t *Tool) Image(ctx context.Context, in string, info Info) (out Output, ok bool, err error) {
	w, h := box(info, 3840, 2160)
	if info.ContentType != "image/gif" && info.Width <= w && info.Height <= h {
		return Output{}, false, nil
	}
	enc, ct := "mjpeg", "image/jpeg"
	if info.HasAlpha {
		enc, ct = "png", "image/png"
	}
	path, err := t.temp()
	if err != nil {
		return Output{}, false, err
	}
	args := append([]string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}, safeInput...)
	args = append(args, "-i", "file:"+in, "-frames:v", "1", "-vf", scaleFilter(w, h), "-map_metadata", "-1")
	if ct == "image/jpeg" {
		args = append(args, "-q:v", "3")
	}
	args = append(args, "-c:v", enc, "-f", "image2pipe", "file:"+path)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if _, err := t.run(ctx, t.FFmpeg, args...); err != nil {
		_ = os.Remove(path)
		return Output{}, false, refuse(ErrUnreadable, "image: %v", err)
	}
	o, err := t.describe(ctx, path, ct)
	return o, err == nil, err
}

// Thumbnail makes a 480-pixel-wide JPEG for the consoles: a video's frame
// at one second (or its middle, when shorter).
func (t *Tool) Thumbnail(ctx context.Context, in string, info Info) (string, error) {
	path, err := t.temp()
	if err != nil {
		return "", err
	}
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}
	if info.Kind == "video" {
		at := min(1000, info.DurationMs/2)
		args = append(args, "-ss", fmt.Sprintf("%.3f", float64(at)/1000))
	}
	args = append(args, safeInput...)
	args = append(args, "-i", "file:"+in, "-frames:v", "1", "-vf", "scale=w='min(480,iw)':h=-2", "-q:v", "4", "-map_metadata", "-1",
		"-c:v", "mjpeg", "-f", "image2pipe", "file:"+path)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if _, err := t.run(ctx, t.FFmpeg, args...); err != nil {
		_ = os.Remove(path)
		return "", refuse(ErrUnreadable, "thumbnail: %v", err)
	}
	return path, nil
}

// describe probes a file ffmpeg made (it is trusted as far as its size).
func (t *Tool) describe(ctx context.Context, path, contentType string) (Output, error) {
	info, err := t.Probe(ctx, path)
	if err != nil {
		_ = os.Remove(path)
		return Output{}, err
	}
	return Output{Path: path, ContentType: contentType, Width: info.Width, Height: info.Height}, nil
}

// temp names a work file. Never with an extension: demuxers are chosen by
// what a file contains, from the allowed list, and never by its name (an
// extension would pick image2, which reads file patterns).
func (t *Tool) temp() (string, error) {
	f, err := os.CreateTemp(t.WorkDir, "nexiq-media-")
	if err != nil {
		return "", err
	}
	name := f.Name()
	_ = f.Close()
	return filepath.Clean(name), nil
}

func (t *Tool) run(ctx context.Context, bin string, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, args...) //nolint:gosec // G204: our binary, our arguments; the input is a path we made
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 300 {
			msg = msg[:300]
		}
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%s: timed out", filepath.Base(bin))
		}
		return nil, fmt.Errorf("%s: %w: %s", filepath.Base(bin), err, msg)
	}
	return stdout.Bytes(), nil
}
