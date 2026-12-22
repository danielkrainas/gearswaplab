//! Gearswap Lab, as a desktop app.
//!
//! The web version split the work between a Go service (storage, rules) and a
//! Nuxt client (the editor, code generation). Here the Nuxt client is the
//! window and this crate is everything the service did that still makes sense
//! on one machine: keeping projects, enforcing what makes one valid, writing
//! files, and keeping the app itself up to date.

mod commands;
mod db;
mod error;
mod library;
mod mcp;
mod model;
mod selfupdate;
mod settings;
mod signing;
mod state;

use std::sync::Mutex;
use std::time::Duration;

use tauri::{Manager, RunEvent};

use state::AppState;

/// How often a running app looks again, after the check at startup.
const RECHECK_EVERY: Duration = Duration::from_secs(6 * 60 * 60);

/// `gearswaplab mcp`: relay MCP over stdio to the running app, for clients
/// that start servers as a command. Returns the exit code.
pub fn mcp_stdio() -> i32 {
    mcp::stdio::run()
}

pub fn run() {
    let mut builder = tauri::Builder::default();

    #[cfg(desktop)]
    {
        builder = builder.plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            if let Some(w) = app.get_webview_window("main") {
                let _ = w.unminimize();
                let _ = w.set_focus();
            }
        }));
    }

    let app = builder
        .plugin(
            tauri_plugin_log::Builder::new()
                .level(log::LevelFilter::Info)
                .max_file_size(2 * 1024 * 1024)
                .build(),
        )
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_dialog::init())
        .setup(|app| {
            // GSL_DATA_DIR points a run at another folder: a portable copy,
            // or a test that must not touch anyone's real projects.
            let data_dir = match std::env::var_os("GSL_DATA_DIR").filter(|v| !v.is_empty()) {
                Some(dir) => std::path::PathBuf::from(dir),
                None => app.path().app_data_dir()?,
            };
            let db_path = data_dir.join("gearswaplab.db");
            let conn = db::open(&db_path).map_err(|e| format!("Couldn't open {}: {e}", db_path.display()))?;
            if let Err(e) = library::add_starter_once(&conn) {
                log::warn!("starter catalog: {e}");
            }
            let version = app.package_info().version.to_string();
            let client = reqwest::Client::builder()
                .user_agent(format!("GearswapLab/{version}"))
                .connect_timeout(Duration::from_secs(15))
                .build()?;

            app.manage(AppState {
                db: Mutex::new(conn),
                data_dir,
                db_path,
                updater: Mutex::new(selfupdate::Updater::new(version.clone())),
                version,
                client,
                update_lock: tokio::sync::Mutex::new(()),
                mcp: mcp::Mcp::default(),
            });

            // Agents, if the user turned them on last time.
            tauri::async_runtime::spawn(mcp::apply(app.handle().clone()));

            // Look for updates shortly after the window is up, then now and
            // then, unless the user turned that off.
            let handle = app.handle().clone();
            tauri::async_runtime::spawn(async move {
                tokio::time::sleep(Duration::from_secs(3)).await;
                loop {
                    let s = commands::app_settings(&handle);
                    if s.check_updates {
                        if let Err(e) = selfupdate::check(&handle, s.auto_download_updates).await {
                            log::warn!("update check failed: {e}");
                        }
                    }
                    tokio::time::sleep(RECHECK_EVERY).await;
                }
            });
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            commands::app_info,
            commands::list_projects,
            commands::get_project,
            commands::project_history,
            commands::create_project,
            commands::save_project,
            commands::delete_project,
            commands::duplicate_project,
            commands::restore_version,
            commands::find_snugswap,
            commands::set_version_note,
            commands::get_settings,
            commands::update_settings,
            commands::choose_folder,
            commands::export_lua,
            commands::export_project_file,
            commands::import_project_file,
            commands::update_status,
            commands::update_check,
            commands::update_download,
            commands::update_restart,
            library::save_recipe_file,
            library::open_recipe_file,
            library::list_catalogs,
            library::add_catalog,
            library::refresh_catalog,
            library::remove_catalog,
            library::catalog_recipe,
            library::catalog_project,
            library::add_starter_catalog,
            library::save_my_recipe,
            mcp::mcp_status,
            mcp::mcp_regenerate_token,
            mcp::mcp_set_editing,
            mcp::bridge::mcp_bridge_reply,
        ])
        .build(tauri::generate_context!())
        .expect("error while building Gearswap Lab");

    app.run(|handle, event| {
        if let RunEvent::Exit = event {
            selfupdate::apply_on_exit(handle);
        }
    });
}
