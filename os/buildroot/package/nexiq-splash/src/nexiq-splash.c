// SPDX-License-Identifier: LicenseRef-Proprietary
/*
 * nexiq-splash — the Linux stage of the NEXIQ boot screen.
 *
 * U-Boot paints the boot screen and steps its progress bar up to BOOT_FILL;
 * the kernel then takes the display over. This program repaints the identical
 * screen on /dev/fb0 as soon as it appears and keeps the bar moving until the
 * player takes over, so the screen never goes back to text and the bar never
 * goes backwards.
 *
 *   nexiq-splash                     run (started by udev when fb0 appears)
 *   nexiq-splash --send done         run the bar to 100%, keep the last frame
 *   nexiq-splash --send handoff      save progress for the player and exit
 *   nexiq-splash --shutdown          the boot screen with a bar running,
 *                                    while the box restarts
 *   nexiq-splash --render PCT OUT    compose the reference screen at PCT% to a
 *                                    PPM, without a framebuffer (for tests)
 *
 * Assets come from assets/brand/boot-splash/make-boot-splash.sh: the base
 * screen with an empty bar, the bar at 100%, the fill's end cap, and
 * geometry.env. Any fill level is drawn as  full | cap | base  across the bar.
 *
 * Environment overrides (tests): NEXIQ_SPLASH_DIR, NEXIQ_SPLASH_RUN,
 * NEXIQ_SPLASH_FB.
 */
#include <errno.h>
#include <fcntl.h>
#include <linux/fb.h>
#include <linux/kd.h>
#include <math.h>
#include <poll.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>

/* Waiting curve and finish animation: the same as the player's SplashWidget,
 * so the bar keeps one character across the hand-off. */
#define WAIT_CEILING   90.0
#define WAIT_TAU_S     6.0
#define FINISH_S       0.45
#define FRAME_MS       33
/* Frames between saving the bar's position (about three a second). */
#define SAVE_EVERY     10

struct img {
	int w, h;
	uint8_t *rgb;	/* w * h * 3 */
};

struct geom {
	int ref_w, ref_h, bar_x0, bar_x1, radius;
	int roi_x, roi_y, roi_w, roi_h, cap_l, cap_r;
	double boot_fill;
};

struct fb {
	int fd;
	uint8_t *mem;
	size_t len;
	struct fb_var_screeninfo var;
	struct fb_fix_screeninfo fix;
	int ox, oy;	/* screen position of the reference image's origin */
};

static const char *data_dir, *run_dir;
static volatile sig_atomic_t stop_requested;

static void die(const char *what)
{
	fprintf(stderr, "nexiq-splash: %s: %s\n", what, strerror(errno));
	exit(1);
}

static const char *path(const char *dir, const char *name)
{
	static char buf[4][512];
	static int n;
	char *p = buf[n++ & 3];

	snprintf(p, sizeof(buf[0]), "%s/%s", dir, name);
	return p;
}

/* ---- assets ------------------------------------------------------------ */

static int ppm_token(FILE *f)
{
	int c, v = 0;

	do {
		c = fgetc(f);
		if (c == '#')
			while (c != '\n' && c != EOF)
				c = fgetc(f);
	} while (c == ' ' || c == '\t' || c == '\n' || c == '\r');
	if (c < '0' || c > '9')
		return -1;
	while (c >= '0' && c <= '9') {
		v = v * 10 + (c - '0');
		c = fgetc(f);
	}
	return v;	/* the single whitespace after maxval is consumed here */
}

static struct img load_ppm(const char *file)
{
	struct img im = { 0 };
	FILE *f = fopen(file, "rb");
	size_t n;

	if (!f)
		die(file);
	if (fgetc(f) != 'P' || fgetc(f) != '6') {
		fprintf(stderr, "nexiq-splash: %s: not a binary PPM\n", file);
		exit(1);
	}
	im.w = ppm_token(f);
	im.h = ppm_token(f);
	if (im.w <= 0 || im.h <= 0 || ppm_token(f) != 255) {
		fprintf(stderr, "nexiq-splash: %s: unsupported PPM\n", file);
		exit(1);
	}
	n = (size_t)im.w * im.h * 3;
	im.rgb = malloc(n);
	if (!im.rgb || fread(im.rgb, 1, n, f) != n)
		die(file);
	fclose(f);
	return im;
}

static struct geom load_geom(const char *file)
{
	struct geom g = { 0 };
	char line[256], key[64];
	double v;
	FILE *f = fopen(file, "r");

