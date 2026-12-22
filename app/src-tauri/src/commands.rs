//! What the UI can ask for. Each command is a thin call into `db`, `settings`
//! or `selfupdate`; the rules live there.
//!
//! Database commands run off the main thread (`async`), so a slow disk never
//! freezes the window. File dialogs are opened from here rather than from the
//! page, so the page never gets to name an arbitrary path to write to: it can
//! only ask for a file the user picked, or the GearSwap folder the user chose.

use std::path::{Path, PathBuf};

use serde::Serialize;
use tauri::{AppHandle, State};
use tauri_plugin_dialog::DialogExt;

use crate::db;
use crate::error::{Error, Result};
use crate::model::*;
use crate::selfupdate;
use crate::settings::{self, Settings};
use crate::state::AppState;

#[derive(Serialize)]
pub struct AppInfo {
    version: String,
    data_dir: String,
    db_path: String,
    os: &'static str,
    arch: &'static str,
    frameworks: Vec<Framework>,
}

#[tauri::command]
pub fn app_info(state: State<'_, AppState>) -> AppInfo {
    AppInfo {
        version: state.version.clone(),
        data_dir: state.data_dir.to_string_lossy().into(),
        db_path: state.db_path.to_string_lossy().into(),
        os: std::env::consts::OS,
        arch: std::env::consts::ARCH,
        frameworks: frameworks(),
    }
}

// ---------------------------------------------------------------- projects

#[tauri::command(async)]
pub fn list_projects(state: State<'_, AppState>) -> Result<Vec<Project>> {
    state.db(|c| db::list_projects(c))
}

#[tauri::command(async)]
pub fn get_project(state: State<'_, AppState>, id: String) -> Result<ProjectDocument> {
    state.db(|c| db::get_document(c, &id))
}

#[tauri::command(async)]
pub fn project_history(state: State<'_, AppState>, id: String) -> Result<Vec<ProjectVersion>> {
    state.db(|c| db::project_versions(c, &id))
}

#[tauri::command(async)]
pub fn create_project(state: State<'_, AppState>, input: NewProject) -> Result<Project> {
    state.db(|c| db::create_project(c, input))
}

#[tauri::command(async)]
pub fn save_project(state: State<'_, AppState>, id: String, input: SaveProject) -> Result<ProjectDocument> {
    state.db(|c| db::save_project(c, &id, input))
}

#[tauri::command(async)]
pub fn delete_project(state: State<'_, AppState>, id: String) -> Result<()> {
    state.db(|c| db::delete_project(c, &id))
}

/// Puts a project back the way it was at `version`, as a new version.
#[tauri::command(async)]
pub fn restore_version(state: State<'_, AppState>, id: String, version: i64) -> Result<ProjectDocument> {
    state.db(|c| db::restore_version(c, &id, version, None))
}

/// Puts a note on a version already saved.
#[tauri::command(async)]
pub fn set_version_note(state: State<'_, AppState>, id: String, version: i64, reason: Option<String>) -> Result<()> {
    state.db(|c| db::set_version_note(c, &id, version, reason))
}

#[tauri::command(async)]
pub fn duplicate_project(state: State<'_, AppState>, id: String, name: Option<String>) -> Result<Project> {
    state.db(|c| db::duplicate_project(c, &id, name))
}

// ---------------------------------------------------------------- settings

#[tauri::command(async)]
pub fn get_settings(state: State<'_, AppState>) -> Result<Settings> {
    state.db(|c| settings::load(c))
}

#[tauri::command(async)]
pub fn update_settings(app: AppHandle, state: State<'_, AppState>, settings: Settings) -> Result<Settings> {
    let saved = state.db(|c| settings::save(c, &settings))?;
    // Agents on or off, or on another port: the server follows.
    tauri::async_runtime::spawn(crate::mcp::apply(app));
    Ok(saved)
}

/// Asks for the GearSwap data folder. Nothing is stored until the settings
/// are saved; this only answers with what was picked.
#[tauri::command(async)]
pub fn choose_folder(app: AppHandle, start: Option<String>) -> Result<Option<String>> {
    let mut d = app.dialog().file().set_title("Choose your GearSwap data folder");
    if let Some(s) = start.filter(|s| Path::new(s).is_dir()) {
        d = d.set_directory(s);
    }
    Ok(d.blocking_pick_folder().and_then(|p| p.into_path().ok()).map(|p| p.to_string_lossy().into()))
}

