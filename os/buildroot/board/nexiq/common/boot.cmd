# NEXIQ appliance boot script: A/B slot selection with boot counting.
#
# The Raspberry Pi firmware has already read config.txt, loaded the base DTB,
# applied dtoverlay= entries (including vc4-kms-v3d, without which there is no
# KMS and flutter-pi cannot run) and handed the resulting FDT to U-Boot, which
# publishes it as ${fdt_addr} on every boot. We forward it to Linux untouched.
#
# The kernel Image lives inside the squashfs rootfs slot, so kernel and rootfs
# update atomically together. Partitions: 1=boot FAT (the active half of the
# boot-mbr-switch region), 2=ROOT_A, 3=ROOT_B, 4=DATA.
#
# Slot state is RAUC's U-Boot integration: BOOT_ORDER lists the slots to try,
# BOOT_<slot>_LEFT counts the attempts each has left. Every boot takes one
# attempt from the chosen slot and saves the environment BEFORE booting it;
# once the booted system is healthy, RAUC's mark-good gives the attempts back
# (docs/adr/0008-uboot-environment.md). A slot that never gets there runs out
# and the next one in BOOT_ORDER boots; with every slot exhausted, recovery.

# ---- slot choice, saved first ----------------------------------------------
# A fresh card has no saved environment: both slots, A first.
if test -z "${BOOT_ORDER}"; then
	setenv BOOT_ORDER "A B"
fi
if test -z "${BOOT_A_LEFT}"; then
	setenv BOOT_A_LEFT 3
fi
if test -z "${BOOT_B_LEFT}"; then
	setenv BOOT_B_LEFT 3
fi

# The quotes are needed: old hush splits the quoted list (RAUC's reference
# script, which this follows).
setenv nexiq_slot
# A cloud request or a locally wired active-low recovery button bypasses
# slot trials. The per-board GPIO must be configured with a pull-up.
setenv nexiq_manual_recovery "${NEXIQ_RECOVERY}"
if fatload mmc 0:1 ${loadaddr} nexiq-env.txt; then
 env import -t ${loadaddr} ${filesize}
fi
if test -n "${nexiq_recovery_gpio}"; then
 setenv nexiq_button
 if gpio read nexiq_button ${nexiq_recovery_gpio}; then
  if test "x${nexiq_button}" = "x0"; then setenv nexiq_manual_recovery 1; fi
 fi
fi
if test "x${nexiq_manual_recovery}" != "x1"; then
for BOOT_SLOT in "${BOOT_ORDER}"; do
	if test "x${nexiq_slot}" != "x"; then
		# a slot is already chosen
	elif test "x${BOOT_SLOT}" = "xA"; then
		if test ${BOOT_A_LEFT} -gt 0; then
			setexpr BOOT_A_LEFT ${BOOT_A_LEFT} - 1
			setenv nexiq_slot A
			setenv nexiq_part 2
		fi
	elif test "x${BOOT_SLOT}" = "xB"; then
		if test ${BOOT_B_LEFT} -gt 0; then
			setexpr BOOT_B_LEFT ${BOOT_B_LEFT} - 1
			setenv nexiq_slot B
			setenv nexiq_part 3
		fi
	fi
done
fi

# Take the running U-Boot's own defaults for everything it defines (-k keeps
# what it doesn't: the slot state and fdt_addr), then save. Without this, a
# saved environment would pin the defaults of whichever U-Boot first saved it
# (load addresses, bootcmd) across boot-region updates.
env default -k -a
saveenv

# ---- per-board settings and the boot screen --------------------------------
# Defaults for the Pi 3 / Zero 2 W / Pi 4 family, and per-board overrides
# from the boot partition. The console device is NOT the
# same on every board: the Pi 5 moved peripheral I/O to RP1 and its Linux
# console is the debug UART ttyAMA10, not ttyAMA0. Imported after the save so
# it is read from the boot files each time, never persisted.
setenv nexiq_console "console=ttyAMA0,115200 console=tty1"
setenv nexiq_firmware_hdmi
setenv nexiq_quiet "quiet loglevel=0 logo.nologo vt.global_cursor_default=0 systemd.show_status=false"
if fatload mmc 0:1 ${loadaddr} nexiq-env.txt; then
	env import -t ${loadaddr} ${filesize}
