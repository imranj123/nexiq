#!/usr/bin/env bash
# Generate the NEXIQ boot screen from the brand mark.
#
# Usage: assets/brand/boot-splash/make-boot-splash.sh
#        assets/brand/boot-splash/make-boot-splash.sh --render PCT OUT.png
#          (reference render at any fill, used to test nexiq-splash's output)
#
# Writes (commit all of them):
#   assets/brand/boot-splash.png          1920x1080, bar EMPTY — the base screen
#   assets/brand/boot-splash/uboot-NN.png  U-Boot bar steps (NN = UBOOT_STEPS)
#   assets/brand/boot-splash/bar-full.png  bar region, 100% — for nexiq-splash
#   assets/brand/boot-splash/bar-cap.png   the fill's end (rounded tip + glow tail)
#   assets/brand/boot-splash/geometry.env  where those pieces sit
#   player/assets/images/nexiq-badge.png   the badge alone, for SplashWidget
#
# The boot screen is one continuous screen driven by three programs in turn,
# the progress bar moving forward across all of them:
#   1. U-Boot paints boot-splash.png (bar empty) as soon as video is up
#      (CONFIG_SPLASH_SOURCE), then boot.cmd steps the bar through UBOOT_STEPS
#      by painting the small uboot-NN strips over it.
#   2. nexiq-splash (os/buildroot/package/nexiq-splash) repaints the screen when
#      Linux brings up the framebuffer and animates the bar on from BOOT_FILL,
#      compositing bar-full.png and bar-cap.png over the base.
#   3. The player's SplashWidget takes over from wherever nexiq-splash got to
#      and runs the bar to 100% once nexiqd answers.
# The layout numbers below are mirrored in player/lib/widgets/splash_widget.dart
# (BootSplashLayout); os/tests/boot-splash.sh fails if the two drift apart.
#
# Design reference: the "nexiq_boot_minimal" mockup (775x619), measured and
# scaled by height (x1.745) onto a 1920x1080 canvas.
#
# Rendering runs inside the OS build image (ImageMagick), so output is identical
# on any host; the Inter fonts are the ones the player bundles.
set -euo pipefail

# ---- layout (1920x1080 reference; y values are element centres) ------------
W=1920; H=1080
BADGE_H=150;  BADGE_CY=478; BADGE_COLOR='#F5F5F5'
BAR_W=344;    BAR_H=5;    BAR_CY=706
BAR_TRACK='#1E1E1F';      BAR_FILL='#FFFFFF'
UBOOT_STEPS='8 20'        # percent: before, then after, loading the kernel
BOOT_FILL=20              # percent when Linux takes over (= last U-Boot step)
LABEL_TEXT='NEXIQ OS';    LABEL_SIZE=14.5; LABEL_TRACKING=0.8; LABEL_CY=734; LABEL_COLOR='#666666'
FOOTER_TEXT='Powered by Difference Digital'
FOOTER_SIZE=17.5;          FOOTER_CY=1024; FOOTER_COLOR='#D4D4D4'
# -----------------------------------------------------------------------------

REPO="$(cd "$(dirname "$0")/../../.." && pwd)"
IMAGE_TAG=nexiq-os-build:bookworm

if [ "${NEXIQ_IN_CONTAINER:-0}" != 1 ]; then
  command -v docker >/dev/null 2>&1 || { echo "docker not found on PATH" >&2; exit 1; }
  docker image inspect "$IMAGE_TAG" >/dev/null 2>&1 \
    || docker build -q -t "$IMAGE_TAG" "$REPO/os/docker" >/dev/null
  exec docker run --rm -v "$REPO:/repo" -w /repo -e NEXIQ_IN_CONTAINER=1 \
    "$IMAGE_TAG" bash assets/brand/boot-splash/make-boot-splash.sh "$@"
fi

