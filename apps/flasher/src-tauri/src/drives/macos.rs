//! Disks on macOS, from `diskutil -plist`.

use std::collections::HashSet;
use std::process::Command;

use plist::{Dictionary, Value};

use super::{Bus, Drive};

pub fn list() -> Result<Vec<Drive>, String> {
    let system = system_disks()?;
    let listing = diskutil(&["list", "-plist", "external"])?;
    let whole = listing
        .as_dictionary()
        .and_then(|d| d.get("WholeDisks"))
        .and_then(Value::as_array)
        .ok_or("diskutil list returned no WholeDisks")?;
    let mut drives = Vec::new();
    for id in whole.iter().filter_map(Value::as_string) {
        let info = diskutil(&["info", "-plist", id])?;
        if let Some(d) = info.as_dictionary().and_then(|d| from_info(d, &system)) {
            drives.push(d);
        }
    }
    Ok(drives)
}

/// The whole disks that hold the running system: the container `/` lives in and the physical
/// disks behind it (APFS puts `/` on a synthesized disk backed by, say, `disk0`).
fn system_disks() -> Result<HashSet<String>, String> {
    let root = diskutil(&["info", "-plist", "/"])?;
    let parent = root
        .as_dictionary()
        .and_then(|d| d.get("ParentWholeDisk"))
        .and_then(Value::as_string)
        .ok_or("diskutil could not name the system disk")?
        .to_string();
    let mut disks = HashSet::from([parent.clone()]);
    let container = diskutil(&["info", "-plist", &parent])?;
    disks.extend(physical_stores(container.as_dictionary()));
    Ok(disks)
}

fn physical_stores(container: Option<&Dictionary>) -> Vec<String> {
    container
        .and_then(|d| d.get("APFSPhysicalStores"))
        .and_then(Value::as_array)
        .into_iter()
        .flatten()
        .filter_map(|s| s.as_dictionary()?.get("APFSPhysicalStore")?.as_string())
        .map(whole_disk)
        .collect()
}

/// `disk0s2` → `disk0`.
pub fn whole_disk(id: &str) -> String {
    match id.strip_prefix("disk").and_then(|rest| rest.find('s').map(|i| i + 4)) {
        Some(end) => id[..end].to_string(),
        None => id.to_string(),
    }
}

pub fn from_info(info: &Dictionary, system: &HashSet<String>) -> Option<Drive> {
    let text = |k: &str| info.get(k).and_then(Value::as_string).unwrap_or("").to_string();
    let flag = |k: &str| info.get(k).and_then(Value::as_boolean).unwrap_or(false);
    let id = text("DeviceIdentifier");
    if id.is_empty() || (info.contains_key("WholeDisk") && !flag("WholeDisk")) {
        return None;
    }
    let size = info
        .get("TotalSize")
        .or_else(|| info.get("Size"))
        .and_then(Value::as_unsigned_integer)
        .unwrap_or(0);
    let bus = match text("BusProtocol").as_str() {
        "USB" => Bus::Usb,
        "Secure Digital" | "SD" => Bus::Sd,
        "Disk Image" => Bus::DiskImage,
        _ => Bus::Other,
    };
    let mut model = text("MediaName");
    if model.is_empty() {
        model = text("IORegistryEntryName");
    }
    Some(Drive {
        device: format!("/dev/r{id}"),
        system: system.contains(&id),
        id,
        model: model.trim().to_string(),
        size,
        bus,
        removable: flag("Removable") || flag("RemovableMedia") || flag("Ejectable"),
        internal: flag("Internal"),
        virtual_disk: text("VirtualOrPhysical") == "Virtual",
        read_only: info.contains_key("WritableMedia") && !flag("WritableMedia"),
    })
}

fn diskutil(args: &[&str]) -> Result<Value, String> {
    let out = Command::new("/usr/sbin/diskutil")
        .args(args)
        .output()
        .map_err(|e| format!("diskutil: {e}"))?;
    if !out.status.success() {
        return Err(format!(
            "diskutil {} failed: {}",
            args.join(" "),
            String::from_utf8_lossy(&out.stderr).trim()
        ));
    }
    Value::from_reader_xml(&out.stdout[..]).map_err(|e| format!("diskutil output: {e}"))
}

/// Unmounts every volume on the disk so it can be opened for raw writing.
pub fn unmount(id: &str) -> Result<(), String> {
    run(&["unmountDisk", id])
}