// ---------------------------------------------------------------- export

#[derive(Debug, Clone, Copy, serde::Deserialize, PartialEq, Eq)]
#[serde(rename_all = "snake_case")]
pub enum Destination {
    /// The GearSwap folder from settings.
    GearswapDir,
    /// Wherever the file was written last time.
    Last,
    /// Ask with a save dialog.
    Choose,
}

#[derive(Serialize, Default)]
pub struct ExportOutcome {
    /// Where the file went; absent when the dialog was dismissed or the write
    /// is waiting on confirmation.
    path: Option<String>,
    /// The file is there already and `overwrite` was not given: ask first.
    exists: Option<String>,
}

pub(crate) fn write_file(path: &Path, contents: &str) -> Result<()> {
    // Write beside the target and rename over it, so a file GearSwap is
    // reading is never seen half-written.
    let name = path.file_name().map(|n| n.to_string_lossy().to_string()).unwrap_or_default();
    let tmp = path.with_file_name(format!(".{name}.tmp"));
    std::fs::write(&tmp, contents)?;
    std::fs::rename(&tmp, path).inspect_err(|_| {
        let _ = std::fs::remove_file(&tmp);
    })?;
    Ok(())
}

/// Writes the generated Lua. The page sends the text it generated (it is the
/// one that knows how) and says where it should go.
#[tauri::command(async)]
pub fn export_lua(
    app: AppHandle,
    state: State<'_, AppState>,
    project_id: String,
    file_name: String,
    contents: String,
    destination: Destination,
    overwrite: bool,
) -> Result<ExportOutcome> {
    let file_name = normalize_file_name(Some(file_name))?.ok_or_else(|| Error::invalid("The file needs a name."))?;
    let project = state.db(|c| db::get_project(c, &project_id))?;

    let path: PathBuf = match destination {
        Destination::GearswapDir => {
            let dir = state
                .db(|c| settings::load(c))?
                .gearswap_dir
                .ok_or_else(|| Error::invalid("Choose your GearSwap data folder in Settings first."))?;
            let dir = PathBuf::from(dir);
            if !dir.is_dir() {
                return Err(Error::invalid(format!("The GearSwap folder {} isn't there any more. Check Settings.", dir.display())));
            }
            dir.join(&file_name)
        }
        Destination::Last => {
            let last = project.last_export_path.ok_or_else(|| Error::invalid("This project hasn't been exported yet."))?;
            PathBuf::from(last)
        }
        Destination::Choose => {
            let mut d = app.dialog().file().add_filter("Lua", &["lua"]).set_file_name(&file_name).set_title("Save GearSwap file");
            let start = project
                .last_export_path
                .as_deref()
                .and_then(|p| Path::new(p).parent().map(Path::to_path_buf))
                .or_else(|| state.db(|c| settings::load(c)).ok().and_then(|s| s.gearswap_dir).map(PathBuf::from));
            if let Some(dir) = start.filter(|d| d.is_dir()) {
                d = d.set_directory(dir);
            }
            match d.blocking_save_file().and_then(|p| p.into_path().ok()) {
                Some(p) => p,
                None => return Ok(ExportOutcome::default()),
            }
        }
    };

    // The save dialog already asked about replacing a file.
    if destination != Destination::Choose && path.exists() && !overwrite {
        return Ok(ExportOutcome { path: None, exists: Some(path.to_string_lossy().into()) });
    }
    write_file(&path, &contents)?;
    let shown = path.to_string_lossy().to_string();
    state.db(|c| db::mark_exported(c, &project_id, &shown))?;
    Ok(ExportOutcome { path: Some(shown), exists: None })
}