	if (!f)
		die(file);
	while (fgets(line, sizeof(line), f)) {
		if (sscanf(line, "%63[A-Z0-9_]=%lf", key, &v) != 2)
			continue;
#define G(k, field) if (!strcmp(key, k)) g.field = v;
		G("REF_W", ref_w) G("REF_H", ref_h)
		G("BAR_X0", bar_x0) G("BAR_X1", bar_x1) G("BAR_RADIUS", radius)
		G("ROI_X", roi_x) G("ROI_Y", roi_y) G("ROI_W", roi_w) G("ROI_H", roi_h)
		G("CAP_L", cap_l) G("CAP_R", cap_r) G("BOOT_FILL", boot_fill)
#undef G
	}
	fclose(f);
	if (!g.ref_w || !g.roi_w || g.bar_x1 <= g.bar_x0) {
		fprintf(stderr, "nexiq-splash: %s: incomplete geometry\n", file);
		exit(1);
	}
	return g;
}

/* ---- composition -------------------------------------------------------- */

static struct img base, full, cap;
static struct geom g;

static const uint8_t *px(const struct img *im, int x, int y)
{
	return im->rgb + ((size_t)y * im->w + x) * 3;
}

/*
 * Rebuild the bar region of the reference screen `scr` for fill `pct`.
 * Columns left of the fill's end come from the 100% bar, the end itself from
 * the cap (rounded tip plus glow tail), the rest from the empty base. Where
 * the cap would overlap the track's rounded ends it is not used, so the ends
 * keep their shape.
 */
static void compose_bar(struct img *scr, double pct)
{
	/* Floor, as the generator does, so a given percentage lands on the same
	 * pixel column in every stage. */
	int f = g.bar_x0 + (int)floor((g.bar_x1 - g.bar_x0) * pct / 100.0 + 1e-9);
	int c0 = f - g.cap_l, cw = cap.w;
	int end_zone = g.radius + 1;

	for (int y = 0; y < g.roi_h; y++) {
		int sy = g.roi_y + y;

		for (int x = 0; x < g.roi_w; x++) {
			int sx = g.roi_x + x;
			const uint8_t *s;

			if (pct <= 0)
				s = px(&base, sx, sy);
			else if (pct >= 100 || sx < c0)
				s = px(&full, x, y);
			else if (sx < c0 + cw && sx >= g.bar_x0 + end_zone &&
				 sx < g.bar_x1 - end_zone)
				s = px(&cap, sx - c0, y);
			else if (sx < f)
				s = px(&full, x, y);
			else
				s = px(&base, sx, sy);
			memcpy(scr->rgb + ((size_t)sy * scr->w + sx) * 3, s, 3);
		}
	}
}

/* ---- framebuffer -------------------------------------------------------- */

static uint32_t pack(const struct fb_var_screeninfo *v, const uint8_t *rgb)
{
	return ((uint32_t)(rgb[0] >> (8 - v->red.length)) << v->red.offset) |
	       ((uint32_t)(rgb[1] >> (8 - v->green.length)) << v->green.offset) |
	       ((uint32_t)(rgb[2] >> (8 - v->blue.length)) << v->blue.offset) |
	       (v->transp.length ? (((1u << v->transp.length) - 1) << v->transp.offset) : 0);
}

static void fb_open(struct fb *fb, const char *dev)
{
	fb->fd = open(dev, O_RDWR | O_CLOEXEC);
	if (fb->fd < 0)
		die(dev);
	if (ioctl(fb->fd, FBIOGET_VSCREENINFO, &fb->var) ||
	    ioctl(fb->fd, FBIOGET_FSCREENINFO, &fb->fix))
		die("FBIOGET_*SCREENINFO");
	if (fb->var.bits_per_pixel != 16 && fb->var.bits_per_pixel != 24 &&
	    fb->var.bits_per_pixel != 32) {
		fprintf(stderr, "nexiq-splash: %u bpp framebuffer not supported\n",
			fb->var.bits_per_pixel);
		exit(1);
	}
	fb->len = (size_t)fb->fix.line_length * fb->var.yres_virtual;
	fb->mem = mmap(NULL, fb->len, PROT_READ | PROT_WRITE, MAP_SHARED, fb->fd, 0);
	if (fb->mem == MAP_FAILED)
		die("mmap framebuffer");
	/* Centre the reference screen; a smaller panel shows its centre, as
	 * U-Boot's "bmp display ... m m" does. */
	fb->ox = ((int)fb->var.xres - g.ref_w) / 2;
	fb->oy = ((int)fb->var.yres - g.ref_h) / 2;
}