fi

# The Pi firmware may have read the display's EDID before loading U-Boot.
# Carry its HDMI mode hints into Linux. Never copy the rest of its command
# line, which could conflict with the slot root, console or recovery flags.
setenv nexiq_fw_video
if test "x${nexiq_firmware_hdmi}" = x1 && fdt addr ${fdt_addr} && fdt get value nexiq_fw_args /chosen bootargs; then
	for nexiq_arg in ${nexiq_fw_args}; do
		if setexpr nexiq_hdmi sub '^video=HDMI-A-[12]:[0-9]+x[0-9]+[A-Za-z0-9@,=_-]*$' 'hdmi' "${nexiq_arg}" && test "x${nexiq_hdmi}" = xhdmi; then
			setenv nexiq_fw_video "${nexiq_fw_video} ${nexiq_arg}"
		fi
	done
fi

# The MBR disk signature is the PARTUUID prefix; it must match disk-signature
# in genimage.cfg.in. os/tests/image-layout.sh asserts the two agree.
if test -z "${nexiq_partuuid_prefix}"; then
	setenv nexiq_partuuid_prefix "0e5f1c2a"
fi

# Boot screen. U-Boot already painted splash.bmp, bar empty, when video came
# up (CONFIG_SPLASH_SOURCE + the splash* variables, uboot-patches/0003), and
# prints nothing to the display. Here the bar is stepped by painting small
# strips over it; each is cut symmetrically about the screen centre, so "m m"
# lands it exactly on the splash on any panel size (make-boot-splash.sh).
if test -z "${splashimage}"; then
	setenv splashimage 0x08000000
fi
setenv nexiq_step 'if fatload mmc 0:1 ${splashimage} splash-${nexiq_pct}.bmp; then bmp display ${splashimage} m m; fi'
setenv nexiq_pct 08
run nexiq_step

# ---- boot the chosen slot --------------------------------------------------
if test -n "${nexiq_slot}"; then
	echo "Booting NEXIQ slot ${nexiq_slot} from mmc 0:${nexiq_part}"
	if sqfsload mmc 0:${nexiq_part} ${kernel_addr_r} /boot/Image; then
		setenv nexiq_pct 20
		run nexiq_step
		setenv bootargs "root=PARTUUID=${nexiq_partuuid_prefix}-0${nexiq_part} rootfstype=squashfs ro rootwait ${nexiq_console} ${nexiq_fw_video} ${nexiq_quiet} rauc.slot=${nexiq_slot}"
		booti ${kernel_addr_r} - ${fdt_addr}
	fi
	# The attempt was already counted and saved: start again, and after
	# enough of these the slot is out of attempts and the next one boots.
	echo "NEXIQ: slot ${nexiq_slot} did not boot, resetting"
	reset
fi

# ---- recovery --------------------------------------------------------------
# Every slot in BOOT_ORDER is out of attempts. The recovery kernel and
# initramfs live in the boot region (A/B-protected by boot-mbr-switch), not in
# a slot. rauc.external tells RAUC it booted from neither slot, so it may
# install into either; the counters stay at 0 until an install marks a slot.
setenv nexiq_reset_arg
setenv nexiq_recovery_reason auto
if test "x${nexiq_manual_recovery}" = x1; then
	setenv nexiq_recovery_reason manual
	echo "NEXIQ: starting requested recovery"
else
	echo "NEXIQ: no bootable slot, starting recovery"
fi
if test "x${NEXIQ_FACTORY_RESET}" = x1; then
	setenv nexiq_reset_arg "nexiq.factory_reset=1"
fi
if fatload mmc 0:1 ${kernel_addr_r} recovery/Image; then
	if fatload mmc 0:1 ${ramdisk_addr_r} recovery/initramfs.cpio.gz; then
		setenv bootargs "${nexiq_console} ${nexiq_fw_video} ${nexiq_quiet} rauc.external nexiq.recovery=1 nexiq.recovery_reason=${nexiq_recovery_reason} ${nexiq_reset_arg}"
		booti ${kernel_addr_r} ${ramdisk_addr_r}:${filesize} ${fdt_addr}
	fi
fi
echo "NEXIQ: recovery unavailable, halting"

# A failed recovery never drops into an interactive bootloader shell.
reset
