//! The disks the flasher may offer. Listing is per OS; the decision of which disks are safe to show
//! is one function, `offerable`, so both platforms apply the same rules (spec, safety 1).

use serde::Serialize;

#[cfg(target_os = "macos")]
pub mod macos;
#[cfg(any(windows, test))]
pub mod windows;

/// Above this a disk is far more likely to be someone's backup drive than an SD card.
pub const LARGE_DRIVE: u64 = 512 * 1_000_000_000;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "kebab-case")]
pub enum Bus {
    Usb,
    Sd,
    DiskImage,
    Other,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Drive {
    /// `disk4` on macOS, `PhysicalDrive2` on Windows.
    pub id: String,
    /// What the OS opens for raw writes: `/dev/rdisk4`, `\\.\PhysicalDrive2`.
    pub device: String,
    pub model: String,
    pub size: u64,
    pub bus: Bus,
    pub removable: bool,
    pub internal: bool,
    /// The disk the running system lives on.
    pub system: bool,
    pub virtual_disk: bool,
    pub read_only: bool,
}

#[derive(Debug, Clone, Copy, Default)]
pub struct Rules {
    pub show_large: bool,
    /// Developer builds only: lets a RAM disk stand in for an SD card.
    pub allow_disk_images: bool,
}

/// True when the flasher may offer this disk for writing.
pub fn offerable(d: &Drive, rules: Rules) -> bool {
    if d.internal || d.system || d.read_only || d.size == 0 {
        return false;
    }
    if d.virtual_disk || d.bus == Bus::DiskImage {
        return rules.allow_disk_images && d.bus == Bus::DiskImage;
    }
    let card_like = d.removable || matches!(d.bus, Bus::Usb | Bus::Sd);
    card_like && (rules.show_large || d.size <= LARGE_DRIVE)
}

/// Every offerable disk on this computer.
pub fn list(rules: Rules) -> Result<Vec<Drive>, String> {
    #[cfg(target_os = "macos")]
    let all = macos::list()?;
    #[cfg(windows)]
    let all = windows::list()?;
    #[cfg(not(any(target_os = "macos", windows)))]
    let all: Vec<Drive> = Vec::new();
    Ok(all.into_iter().filter(|d| offerable(d, rules)).collect())
}

#[cfg(test)]
pub(crate) fn sd_card() -> Drive {
    Drive {
        id: "disk4".into(),
        device: "/dev/rdisk4".into(),
        model: "SD Card Reader".into(),
        size: 31_914_983_424,
        bus: Bus::Sd,
        removable: true,
        internal: false,
        system: false,
        virtual_disk: false,
        read_only: false,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn offers_an_sd_card() {
        assert!(offerable(&sd_card(), Rules::default()));
    }

    #[test]
    fn never_offers_internal_system_or_read_only_disks() {
        for d in [
            Drive {
                internal: true,
                ..sd_card()
            },
            Drive {
                system: true,
                ..sd_card()
            },
            Drive {
                read_only: true,
                ..sd_card()
            },
            Drive { size: 0, ..sd_card() },
        ] {
            assert!(
                !offerable(
                    &d,
                    Rules {
                        show_large: true,
                        allow_disk_images: true
                    }
                ),
                "{d:?}"
            );
        }
    }

    #[test]
    fn hides_large_drives_unless_asked() {
        let big = Drive {
            size: 2_000_000_000_000,
            bus: Bus::Usb,
            ..sd_card()
        };
        assert!(!offerable(&big, Rules::default()));
        assert!(offerable(
            &big,
            Rules {
                show_large: true,
                ..Rules::default()
            }
        ));
    }

    #[test]
    fn offers_disk_images_only_in_developer_mode() {
        let ram = Drive {
            bus: Bus::DiskImage,
            virtual_disk: true,
            removable: false,
            ..sd_card()
        };
        assert!(!offerable(&ram, Rules::default()));
        assert!(offerable(
            &ram,
            Rules {
                allow_disk_images: true,
                ..Rules::default()
            }
        ));
        let other_virtual = Drive {
            bus: Bus::Other,
            virtual_disk: true,
            ..sd_card()
        };
        assert!(!offerable(
            &other_virtual,
            Rules {
                allow_disk_images: true,
                ..Rules::default()
            }
        ));
    }

    #[test]
    fn needs_a_removable_or_card_bus() {
        let fixed = Drive {
            bus: Bus::Other,
            removable: false,
            ..sd_card()
        };
        assert!(!offerable(&fixed, Rules::default()));
    }
}