/* Copy reference-screen rectangle (x, y, w, h) to the framebuffer. */
static void fb_blit(struct fb *fb, const struct img *scr, int x, int y, int w, int h)
{
	int bpp = fb->var.bits_per_pixel / 8;

	for (int r = y; r < y + h; r++) {
		int dy = r + fb->oy;
		uint8_t *row;

		if (dy < 0 || dy >= (int)fb->var.yres)
			continue;
		row = fb->mem + (size_t)(dy + fb->var.yoffset) * fb->fix.line_length;
		for (int c = x; c < x + w; c++) {
			int dx = c + fb->ox;
			uint32_t v;
			uint8_t *d;

			if (dx < 0 || dx >= (int)fb->var.xres)
				continue;
			v = pack(&fb->var, px(scr, c, r));
			d = row + (size_t)(dx + fb->var.xoffset) * bpp;
			if (bpp == 2)
				*(uint16_t *)d = v;
			else if (bpp == 4)
				*(uint32_t *)d = v;
			else {
				d[0] = v; d[1] = v >> 8; d[2] = v >> 16;
			}
		}
	}
}

/* ---- control ----------------------------------------------------------- */

static void save_progress(double pct)
{
	char tmp[512];
	FILE *f;

	snprintf(tmp, sizeof(tmp), "%s.tmp", path(run_dir, "progress"));
	f = fopen(tmp, "w");
	if (!f)
		return;
	fprintf(f, "%.2f\n", pct);
	fclose(f);
	rename(tmp, path(run_dir, "progress"));
}

static double read_progress(double fallback)
{
	FILE *f = fopen(path(run_dir, "progress"), "r");
	double v;

	if (!f)
		return fallback;
	if (fscanf(f, "%lf", &v) != 1 || v < 0 || v > 100)
		v = fallback;
	fclose(f);
	return v;
}

static int send_cmd(const char *cmd)
{
	int fd = open(path(run_dir, "control"), O_WRONLY | O_NONBLOCK | O_CLOEXEC);

	/* No running instance (no fifo, or no reader): nothing to tell. */
	if (fd < 0)
		return 0;
	dprintf(fd, "%s\n", cmd);
	close(fd);
	/* A handoff is followed at once by the player reading the saved
	 * progress: wait (briefly) until the instance has saved it and gone. */
	if (!strcmp(cmd, "handoff"))
		for (int i = 0; i < 100 && !access(path(run_dir, "control"), F_OK); i++)
			usleep(10000);
	return 0;
}

static double now_s(void)
{
	struct timespec ts;

	clock_gettime(CLOCK_MONOTONIC, &ts);
	return ts.tv_sec + ts.tv_nsec / 1e9;
}

static void on_signal(int sig)
{
	(void)sig;
	stop_requested = 1;
}

static void load_assets(void)
{
	g = load_geom(path(data_dir, "geometry.env"));
	base = load_ppm(path(data_dir, "base.ppm"));
	full = load_ppm(path(data_dir, "bar-full.ppm"));
	cap = load_ppm(path(data_dir, "bar-cap.ppm"));
	if (base.w != g.ref_w || base.h != g.ref_h ||
	    full.w != g.roi_w || full.h != g.roi_h || cap.h != g.roi_h) {
		fprintf(stderr, "nexiq-splash: assets do not match geometry.env\n");
		exit(1);
	}
}

static struct img clone(const struct img *im)
{
	struct img c = *im;
	size_t n = (size_t)im->w * im->h * 3;

	c.rgb = malloc(n);
	if (!c.rgb)
		die("malloc");
	memcpy(c.rgb, im->rgb, n);
	return c;
}

static int render(double pct, const char *out)
{
	struct img scr = clone(&base);
	FILE *f = fopen(out, "wb");

	if (!f)
		die(out);
	compose_bar(&scr, pct);
	fprintf(f, "P6\n%d %d\n255\n", scr.w, scr.h);
	fwrite(scr.rgb, 1, (size_t)scr.w * scr.h * 3, f);
	fclose(f);
	return 0;
}

/* While the box restarts: the player has gone, and until
 * U-Boot paints the boot screen again nothing moved, which read as a hang.
 * The same screen stays up with its bar filling slowly until the power goes
 * (a signal leaves the last frame up). No progress is saved: the next boot
 * starts its own. */
