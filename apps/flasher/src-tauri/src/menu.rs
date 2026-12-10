//! The macOS menu bar, with an About panel showing the NEXIQ mark, the version and its build.
//! Windows has no app menu.

use tauri::image::Image;
use tauri::menu::{AboutMetadata, Menu, PredefinedMenuItem, Submenu};
use tauri::{AppHandle, Runtime};

pub fn build<R: Runtime>(app: &AppHandle<R>, dark: bool) -> tauri::Result<Menu<R>> {
    // The bare NEXIQ mark, without the app icon's square, in the shade that reads on the panel.
    let mark: &[u8] = if dark {
        include_bytes!("../icons/about-mark-on-dark.png")
    } else {
        include_bytes!("../icons/about-mark-on-light.png")
    };
    // macOS shows "Version <version> (<short_version>)": the release, then the build it came from.
    let about = AboutMetadata {
        name: Some("NEXIQ Flasher".into()),
        version: Some(format!("Version {}", env!("CARGO_PKG_VERSION"))),
        short_version: Some(env!("NEXIQ_BUILD").into()),
        copyright: Some("© 2026 Arshad Aiyoob".into()),
        icon: Image::from_bytes(mark).ok(),
        ..Default::default()
    };

    let app_menu = Submenu::with_items(
        app,
        "NEXIQ Flasher",
        true,
        &[
            &PredefinedMenuItem::about(app, Some("About NEXIQ Flasher"), Some(about))?,
            &PredefinedMenuItem::separator(app)?,
            &PredefinedMenuItem::services(app, None)?,
            &PredefinedMenuItem::separator(app)?,
            &PredefinedMenuItem::hide(app, Some("Hide NEXIQ Flasher"))?,
            &PredefinedMenuItem::hide_others(app, None)?,
            &PredefinedMenuItem::show_all(app, None)?,
            &PredefinedMenuItem::separator(app)?,
            &PredefinedMenuItem::quit(app, Some("Quit NEXIQ Flasher"))?,
        ],
    )?;
    let edit = Submenu::with_items(
        app,
        "Edit",
        true,
        &[
            &PredefinedMenuItem::undo(app, None)?,
            &PredefinedMenuItem::redo(app, None)?,
            &PredefinedMenuItem::separator(app)?,
            &PredefinedMenuItem::cut(app, None)?,
            &PredefinedMenuItem::copy(app, None)?,
            &PredefinedMenuItem::paste(app, None)?,
            &PredefinedMenuItem::select_all(app, None)?,
        ],
    )?;
    let window = Submenu::with_items(
        app,
        "Window",
        true,
        &[
            &PredefinedMenuItem::minimize(app, None)?,
            &PredefinedMenuItem::maximize(app, Some("Zoom"))?,
            &PredefinedMenuItem::separator(app)?,
            &PredefinedMenuItem::close_window(app, None)?,
        ],
    )?;
    Menu::with_items(app, &[&app_menu, &edit, &window])
}
