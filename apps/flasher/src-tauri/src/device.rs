//! Opening a listed disk for raw writing, and ejecting it afterwards.
//!
//! macOS: unmount the disk's volumes, then ask `authopen` (the system's password prompt) for a
//! read-write file descriptor to that one device; the app itself never runs as root.
//! Windows: lock and dismount each volume on the disk, then open `\\.\PhysicalDriveN`. The app runs
//! elevated on Windows (ADR 0033).

use std::fs::File;

use crate::drives::Drive;

/// An open disk. On Windows the volume locks live as long as this does.
pub struct OpenDisk {
    pub file: File,
    #[cfg(windows)]
    _volumes: Vec<windows_impl::LockedVolume>,
}

#[cfg(target_os = "macos")]
pub fn open(drive: &Drive) -> Result<OpenDisk, String> {
    crate::drives::macos::unmount(&drive.id).map_err(|e| format!("Could not unmount the card: {e}"))?;
    let file = macos_impl::authopen(&drive.device)?;
    Ok(OpenDisk { file })
}

#[cfg(target_os = "macos")]
pub fn eject(drive_id: &str) -> Result<(), String> {
    crate::drives::macos::eject(drive_id)
}

#[cfg(windows)]
pub fn open(drive: &Drive) -> Result<OpenDisk, String> {
    windows_impl::open(drive)
}

#[cfg(windows)]
pub fn eject(_drive_id: &str) -> Result<(), String> {
    // The volume locks are released when the OpenDisk is dropped; Windows then remounts the
    // card's new partitions. Safe removal is left to the system tray in v1.
    Ok(())
}

#[cfg(not(any(target_os = "macos", windows)))]
pub fn open(_drive: &Drive) -> Result<OpenDisk, String> {
    Err("Writing disks is supported on macOS and Windows only".into())
}

#[cfg(not(any(target_os = "macos", windows)))]
pub fn eject(_drive_id: &str) -> Result<(), String> {
    Ok(())
}

#[cfg(target_os = "macos")]
mod macos_impl {
    use std::fs::File;
    use std::io::{self, Read};
    use std::os::fd::{AsRawFd, FromRawFd, OwnedFd};
    use std::process::{Command, Stdio};

    /// Runs `authopen -stdoutpipe`, which asks for an administrator's password and passes the open
    /// descriptor back over a Unix socket (SCM_RIGHTS). This is how Raspberry Pi Imager gets write
    /// access without running as root.
    pub fn authopen(device: &str) -> Result<File, String> {
        if !device.starts_with("/dev/rdisk") {
            return Err(format!("refusing to open {device}"));
        }
        let mut fds = [0i32; 2];
        // SAFETY: socketpair writes two descriptors into `fds` on success.
        if unsafe { libc::socketpair(libc::AF_UNIX, libc::SOCK_STREAM, 0, fds.as_mut_ptr()) } != 0 {
            return Err(format!("socketpair: {}", io::Error::last_os_error()));
        }
        // SAFETY: both descriptors were just created and are owned by nobody else.
        let (ours, theirs) = unsafe { (OwnedFd::from_raw_fd(fds[0]), OwnedFd::from_raw_fd(fds[1])) };

        // The builder is dropped at the end of this block, closing our copy of `theirs`, so the
        // socket reaches end-of-file if authopen exits without sending a descriptor.
        let mut child = {
            let mut cmd = Command::new("/usr/libexec/authopen");
            cmd.args(["-stdoutpipe", "-o", &libc::O_RDWR.to_string(), device])
                .stdin(Stdio::null())
                .stdout(Stdio::from(theirs))
                .stderr(Stdio::piped());
            cmd.spawn().map_err(|e| format!("authopen: {e}"))?
        };
        let received = recv_fd(&ours);
        let status = child.wait().map_err(|e| format!("authopen: {e}"))?;
        match received {
            Ok(fd) => Ok(File::from(fd)),
            Err(_) if !status.success() => {
                let mut why = String::new();
                if let Some(mut err) = child.stderr.take() {
                    let _ = err.read_to_string(&mut why);
                }
                Err(if why.trim().is_empty() {
                    "Permission to write the card was not given".to_string()
                } else {
                    format!("Permission to write the card was not given: {}", why.trim())
                })
            }
            Err(e) => Err(format!("authopen: {e}")),
        }
    }