static int shutdown_screen(void)
{
	struct img scr;
	struct fb fb;
	double t0, pct;
	int tty;

	signal(SIGTERM, on_signal);
	signal(SIGINT, on_signal);
	fb_open(&fb, getenv("NEXIQ_SPLASH_FB") ?: "/dev/fb0");
	tty = open("/dev/tty0", O_RDWR | O_CLOEXEC);
	if (tty >= 0)
		ioctl(tty, KDSETMODE, KD_GRAPHICS);

	scr = clone(&base);
	compose_bar(&scr, 0);
	fb_blit(&fb, &scr, 0, 0, scr.w, scr.h);
	t0 = now_s();
	while (!stop_requested) {
		pct = WAIT_CEILING * (1 - exp(-(now_s() - t0) / (2 * WAIT_TAU_S)));
		compose_bar(&scr, pct);
		fb_blit(&fb, &scr, g.roi_x, g.roi_y, g.roi_w, g.roi_h);
		poll(NULL, 0, FRAME_MS);
	}
	return 0;
}

int main(int argc, char **argv)
{
	struct img scr;
	struct fb fb;
	double start_pct, pct, t0, finish_t0 = 0, finish_from = 0;
	int ctl, ctl_keep, tty, done = 0;
	unsigned frames = 0;
	char buf[128];

	data_dir = getenv("NEXIQ_SPLASH_DIR") ?: "/usr/share/nexiq/splash";
	run_dir = getenv("NEXIQ_SPLASH_RUN") ?: "/run/nexiq-splash";

	if (argc == 3 && !strcmp(argv[1], "--send"))
		return send_cmd(argv[2]);

	load_assets();
	if (argc == 4 && !strcmp(argv[1], "--render"))
		return render(atof(argv[2]), argv[3]);
	if (argc == 2 && !strcmp(argv[1], "--shutdown"))
		return shutdown_screen();
	if (argc != 1) {
		fprintf(stderr, "usage: nexiq-splash [--send done|handoff | --shutdown | --render PCT OUT.ppm]\n");
		return 2;
	}

	/* Resume where the last instance stopped (the framebuffer device can be
	 * replaced during boot), else where U-Boot's last step left the bar. */
	start_pct = pct = read_progress(g.boot_fill);

	mkdir(run_dir, 0755);
	unlink(path(run_dir, "control"));
	if (mkfifo(path(run_dir, "control"), 0600) && errno != EEXIST)
		die("mkfifo");
	ctl = open(path(run_dir, "control"), O_RDONLY | O_NONBLOCK | O_CLOEXEC);
	/* Hold a writer open so the fifo never reports EOF between senders. */
	ctl_keep = open(path(run_dir, "control"), O_WRONLY | O_CLOEXEC);
	if (ctl < 0 || ctl_keep < 0)
		die("open control fifo");

	signal(SIGTERM, on_signal);
	signal(SIGINT, on_signal);

	fb_open(&fb, getenv("NEXIQ_SPLASH_FB") ?: "/dev/fb0");

	/* Stop the text console drawing over us (cursor, kernel messages). The
	 * player's flutter-pi does the same when it takes over. */
	tty = open("/dev/tty0", O_RDWR | O_CLOEXEC);
	if (tty >= 0)
		ioctl(tty, KDSETMODE, KD_GRAPHICS);

	scr = clone(&base);
	compose_bar(&scr, pct);
	fb_blit(&fb, &scr, 0, 0, scr.w, scr.h);

	t0 = now_s();
	for (;;) {
		struct pollfd p = { .fd = ctl, .events = POLLIN };
		double t = now_s() - t0;

		if (poll(&p, 1, FRAME_MS) > 0) {
			ssize_t n = read(ctl, buf, sizeof(buf) - 1);

			if (n > 0) {
				buf[n] = 0;
				if (strstr(buf, "handoff")) {
					save_progress(pct);
					unlink(path(run_dir, "control"));
					return 0;
				}
				if (strstr(buf, "done") && !done) {
					done = 1;
					finish_t0 = now_s();
					finish_from = pct;
				}
			}
		}
		if (stop_requested) {
			save_progress(pct);
			unlink(path(run_dir, "control"));
			return 0;
		}

		if (!done) {
			pct = WAIT_CEILING - (WAIT_CEILING - start_pct) * exp(-t / WAIT_TAU_S);
		} else {
			double x = (now_s() - finish_t0) / FINISH_S;

			if (x > 1)
				x = 1;
			x = 1 - pow(1 - x, 3);	/* ease-out cubic */
			pct = finish_from + (100 - finish_from) * x;
		}
		compose_bar(&scr, pct);
		fb_blit(&fb, &scr, g.roi_x, g.roi_y, g.roi_w, g.roi_h);
		/* The player starts while this is still on screen, and reads the
		 * bar's position to continue it: keep the saved one current. */
		if (++frames % SAVE_EVERY == 0)
			save_progress(pct);

		if (done && pct >= 100) {
			/* Keep the completed screen; KD_GRAPHICS stays set. */
			save_progress(100);
			unlink(path(run_dir, "control"));
			return 0;
		}
	}
}
