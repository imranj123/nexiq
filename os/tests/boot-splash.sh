#!/usr/bin/env bash
# The boot screen is drawn twice — by U-Boot from a generated still, then by the
# player's SplashWidget — and must look identical across the hand-off. The
# layout lives in two places (the generator's shell variables and the Dart
# BootSplashLayout constants), so assert every value agrees.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

G=assets/brand/boot-splash/make-boot-splash.sh
D=player/lib/widgets/splash_widget.dart
assert_file "$G"
assert_file "$D"
assert_file assets/brand/boot-splash.png
assert_file player/assets/images/nexiq-badge.png
assert_file player/assets/fonts/Inter-Medium.otf
assert_file player/assets/fonts/LICENSE-Inter.txt

sh_val()   { sed -nE "s/.*(^|[; ])$1=('([^']*)'|([^; ]+)).*/\3\4/p" "$G" | head -1; }
dart_val() { sed -nE "s/.* $1 = (Color\(0xFF([0-9A-Fa-f]{6})\)|'([^']*)'|([0-9.]+));.*/\2\3\4/p" "$D" | head -1; }

same() { # shell-var dart-const [kind]
  local a b; a="$(sh_val "$1")"; b="$(dart_val "$2")"
  case "${3:-num}" in
    color)   a="${a#\#}"; a="$(printf %s "$a" | tr a-f A-F)"; b="$(printf %s "$b" | tr a-f A-F)" ;;
    percent) a="$(awk "BEGIN{print $a/100}")"; b="$(awk "BEGIN{print $b+0}")" ;;
    num)     a="$(awk "BEGIN{print $a+0}")"; b="$(awk "BEGIN{print $b+0}")" ;;
  esac
  if [ -n "$a" ] && [ "$a" = "$b" ]; then pass "$1 = $2 ($a)"
  else fail "$1 ($a) != $2 ($b) — regenerate the still or fix $D"; fi
}

same BADGE_H        badgeHeight
same BADGE_CY       badgeCenterY
same BAR_W          barWidth
same BAR_H          barHeight
same BAR_CY         barCenterY
same BAR_TRACK      barTrack      color
same BAR_FILL       barFill       color
same BOOT_FILL      bootFill      percent
same LABEL_TEXT     labelText     text
same LABEL_SIZE     labelSize
same LABEL_TRACKING labelTracking
same LABEL_CY       labelCenterY
same LABEL_COLOR    labelColor    color
same FOOTER_TEXT    footerText    text
same FOOTER_SIZE    footerSize
same FOOTER_CY      footerCenterY
same FOOTER_COLOR   footerColor   color

# The U-Boot bar steps: boot.cmd's nexiq_pct values, post-image's strip files
# and the generator's UBOOT_STEPS must be the same set, and the last step is
# where Linux takes over (BOOT_FILL).
GE=assets/brand/boot-splash/geometry.env
assert_file "$GE"
steps="$(sh_val UBOOT_STEPS)"
cmd_steps="$(sed -nE 's/.*setenv nexiq_pct ([0-9]+).*/\1/p' os/buildroot/board/nexiq/common/boot.cmd | sed 's/^0*//' | tr '\n' ' ' | sed 's/ $//')"
[ "$cmd_steps" = "$steps" ] && pass "boot.cmd steps the bar through UBOOT_STEPS ($steps)" \
  || fail "boot.cmd steps ($cmd_steps) != UBOOT_STEPS ($steps)"
for p in $steps; do assert_file "assets/brand/boot-splash/uboot-$(printf %02d "$p").png"; done
[ "${steps##* }" = "$(sh_val BOOT_FILL)" ] && pass 'Linux takes over at the last U-Boot step' \
  || fail "last U-Boot step (${steps##* }) != BOOT_FILL ($(sh_val BOOT_FILL))"
assert_grep "$GE" "^UBOOT_STEPS=\"$steps\"$"      'geometry.env is current (re-run the generator)'
assert_file assets/brand/boot-splash/bar-full.png
assert_file assets/brand/boot-splash/bar-cap.png