pub fn eject(id: &str) -> Result<(), String> {
    run(&["eject", id])
}

fn run(args: &[&str]) -> Result<(), String> {
    let out = Command::new("/usr/sbin/diskutil")
        .args(args)
        .output()
        .map_err(|e| format!("diskutil: {e}"))?;
    if out.status.success() {
        Ok(())
    } else {
        Err(String::from_utf8_lossy(&out.stderr).trim().to_string())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn info(xml_body: &str) -> Dictionary {
        let xml =
            format!(r#"<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>{xml_body}</dict></plist>"#);
        Value::from_reader_xml(xml.as_bytes())
            .unwrap()
            .into_dictionary()
            .unwrap()
    }

    const SD: &str = "<key>DeviceIdentifier</key><string>disk4</string>\
        <key>WholeDisk</key><true/>\
        <key>MediaName</key><string>SD Card Reader </string>\
        <key>BusProtocol</key><string>Secure Digital</string>\
        <key>TotalSize</key><integer>31914983424</integer>\
        <key>Internal</key><false/><key>Removable</key><true/>\
        <key>VirtualOrPhysical</key><string>Physical</string>\
        <key>WritableMedia</key><true/>";

    #[test]
    fn reads_an_sd_card() {
        let d = from_info(&info(SD), &HashSet::new()).unwrap();
        assert_eq!(d.id, "disk4");
        assert_eq!(d.device, "/dev/rdisk4");
        assert_eq!(d.model, "SD Card Reader");
        assert_eq!(d.size, 31_914_983_424);
        assert_eq!(d.bus, Bus::Sd);
        assert!(d.removable && !d.internal && !d.system && !d.read_only);
        assert!(super::super::offerable(&d, Default::default()));
    }

    #[test]
    fn marks_the_system_disk() {
        let d = from_info(&info(SD), &HashSet::from(["disk4".to_string()])).unwrap();
        assert!(d.system);
        assert!(!super::super::offerable(&d, Default::default()));
    }

    #[test]
    fn reads_the_internal_ssd_as_internal() {
        let d = from_info(
            &info(
                "<key>DeviceIdentifier</key><string>disk0</string><key>WholeDisk</key><true/>\
                 <key>MediaName</key><string>APPLE SSD AP0256Z</string><key>BusProtocol</key><string>Apple Fabric</string>\
                 <key>Size</key><integer>251000193024</integer><key>Internal</key><true/>\
                 <key>Removable</key><false/><key>VirtualOrPhysical</key><string>Unknown</string>",
            ),
            &HashSet::new(),
        )
        .unwrap();
        assert!(d.internal);
        assert_eq!(d.bus, Bus::Other);
        assert!(!super::super::offerable(
            &d,
            super::super::Rules {
                show_large: true,
                allow_disk_images: true
            }
        ));
    }

    #[test]
    fn reads_a_ram_disk_as_a_disk_image() {
        let d = from_info(
            &info(
                "<key>DeviceIdentifier</key><string>disk7</string><key>WholeDisk</key><true/>\
                 <key>MediaName</key><string>Disk Image</string><key>BusProtocol</key><string>Disk Image</string>\
                 <key>TotalSize</key><integer>4294967296</integer><key>Internal</key><false/>\
                 <key>VirtualOrPhysical</key><string>Virtual</string><key>WritableMedia</key><true/>",
            ),
            &HashSet::new(),
        )
        .unwrap();
        assert_eq!(d.bus, Bus::DiskImage);
        assert!(!super::super::offerable(&d, Default::default()));
    }

    #[test]
    fn skips_partitions() {
        let part = SD.replace("<key>WholeDisk</key><true/>", "<key>WholeDisk</key><false/>");
        assert_eq!(from_info(&info(&part), &HashSet::new()), None);
    }

    #[test]
    fn finds_whole_disks() {
        assert_eq!(whole_disk("disk0s2"), "disk0");
        assert_eq!(whole_disk("disk12s1"), "disk12");
        assert_eq!(whole_disk("disk3"), "disk3");
        let container = info(
            "<key>APFSPhysicalStores</key><array><dict><key>APFSPhysicalStore</key><string>disk0s2</string></dict></array>",
        );
        assert_eq!(physical_stores(Some(&container)), vec!["disk0"]);
    }
}
