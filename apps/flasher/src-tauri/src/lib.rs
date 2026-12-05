//! NEXIQ Flasher: writes NEXIQ OS images to Raspberry Pi SD cards (spec:
//! docs/superpowers/specs/2026-11-09-nexiq-flasher.md).

pub mod commands;
pub mod device;
pub mod drives;
pub mod image;
pub mod library;
#[cfg(target_os = "macos")]
mod menu;
pub mod write;

use std::sync::{Arc, Mutex};

use tauri::Manager;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .setup(|app| {
            #[cfg(target_os = "macos")]
            {
                let dark = app
                    .get_webview_window("main")
                    .and_then(|w| w.theme().ok())
                    .is_some_and(|t| t == tauri::Theme::Dark);
                app.set_menu(menu::build(app.handle(), dark)?)?;
            }
            let data = app.path().app_data_dir()?;
            let library = library::Library::open(data.join("library"))?;
            app.manage(commands::AppState {
                library: Arc::new(library),
                activity: data.join("activity.jsonl"),
                job: Mutex::new(None),
            });
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            commands::app_info,
            commands::list_drives,
            commands::library_list,
            commands::library_import,
            commands::library_remove,
            commands::start_flash,
            commands::cancel_flash,
            commands::eject_drive,
            commands::activity_list,
        ])
        .run(tauri::generate_context!())
        .expect("error while running NEXIQ Flasher");
}