/// Saves a project as one `.gsl.json` file, through a save dialog.
#[tauri::command(async)]
pub fn export_project_file(app: AppHandle, state: State<'_, AppState>, id: String) -> Result<Option<String>> {
    let file = state.db(|c| db::export_file(c, &id, &state.version))?;
    let slug: String = file
        .project
        .name
        .chars()
        .map(|c| if c.is_ascii_alphanumeric() { c.to_ascii_lowercase() } else { '-' })
        .collect::<String>()
        .split('-')
        .filter(|s| !s.is_empty())
        .collect::<Vec<_>>()
        .join("-");
    let suggested = format!("{}.gsl.json", if slug.is_empty() { "project" } else { &slug });
    let Some(path) = app
        .dialog()
        .file()
        .add_filter("Gearswap Lab project", &["json"])
        .set_file_name(&suggested)
        .set_title("Export project")
        .blocking_save_file()
        .and_then(|p| p.into_path().ok())
    else {
        return Ok(None);
    };
    write_file(&path, &serde_json::to_string_pretty(&file)?)?;
    Ok(Some(path.to_string_lossy().into()))
}

/// Reads a `.gsl.json` file in as a new project, through an open dialog.
#[tauri::command(async)]
pub fn import_project_file(app: AppHandle, state: State<'_, AppState>) -> Result<Option<Project>> {
    let Some(path) = app
        .dialog()
        .file()
        .add_filter("Gearswap Lab project", &["json"])
        .set_title("Import project")
        .blocking_pick_file()
        .and_then(|p| p.into_path().ok())
    else {
        return Ok(None);
    };
    let meta = std::fs::metadata(&path)?;
    if meta.len() > 32 * 1024 * 1024 {
        return Err(Error::invalid("That file is far too large to be a project."));
    }
    let bytes = std::fs::read(&path)?;
    state.db(|c| db::import_file(c, &bytes)).map(Some)
}

// ---------------------------------------------------------------- updates

#[tauri::command]
pub fn update_status(app: AppHandle) -> selfupdate::Status {
    selfupdate::status(&app)
}

#[tauri::command]
pub async fn update_check(app: AppHandle) -> Result<selfupdate::Status> {
    let auto = app_settings(&app).auto_download_updates;
    selfupdate::check(&app, auto).await
}

#[tauri::command]
pub async fn update_download(app: AppHandle) -> Result<selfupdate::Status> {
    selfupdate::download(&app).await?;
    Ok(selfupdate::status(&app))
}

#[tauri::command]
pub fn update_restart(app: AppHandle) -> Result<()> {
    selfupdate::apply_and_restart(&app)
}

pub fn app_settings(app: &AppHandle) -> Settings {
    use tauri::Manager;
    app.state::<AppState>().db(|c| settings::load(c)).unwrap_or_default()
}

// --------------------------------------------------------------- snugswap

/// Where GearSwap would find SnugSwap for the chosen data folder, if it
/// would: `include('snugswap')` looks in the data folder itself and in
/// GearSwap's `libs` and `libs-dev`, beside it. None when no folder is set or
/// the library isn't in any of those places.
#[tauri::command]
pub async fn find_snugswap(state: State<'_, AppState>) -> Result<Option<String>> {
    let dir = state.db(|c| settings::load(c))?.gearswap_dir;
    Ok(dir.and_then(|d| snugswap_in(Path::new(&d))).map(|p| p.display().to_string()))
}

fn snugswap_in(data: &Path) -> Option<PathBuf> {
    let mut places = vec![data.join("snugswap.lua")];
    if let Some(gearswap) = data.parent() {
        places.push(gearswap.join("libs").join("snugswap.lua"));
        places.push(gearswap.join("libs-dev").join("snugswap.lua"));
    }
    places.into_iter().find(|p| p.is_file())
}

#[cfg(test)]
mod snugswap_tests {
    use super::*;

    #[test]
    fn snugswap_is_found_where_gearswap_looks() {
        let root = std::env::temp_dir().join(format!("gsl-snug-{}", uuid::Uuid::new_v4()));
        let data = root.join("GearSwap").join("data");
        std::fs::create_dir_all(&data).unwrap();
        assert_eq!(snugswap_in(&data), None);

        let libs = root.join("GearSwap").join("libs");
        std::fs::create_dir_all(&libs).unwrap();
        std::fs::write(libs.join("snugswap.lua"), "-- lib").unwrap();
        assert_eq!(snugswap_in(&data), Some(libs.join("snugswap.lua")));

        std::fs::write(data.join("snugswap.lua"), "-- local copy").unwrap();
        assert_eq!(snugswap_in(&data), Some(data.join("snugswap.lua")));
        std::fs::remove_dir_all(&root).unwrap();
    }
}
