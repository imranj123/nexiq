# NEXIQ boot screen assets

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

The appliance has one boot screen from power-on to the player: U-Boot paints
it, `nexiq-splash` carries the progress bar through Linux, and the player's
`SplashWidget` finishes it. See "Boot screen" in `os/README.md` for the stages.

Everything here is generated. Change the design or the mark
(`apps/mobile/assets/images/icon.png`), then regenerate and commit the outputs:

```bash
assets/brand/boot-splash/make-boot-splash.sh
```

| File | Read by |
|------|---------|
| `boot-splash.png` | `os/buildroot/board/nexiq/common/post-image.sh` (U-Boot's `splash.bmp`) and the `nexiq-splash` package (its base frame) |
| `boot-splash/uboot-NN.png` | `post-image.sh` (the bar strips `boot.cmd` paints) and `os/tests/boot-splash.sh` |
| `boot-splash/bar-full.png`, `bar-cap.png` | The `nexiq-splash` package |
| `boot-splash/geometry.env` | `nexiq-splash`, `post-image.sh` and `os/tests/boot-splash.sh` |

The generator also writes `player/assets/images/nexiq-badge.png` for
`SplashWidget`.

The Plymouth-era splash (`splash.png`, its static, legacy and spinner variants,
`nexiq.jpg` and the composition wireframe) was removed on 2026-09-30; it is in
git history if needed.