SRC=apps/mobile/assets/images/icon.png          # badge on solid #0A0A0A
FONT_DIR=player/assets/fonts
OUT_DIR=assets/brand/boot-splash
OUT_SPLASH=assets/brand/boot-splash.png
OUT_BADGE=player/assets/images/nexiq-badge.png
T="$(mktemp -d)"; trap 'rm -rf "$T"' EXIT

# ---- badge ------------------------------------------------------------------
# icon.png is the mark in two flat tones: badge #F5F5F5, background and "N"
# #0A0A0A. Stretch those to 0..255 and use the result as the alpha of a
# BADGE_COLOR layer: the badge keeps the mark's off-white, the N becomes a
# see-through cut-out, and the anti-aliased edges keep their coverage. Stored
# 512 px tall, which is enough for a 4K panel.
# --render only reads: it composes from the committed badge.
if [ "${1:-}" != --render ]; then
  convert "$SRC" -colorspace gray -level 3.92%,96.08% -trim +repage "$T/alpha.png"
  convert "$T/alpha.png" -fill "$BADGE_COLOR" -colorize 100 "$T/alpha.png" \
    -alpha off -compose CopyOpacity -composite \
    -resize x512 -define png:color-type=6 "$OUT_BADGE"
fi

# ---- screen -----------------------------------------------------------------
# The fill's glow is the mockup's box-shadow (0 0 8px rgba(255,255,255,.25)),
# clipped to the track as its overflow-hidden does: a soft tail inside the
# track past the fill end, no halo around the bar.
bx0=$(( W/2 - BAR_W/2 )); bx1=$(( bx0 + BAR_W ))
by0=$(awk "BEGIN{print $BAR_CY - $BAR_H/2}"); by1=$(awk "BEGIN{print $BAR_CY + $BAR_H/2}")
r=$(awk "BEGIN{print $BAR_H/2}")
fill_x() { echo $(( bx0 + BAR_W * $1 / 100 )); }

# Text quality. Rasterised directly at 15-18 px, light-on-black type gets
# anti-aliasing blended in sRGB: edge pixels come out too dark, strokes look
# thin and outlined — the cheap look. So each line is set at SS x the size and
# reduced in LINEAR light (-colorspace RGB), which gives true coverage-weighted
# edges, the way macOS and browsers render it. Text is drawn opaque on black
# (it only ever sits on black) and placed by its ink box, centred on the target
# y — the way the mockup was measured — so font ascent/descent do not matter.
SS=4
place_text() { # out text font size tracking color
  convert -background black -fill "$6" -font "$3" \
    -pointsize "$(awk "BEGIN{print $4 * $SS}")" -kerning "$(awk "BEGIN{print $5 * $SS}")" \
    label:"$2" -colorspace RGB -filter Box -resize "$(awk "BEGIN{print 100 / $SS}")%" \
    -colorspace sRGB -trim +repage "$1"
}
place_text "$T/label.png"  "$LABEL_TEXT"  "$FONT_DIR/Inter-Medium.otf" "$LABEL_SIZE"  "$LABEL_TRACKING" "$LABEL_COLOR"
place_text "$T/footer.png" "$FOOTER_TEXT" "$FONT_DIR/Inter-Medium.otf" "$FOOTER_SIZE" 0 "$FOOTER_COLOR"

top_of() { echo $(( $2 - $(identify -format '%h' "$1") / 2 )); }
left_of() { echo $(( W/2 - $(identify -format '%w' "$1") / 2 )); }