# The Linux stage and the hand-off to the player.
S=os/buildroot/package/nexiq-splash
assert_file "$S/src/nexiq-splash.c"
assert_grep os/buildroot/configs/nexiq_common.fragment '^BR2_PACKAGE_NEXIQ_SPLASH=y$' 'nexiq-splash in the image'
assert_grep "$S/files/70-nexiq-splash.rules" 'SYSTEMD_WANTS.*nexiq-splash\.service' 'started by udev when fb0 appears'
assert_grep "$S/files/nexiq-splash.service" '^WantedBy=sysinit\.target$' 'starts in early boot when fb0 exists'
assert_no_grep "$S/files/nexiq-splash.service" '^After=.*dev-fb0\.device' 'not held back until udev coldplug'
assert_grep os/buildroot/board/nexiq/common/post-build.sh 'enable_unit nexiq-splash\.service sysinit\.target' 'enabled in sysinit'
assert_grep "$S/files/nexiq-splash.service" '^RuntimeDirectoryPreserve=yes$' 'bar position survives a restart'
assert_grep "$S/files/nexiq-splash-done.service" 'ConditionPathExists=!/dev/dri/card0' 'completes the bar only where no player can'
# Restarting and shutting down: the player went, then nothing until U-Boot's
# screen, which read as a hang. The boot screen stays up with a moving bar.
U="$S/files/nexiq-splash-shutdown.service"
assert_file "$U"
assert_grep "$U" '^ExecStart=/usr/bin/nexiq-splash --shutdown$' 'the shutdown screen runs the splash in its shutdown mode'
assert_grep "$U" '^DefaultDependencies=no$' 'it starts inside the shutdown transaction'
# Restart only: at power-off the boot screen read as starting again.
assert_grep "$U" '^WantedBy=reboot\.target$' 'on restart only'
assert_grep "$S/nexiq-splash.mk" 'nexiq-splash-shutdown\.service' 'installed with the splash'
assert_grep os/buildroot/board/nexiq/common/post-build.sh 'enable_unit nexiq-splash-shutdown\.service reboot\.target' 'enabled for restarts'
# The target tree is reused between builds: a link from an earlier build kept
# the boot screen at power-off. Post-build removes those itself.
assert_grep os/buildroot/board/nexiq/common/post-build.sh 'rm -f .*\$\{down\}\.target\.wants/nexiq-splash-shutdown\.service' 'no boot screen at power-off, even in a reused tree'
assert_grep "$S/src/nexiq-splash.c" '"--shutdown"' 'the splash has a shutdown mode'
# The boot screen stays up until the player has drawn: the player ends it
# after its first frame, not the unit when flutter-pi starts (which left the
# screen black while flutter-pi loaded).
assert_no_grep os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiq-player.service \
  'nexiq-splash --send handoff' 'the player unit leaves the boot screen up while flutter-pi loads'
# dart format may break the call across lines, so it is matched on one joined line.
if tr -d '\n ' < player/lib/main.dart | grep -qE 'waitUntilFirstFrameRasterized\.then\(\(_\)=>endBootSplash\(\)\)'; then
  pass 'the player ends the boot screen once its first frame is on screen'
else
  fail 'the player ends the boot screen once its first frame is on screen'
fi
assert_grep player/lib/services/splash_handoff_io.dart "'--send', 'handoff'" 'endBootSplash hands over'
assert_grep "$S/src/nexiq-splash.c" 'frames % SAVE_EVERY == 0' \
  'the bar position is saved while running, for the player to continue'
# No black while the kernel starts: the console waits for text (a quiet boot
# has none) instead of clearing the boot screen, and systemd prints no status.
assert_grep os/buildroot/board/nexiq/common/linux.fragment '^CONFIG_FRAMEBUFFER_CONSOLE_DEFERRED_TAKEOVER=y$' \
  'the console never clears the boot screen'
assert_grep os/buildroot/board/nexiq/common/boot.cmd 'systemd.show_status=false' 'no systemd status on the screen'
assert_grep "$D" "/run/nexiq-splash/progress" 'player continues from the handed-over position'
assert_grep "$S/src/nexiq-splash.c" '#define WAIT_CEILING   90\.0' 'same wait ceiling as the player'
assert_grep "$D" '_waitCeiling = 0\.90;' 'same wait ceiling as nexiq-splash'

# The player draws text in the bundled family; the image has no system fonts.
assert_grep "$D" "fontFamily: 'Inter'"                  'splash text uses the bundled Inter'
assert_grep player/lib/main.dart "fontFamily: 'Inter'"  'app theme uses the bundled Inter'
assert_grep player/pubspec.yaml 'family: Inter'          'Inter declared in pubspec'
assert_grep player/pubspec.yaml 'assets/images/nexiq-badge\.png' 'badge declared in pubspec'

finish
