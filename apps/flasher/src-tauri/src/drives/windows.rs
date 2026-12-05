//! Disks on Windows, from PowerShell's `Get-Disk` as JSON. Parsing is plain Rust so it is tested on
//! every platform; only `list` needs Windows.

use serde::Deserialize;

use super::{Bus, Drive};

/// `BusType` is forced to a string so the enum's name, not its number, arrives.
#[cfg(windows)]
const QUERY: &str = "Get-Disk | Select-Object Number,FriendlyName,Size,IsBoot,IsSystem,IsReadOnly,\
    @{n='BusType';e={\"$($_.BusType)\"}} | ConvertTo-Json -Compress";

#[derive(Debug, Deserialize)]
#[serde(rename_all = "PascalCase")]
struct Row {
    number: u32,
    friendly_name: Option<String>,
    size: Option<u64>,
    bus_type: Option<String>,
    #[serde(default)]
    is_boot: bool,
    #[serde(default)]
    is_system: bool,
    #[serde(default)]
    is_read_only: bool,
}

/// `ConvertTo-Json` writes one object for one disk and an array for several.
pub fn parse(json: &str) -> Result<Vec<Drive>, String> {
    let json = json.trim();
    if json.is_empty() {
        return Ok(Vec::new());
    }
    let rows: Vec<Row> = if json.starts_with('[') {
        serde_json::from_str(json)
    } else {
        serde_json::from_str::<Row>(json).map(|r| vec![r])
    }
    .map_err(|e| format!("Get-Disk output: {e}"))?;
    Ok(rows.into_iter().map(drive).collect())
}

fn drive(r: Row) -> Drive {
    let bus_name = r.bus_type.unwrap_or_default();
    let bus = match bus_name.as_str() {
        "USB" => Bus::Usb,
        "SD" | "MMC" => Bus::Sd,
        "File Backed Virtual" | "Virtual" => Bus::DiskImage,
        _ => Bus::Other,
    };
    Drive {
        id: format!("PhysicalDrive{}", r.number),
        device: format!(r"\\.\PhysicalDrive{}", r.number),
        model: r.friendly_name.unwrap_or_default().trim().to_string(),
        size: r.size.unwrap_or(0),
        bus,
        removable: matches!(bus, Bus::Usb | Bus::Sd),
        internal: matches!(bus_name.as_str(), "SATA" | "NVMe" | "SAS" | "RAID" | "ATA" | "SCSI"),
        system: r.is_boot || r.is_system,
        virtual_disk: bus == Bus::DiskImage,
        read_only: r.is_read_only,
    }
}

#[cfg(windows)]
pub fn list() -> Result<Vec<Drive>, String> {
    use std::os::windows::process::CommandExt;
    const CREATE_NO_WINDOW: u32 = 0x0800_0000;
    let out = std::process::Command::new("powershell.exe")
        .args(["-NoProfile", "-NonInteractive", "-Command", QUERY])
        .creation_flags(CREATE_NO_WINDOW)
        .output()
        .map_err(|e| format!("powershell: {e}"))?;
    if !out.status.success() {
        return Err(String::from_utf8_lossy(&out.stderr).trim().to_string());
    }
    parse(&String::from_utf8_lossy(&out.stdout))
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::drives::{Rules, offerable};

    const TWO: &str = r#"[
      {"Number":0,"FriendlyName":"Samsung SSD 980","Size":1000204886016,"IsBoot":true,"IsSystem":true,"IsReadOnly":false,"BusType":"NVMe"},
      {"Number":2,"FriendlyName":"Generic- SD/MMC ","Size":31914983424,"IsBoot":false,"IsSystem":false,"IsReadOnly":false,"BusType":"SD"}
    ]"#;

    #[test]
    fn reads_get_disk_output() {
        let drives = parse(TWO).unwrap();
        assert_eq!(drives.len(), 2);
        let card = &drives[1];
        assert_eq!(card.device, r"\\.\PhysicalDrive2");
        assert_eq!(card.model, "Generic- SD/MMC");
        assert!(offerable(card, Rules::default()));
        assert!(drives[0].system && drives[0].internal);
        assert!(!offerable(
            &drives[0],
            Rules {
                show_large: true,
                allow_disk_images: true
            }
        ));
    }

    #[test]
    fn reads_a_single_object() {
        let one = r#"{"Number":3,"FriendlyName":"USB SD Reader","Size":63864569856,"IsBoot":false,"IsSystem":false,"IsReadOnly":false,"BusType":"USB"}"#;
        let drives = parse(one).unwrap();
        assert_eq!(drives[0].bus, Bus::Usb);
        assert!(offerable(&drives[0], Rules::default()));
    }

    #[test]
    fn drops_virtual_and_read_only_disks() {
        let json = r#"[{"Number":4,"FriendlyName":"Msft Virtual Disk","Size":4294967296,"BusType":"File Backed Virtual"},
                       {"Number":5,"FriendlyName":"Locked card","Size":8000000000,"IsReadOnly":true,"BusType":"SD"}]"#;
        for d in parse(json).unwrap() {
            assert!(!offerable(&d, Rules::default()), "{d:?}");
        }
    }

    #[test]
    fn empty_output_is_no_disks() {
        assert!(parse("  \n").unwrap().is_empty());
    }
}