render() { # percent out
  local fx; fx=$(fill_x "$1")
  local bar=( -fill "$BAR_TRACK" -draw "roundrectangle $bx0,$by0 $bx1,$by1 $r,$r" )
  if [ "$1" -gt 0 ]; then
    bar+=(
      \( -size "${W}x${H}" xc:none -fill "rgba(255,255,255,0.25)"
         -draw "roundrectangle $bx0,$by0 $fx,$by1 $r,$r" -blur 0x7
         \( -size "${W}x${H}" xc:none -fill white
            -draw "roundrectangle $bx0,$by0 $bx1,$by1 $r,$r" \)
         -compose DstIn -composite \) -compose Over -composite
      -fill "$BAR_FILL" -draw "roundrectangle $bx0,$by0 $fx,$by1 $r,$r"
    )
  fi
  convert -size ${W}x${H} xc:black \
    \( "$OUT_BADGE" -colorspace RGB -resize x${BADGE_H} -colorspace sRGB \) \
    -gravity center -geometry +0+$(( BADGE_CY - H/2 )) -composite \
    -gravity northwest "${bar[@]}" -compose Lighten \
    "$T/label.png"  -geometry "+$(left_of "$T/label.png")+$(top_of "$T/label.png" "$LABEL_CY")" -composite \
    "$T/footer.png" -geometry "+$(left_of "$T/footer.png")+$(top_of "$T/footer.png" "$FOOTER_CY")" -composite \
    -alpha off -type TrueColor -depth 8 "$2"
}

if [ "${1:-}" = --render ]; then
  render "$2" "$3"
  exit 0
fi

render 0 "$OUT_SPLASH"

# ---- U-Boot steps -----------------------------------------------------------
# U-Boot cannot draw, only paint bitmaps, and it knows the panel size only as
# "centre" (bmp display ... m m). So each step is a strip cut symmetrically
# about the screen centre that reaches down to the bar: centred, it lands on
# exactly the pixels it came from, on any panel. It includes the badge rows,
# which are identical in every step.
strip_half=$(( BAR_CY + 3 - H/2 ))
STRIP_Y=$(( H/2 - strip_half )); STRIP_H=$(( 2 * strip_half ))
for p in $UBOOT_STEPS; do
  render "$p" "$T/step.png"
  convert "$T/step.png" -crop ${BAR_W}x${STRIP_H}+${bx0}+${STRIP_Y} +repage \
    -type TrueColor -depth 8 "$OUT_DIR/uboot-$(printf %02d "$p").png"
done

# ---- nexiq-splash sprites ---------------------------------------------------
# The bar region (with a 1 px margin) at 100%, and the fill's end as it looks
# mid-bar: CAP_L px of solid fill before the fill edge, CAP_R px of glow tail
# after it. nexiq-splash draws any fill level as full | cap | base.
ROI_X=$(( bx0 - 1 )); ROI_W=$(( BAR_W + 2 ))
ROI_Y=$(( BAR_CY - 4 )); ROI_H=9
CAP_L=4; CAP_R=24
render 100 "$T/full.png"
convert "$T/full.png" -crop ${ROI_W}x${ROI_H}+${ROI_X}+${ROI_Y} +repage \
  -type TrueColor -depth 8 "$OUT_DIR/bar-full.png"
render 50 "$T/half.png"
cap_x=$(( $(fill_x 50) - CAP_L ))
convert "$T/half.png" -crop $(( CAP_L + CAP_R ))x${ROI_H}+${cap_x}+${ROI_Y} +repage \
  -type TrueColor -depth 8 "$OUT_DIR/bar-cap.png"

cat > "$OUT_DIR/geometry.env" <<EOF
# Generated by make-boot-splash.sh — do not edit. Read by nexiq-splash and
# post-image.sh. Coordinates are on the ${W}x${H} base screen.
REF_W=$W
REF_H=$H
BAR_X0=$bx0
BAR_X1=$bx1
BAR_RADIUS=3
ROI_X=$ROI_X
ROI_Y=$ROI_Y
ROI_W=$ROI_W
ROI_H=$ROI_H
CAP_L=$CAP_L
CAP_R=$CAP_R
UBOOT_STEPS="$UBOOT_STEPS"
BOOT_FILL=$BOOT_FILL
EOF

echo "wrote $OUT_SPLASH, $OUT_DIR/{uboot-*.png,bar-full.png,bar-cap.png,geometry.env}, $OUT_BADGE"