    fn recv_fd(sock: &OwnedFd) -> io::Result<OwnedFd> {
        let mut data = [0u8; 64];
        let mut iov = libc::iovec {
            iov_base: data.as_mut_ptr().cast(),
            iov_len: data.len(),
        };
        // SAFETY: CMSG_SPACE only computes a size.
        let space = unsafe { libc::CMSG_SPACE(std::mem::size_of::<libc::c_int>() as u32) } as usize;
        let mut control = vec![0u8; space];
        // SAFETY: an all-zero msghdr is a valid empty header; the pointers set below outlive the call.
        let mut msg: libc::msghdr = unsafe { std::mem::zeroed() };
        msg.msg_iov = &mut iov;
        msg.msg_iovlen = 1;
        msg.msg_control = control.as_mut_ptr().cast();
        msg.msg_controllen = space as _;
        let n = loop {
            // SAFETY: `msg` points at live buffers of the stated sizes.
            let n = unsafe { libc::recvmsg(sock.as_raw_fd(), &mut msg, 0) };
            if n < 0 && io::Error::last_os_error().kind() == io::ErrorKind::Interrupted {
                continue;
            }
            break n;
        };
        if n < 0 {
            return Err(io::Error::last_os_error());
        }
        // SAFETY: CMSG_FIRSTHDR reads the header recvmsg just filled; it returns null if there is none.
        let cmsg = unsafe { libc::CMSG_FIRSTHDR(&msg) };
        if cmsg.is_null() {
            return Err(io::Error::new(
                io::ErrorKind::PermissionDenied,
                "no descriptor received",
            ));
        }
        // SAFETY: cmsg is non-null and inside `control`.
        let (level, kind) = unsafe { ((*cmsg).cmsg_level, (*cmsg).cmsg_type) };
        if level != libc::SOL_SOCKET || kind != libc::SCM_RIGHTS {
            return Err(io::Error::new(
                io::ErrorKind::PermissionDenied,
                "unexpected control message",
            ));
        }
        // SAFETY: an SCM_RIGHTS message carries at least one int; read_unaligned copes with alignment.
        let fd = unsafe { std::ptr::read_unaligned(libc::CMSG_DATA(cmsg) as *const libc::c_int) };
        // SAFETY: the kernel installed this descriptor in our process for us alone.
        Ok(unsafe { OwnedFd::from_raw_fd(fd) })
    }
}

#[cfg(windows)]
mod windows_impl {
    use std::ffi::OsStr;
    use std::fs::OpenOptions;
    use std::os::windows::ffi::OsStrExt;
    use std::os::windows::fs::OpenOptionsExt;
    use std::os::windows::io::{AsRawHandle, FromRawHandle, OwnedHandle};
    use std::process::Command;
    use std::ptr::null_mut;

    use windows_sys::Win32::Foundation::{GENERIC_READ, GENERIC_WRITE, INVALID_HANDLE_VALUE};
    use windows_sys::Win32::Storage::FileSystem::{CreateFileW, FILE_SHARE_READ, FILE_SHARE_WRITE, OPEN_EXISTING};
    use windows_sys::Win32::System::IO::DeviceIoControl;
    use windows_sys::Win32::System::Ioctl::{FSCTL_DISMOUNT_VOLUME, FSCTL_LOCK_VOLUME};

    use super::OpenDisk;
    use crate::drives::Drive;

    pub struct LockedVolume(#[allow(dead_code)] OwnedHandle);

    pub fn open(drive: &Drive) -> Result<OpenDisk, String> {
        let number = drive
            .id
            .strip_prefix("PhysicalDrive")
            .and_then(|n| n.parse::<u32>().ok())
            .ok_or_else(|| format!("refusing to open {}", drive.id))?;
        let mut volumes = Vec::new();
        for letter in drive_letters(number)? {
            volumes.push(lock_and_dismount(letter)?);
        }
        let file = OpenOptions::new()
            .read(true)
            .write(true)
            .share_mode(FILE_SHARE_READ | FILE_SHARE_WRITE)
            .open(&drive.device)
            .map_err(|e| format!("Could not open the card: {e}"))?;
        Ok(OpenDisk {
            file,
            _volumes: volumes,
        })
    }

    fn drive_letters(number: u32) -> Result<Vec<char>, String> {
        let query = format!(
            "(Get-Partition -DiskNumber {number} -ErrorAction SilentlyContinue | Where-Object DriveLetter).DriveLetter"
        );
        let out = Command::new("powershell.exe")
            .args(["-NoProfile", "-NonInteractive", "-Command", &query])
            .output()
            .map_err(|e| format!("powershell: {e}"))?;
        Ok(String::from_utf8_lossy(&out.stdout)
            .split_whitespace()
            .filter_map(|s| s.chars().next())
            .filter(char::is_ascii_alphabetic)
            .collect())
    }

    fn lock_and_dismount(letter: char) -> Result<LockedVolume, String> {
        let path: Vec<u16> = OsStr::new(&format!(r"\\.\{letter}:"))
            .encode_wide()
            .chain(Some(0))
            .collect();
        // SAFETY: `path` is NUL-terminated UTF-16; the returned handle is checked below.
        let handle = unsafe {
            CreateFileW(
                path.as_ptr(),
                GENERIC_READ | GENERIC_WRITE,
                FILE_SHARE_READ | FILE_SHARE_WRITE,
                null_mut(),
                OPEN_EXISTING,
                0,
                null_mut(),
            )
        };
        if handle == INVALID_HANDLE_VALUE {
            return Err(format!(
                "Could not open volume {letter}: {}",
                std::io::Error::last_os_error()
            ));
        }
        // SAFETY: handle is valid and now owned here.
        let owned = unsafe { OwnedHandle::from_raw_handle(handle as _) };
        for (code, what) in [(FSCTL_LOCK_VOLUME, "lock"), (FSCTL_DISMOUNT_VOLUME, "dismount")] {
            let mut returned = 0u32;
            // SAFETY: these control codes take no buffers.
            let ok = unsafe {
                DeviceIoControl(
                    owned.as_raw_handle() as _,
                    code,
                    null_mut(),
                    0,
                    null_mut(),
                    0,
                    &mut returned,
                    null_mut(),
                )
            };
            if ok == 0 {
                return Err(format!(
                    "Could not {what} volume {letter}: close any window using the card and try again ({})",
                    std::io::Error::last_os_error()
                ));
            }
        }
        Ok(LockedVolume(owned))
    }
}
