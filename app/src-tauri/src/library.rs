//! Recipes and catalogs: Lab content that comes from outside a project.
//!
//! A **recipe** is a piece of a flow saved on its own: one or more
//! registrations (with the Lua around them), file-level Lua, or a single gear
//! fragment meant to be plugged into a socket. It carries the gear sets and
//! modes its blocks name, so dropping it into another project brings what it
//! needs. Building and applying one is the page's work, since the page is
//! what understands a flow; here a recipe file is written, read, and checked
//! against the same rules a save is.
//!
//! A **catalog** is an author's list of recipes and project templates. Each
//! entry points at its file by URL, by a path relative to the catalog, or by
//! a path on this computer. Catalogs the user adds are kept in the database
//! with the copy last fetched, so they can be browsed offline.
//!
//! The page only ever names a catalog and an entry in it; where that entry's
//! file is gets worked out here from what is stored. And a catalog that came
//! from the web may only point at the web, never at files on this computer.

use std::path::{Path, PathBuf};
use std::time::Duration;

use reqwest::Url;
use rusqlite::{params, Connection, OptionalExtension};
use serde::{Deserialize, Serialize};
use serde_json::Value;
use tauri::{AppHandle, State};
use tauri_plugin_dialog::DialogExt;

use crate::db;
use crate::error::{Error, Result};
use crate::model::*;
use crate::state::AppState;

pub const RECIPE_FILE_FORMAT: &str = "gearswaplab.recipe";
pub const CATALOG_FILE_FORMAT: &str = "gearswaplab.catalog";

const MAX_CATALOG_BYTES: u64 = 4 * 1024 * 1024;
const MAX_RECIPE_BYTES: u64 = 4 * 1024 * 1024;
const MAX_PROJECT_BYTES: u64 = 32 * 1024 * 1024;
const MAX_AUTHOR_LENGTH: usize = 120;
const MAX_DESCRIPTION_LENGTH: usize = 2000;
const FETCH_TIMEOUT: Duration = Duration::from_secs(30);

// ---------------------------------------------------------------- locations

/// Where a file is: on the web, or on this computer.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Location {
    Remote(Url),
    Local(PathBuf),
}

fn is_web(s: &str) -> bool {
    let lower = s.to_ascii_lowercase();
    lower.starts_with("https://") || lower.starts_with("http://")
}

fn is_file_url(s: &str) -> bool {
    s.to_ascii_lowercase().starts_with("file://")
}

/// `~/x` as the home folder's `x`, which is how people write paths.
fn expand_home(s: &str) -> PathBuf {
    if let Some(rest) = s.strip_prefix("~/").or_else(|| s.strip_prefix("~\\")) {
        let home = std::env::var_os(if cfg!(windows) { "USERPROFILE" } else { "HOME" });
        if let Some(home) = home {
            return PathBuf::from(home).join(rest);
        }
    }
    PathBuf::from(s)
}

fn file_url_path(s: &str) -> Result<PathBuf> {
    Url::parse(s)
        .ok()
        .and_then(|u| u.to_file_path().ok())
        .ok_or_else(|| Error::invalid(format!("{s} isn't a file address this computer can open.")))
}

impl Location {
    /// A catalog's address as the user gave it: a web address, a `file://`
    /// address, or a whole path.
    pub fn parse(source: &str) -> Result<Location> {
        let s = source.trim();
        if s.is_empty() {
            return Err(Error::invalid("Give the catalog's web address or the path to its file."));
        }
        if is_web(s) {
            return Url::parse(s)
                .map(Location::Remote)
                .map_err(|e| Error::invalid(format!("{s} isn't a valid web address ({e}).")));
        }
        if is_file_url(s) {
            return file_url_path(s).map(Location::Local);
        }
        let path = expand_home(s);
        if !path.is_absolute() {
            return Err(Error::invalid(
                "Give the whole path to the catalog file, or a web address that starts with https://.",
            ));
        }
        Ok(Location::Local(path))
    }

    /// What `reference`, written in the file at `self`, points at. A web
    /// address is itself; anything else is relative to `self`, the way a
    /// link on a web page is.
    pub fn resolve(&self, reference: &str) -> Result<Location> {
        let r = reference.trim();
        if r.is_empty() {
            return Err(Error::invalid("This entry doesn't say where its file is."));
        }
        if is_web(r) {
            return Url::parse(r)
                .map(Location::Remote)
                .map_err(|e| Error::invalid(format!("{r} isn't a valid web address ({e}).")));
        }
        match self {
            Location::Remote(base) => {
                // From the web, everything else is a link relative to the
                // catalog — and a link that leads off the web is refused, so
                // a catalog someone else hosts can't read this computer.
                if is_file_url(r) || Path::new(r).is_absolute() && !r.starts_with('/') {
                    return Err(Error::invalid("A catalog on the web can only point at web addresses, not at files on this computer."));
                }
                let url = base.join(r).map_err(|e| Error::invalid(format!("{r} isn't a valid address ({e}).")))?;
                if !matches!(url.scheme(), "http" | "https") {
                    return Err(Error::invalid("A catalog on the web can only point at web addresses, not at files on this computer."));
                }
                Ok(Location::Remote(url))
            }
            Location::Local(base) => {
                if is_file_url(r) {
                    return file_url_path(r).map(Location::Local);
                }
                if r.contains("://") {
                    return Err(Error::invalid(format!("{r} isn't a web address or a file path.")));
                }
                let path = expand_home(r);
                if path.is_absolute() {
                    return Ok(Location::Local(path));
                }
                let dir = base.parent().unwrap_or(Path::new(""));
                Ok(Location::Local(dir.join(path)))
            }
        }
    }

    pub fn display(&self) -> String {
        match self {
            Location::Remote(u) => u.to_string(),
            Location::Local(p) => p.to_string_lossy().into(),
        }
    }

    #[cfg(test)]
    pub fn is_remote(&self) -> bool {
        matches!(self, Location::Remote(_))
    }

    /// The file's bytes, refusing anything over `limit`.
    pub async fn read(&self, client: &reqwest::Client, limit: u64) -> Result<Vec<u8>> {
        let too_large = || Error::invalid(format!("{} is too large (more than {} MB).", self.display(), limit / (1024 * 1024)));
        match self {
            Location::Remote(url) => {
                let mut resp = client
                    .get(url.clone())
                    .timeout(FETCH_TIMEOUT)
                    .send()
                    .await
                    .map_err(|e| Error::msg(format!("Couldn't reach {url}: {}", short(&e))))?;
                if resp.status() == reqwest::StatusCode::NOT_FOUND {
                    return Err(Error::NotFound(format!("There's nothing at {url}.")));
                }
                if !resp.status().is_success() {
                    return Err(Error::msg(format!("{url} answered {}.", resp.status())));
                }
                if resp.content_length().is_some_and(|n| n > limit) {
                    return Err(too_large());
                }
                let mut body = Vec::new();
                while let Some(chunk) = resp.chunk().await.map_err(|e| Error::msg(format!("Couldn't read {url}: {}", short(&e))))? {
                    if (body.len() + chunk.len()) as u64 > limit {
                        return Err(too_large());
                    }
                    body.extend_from_slice(&chunk);
                }
                Ok(body)
            }
            Location::Local(path) => {
                let meta = std::fs::metadata(path).map_err(|e| match e.kind() {
                    std::io::ErrorKind::NotFound => Error::NotFound(format!("There's no file at {}.", path.display())),
                    _ => Error::msg(format!("Couldn't open {}: {e}", path.display())),
                })?;
                if !meta.is_file() {
                    return Err(Error::invalid(format!("{} isn't a file.", path.display())));
                }
                if meta.len() > limit {
                    return Err(too_large());
                }
                Ok(std::fs::read(path)?)
            }
        }
    }
}

/// A reqwest error without the chain of causes repeated in it.
fn short(e: &reqwest::Error) -> String {
    if e.is_timeout() {
        "it took too long to answer".into()
    } else if e.is_connect() {
        "couldn't connect".into()
    } else {
        e.to_string()
    }
}

// ---------------------------------------------------------------- recipes

#[derive(Debug, Clone, Copy, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "lowercase")]
pub enum RecipeKind {
    /// Whole stacks: registrations and the Lua around them, or file-level Lua.
    Flow,
    /// One gear fragment, to plug into a socket or keep as a gear set.
    Gear,
}

/// A recipe file: a piece of a flow, and the gear sets and modes it names.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct RecipeFile {
    pub format: String,
    pub format_version: u32,
    #[serde(default)]
    pub exported_at: i64,
    #[serde(default)]
    pub app_version: String,
    pub recipe: Recipe,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Recipe {
    pub name: String,
    #[serde(default)]
    pub description: Option<String>,
    #[serde(default)]
    pub author: Option<String>,
    /// The job it was written for, if it is particular to one.
    #[serde(default)]
    pub job: Option<String>,
    #[serde(default)]
    pub tags: Vec<String>,
    pub framework: FrameworkRef,
    pub kind: RecipeKind,
    /// For a flow recipe: a tree holding only the recipe's stacks.
    #[serde(default, skip_serializing_if = "Value::is_null")]
    pub tree: Value,
    /// For a gear recipe: one gear expression.
    #[serde(default, skip_serializing_if = "Value::is_null")]
    pub gear: Value,
    #[serde(default)]
    pub gearsets: Vec<GearsetInput>,
    #[serde(default)]
    pub modes: Vec<ModeInput>,
}

fn optional_text(v: Option<String>, max: usize, what: &str) -> Result<Option<String>> {
    let v = trim_optional(v);
    if v.as_deref().is_some_and(|s| s.chars().count() > max) {
        return Err(Error::invalid(format!("{what} is at most {max} characters.")));
    }
    Ok(v)
}

fn non_empty_array(v: &Value, key: &str) -> bool {
    v.get(key).and_then(Value::as_array).is_some_and(|a| !a.is_empty())
}

/// A recipe held to the rules a save is held to. A recipe is someone else's
/// data until it passes them, whichever way it arrived.
pub fn check_recipe(r: Recipe) -> Result<Recipe> {
    let name = r.name.trim();
    if name.is_empty() || name.chars().count() > MAX_NAME_LENGTH {
        return Err(Error::invalid(format!("A recipe name is 1 to {MAX_NAME_LENGTH} characters.")));
    }
    if !framework_known(&r.framework) {
        return Err(Error::invalid(format!(
            "This recipe is for {} {}, which this version of the Lab does not know.",
            r.framework.id, r.framework.version
        )));
    }
    match r.kind {
        RecipeKind::Flow if !(non_empty_array(&r.tree, "registrations") || non_empty_array(&r.tree, "code")) => {
            return Err(Error::invalid("This recipe has no blocks in it."));
        }
        RecipeKind::Gear if !r.gear.is_object() => {
            return Err(Error::invalid("This recipe has no gear in it."));
        }
        _ => {}
    }
    let mut gearsets = normalize_gearsets(&r.gearsets)?;
    for g in &mut gearsets {
        g.id = None;
    }
    Ok(Recipe {
        name: name.to_string(),
        description: optional_text(r.description, MAX_DESCRIPTION_LENGTH, "A recipe's description")?,
        author: optional_text(r.author, MAX_AUTHOR_LENGTH, "An author's name")?,
        job: normalize_job(r.job)?,
        tags: normalize_tags(&r.tags, MAX_PROJECT_TAGS, "A recipe")?,
        framework: r.framework,
        kind: r.kind,
        tree: if r.kind == RecipeKind::Flow { r.tree } else { Value::Null },
        gear: if r.kind == RecipeKind::Gear { r.gear } else { Value::Null },
        gearsets,
        modes: normalize_modes(&r.modes)?,
    })
}

fn format_of(bytes: &[u8]) -> Option<String> {
    serde_json::from_slice::<Value>(bytes).ok()?.get("format")?.as_str().map(str::to_string)
}

pub fn parse_recipe(bytes: &[u8]) -> Result<RecipeFile> {
    match format_of(bytes).as_deref() {
        Some(RECIPE_FILE_FORMAT) => {}
        Some(db::PROJECT_FILE_FORMAT) => {
            return Err(Error::invalid("This is a whole project, not a recipe. Import it from the Projects page instead."))
        }
        Some(CATALOG_FILE_FORMAT) => return Err(Error::invalid("This is a catalog, not a recipe. Add it in Settings → Catalogs.")),
        _ => return Err(Error::invalid("This is not a Gearswap Lab recipe file.")),
    }
    let file: RecipeFile =
        serde_json::from_slice(bytes).map_err(|e| Error::invalid(format!("This recipe file is damaged ({e}).")))?;
    if file.format_version > 1 {
        return Err(Error::invalid("This recipe was made by a newer version of Gearswap Lab. Update the app to use it."));
    }
    Ok(RecipeFile { recipe: check_recipe(file.recipe)?, ..file })
}

fn slug(name: &str, fallback: &str) -> String {
    let s = name
        .chars()
        .map(|c| if c.is_ascii_alphanumeric() { c.to_ascii_lowercase() } else { '-' })
        .collect::<String>()
        .split('-')
        .filter(|s| !s.is_empty())
        .collect::<Vec<_>>()
        .join("-");
    if s.is_empty() { fallback.into() } else { s }
}

fn recipe_file(state: &AppState, recipe: Recipe) -> Result<RecipeFile> {
    Ok(RecipeFile {
        format: RECIPE_FILE_FORMAT.into(),
        format_version: 1,
        exported_at: db::now(),
        app_version: state.version.clone(),
        recipe: check_recipe(recipe)?,
    })
}

/// Saves a recipe the page built, through a save dialog.
#[tauri::command(async)]
pub fn save_recipe_file(app: AppHandle, state: State<'_, AppState>, recipe: Recipe) -> Result<Option<String>> {
    let file = recipe_file(&state, recipe)?;
    let Some(path) = app
        .dialog()
        .file()
        .add_filter("Gearswap Lab recipe", &["json"])
        .set_file_name(format!("{}.recipe.json", slug(&file.recipe.name, "recipe")))
        .set_title("Save recipe")
        .blocking_save_file()
        .and_then(|p| p.into_path().ok())
    else {
        return Ok(None);
    };
    crate::commands::write_file(&path, &serde_json::to_string_pretty(&file)?)?;
    Ok(Some(path.to_string_lossy().into()))
}

/// Reads a recipe file the user picks.
#[tauri::command(async)]
pub fn open_recipe_file(app: AppHandle) -> Result<Option<RecipeFile>> {
    let Some(path) = app
        .dialog()
        .file()
        .add_filter("Gearswap Lab recipe", &["json"])
        .set_title("Add a recipe")
        .blocking_pick_file()
        .and_then(|p| p.into_path().ok())
    else {
        return Ok(None);
    };
    let meta = std::fs::metadata(&path)?;
    if meta.len() > MAX_RECIPE_BYTES {
        return Err(Error::invalid("That file is far too large to be a recipe."));
    }
    parse_recipe(&std::fs::read(&path)?).map(Some)
}

// ---------------------------------------------------------------- catalogs

#[derive(Debug, Clone, Copy, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "lowercase")]
pub enum ItemKind {
    Recipe,
    Project,
}

/// A catalog file, as an author writes it.
#[derive(Debug, Clone, Deserialize)]
pub struct CatalogFile {
    pub format_version: u32,
    pub name: String,
    #[serde(default)]
    pub description: Option<String>,
    #[serde(default)]
    pub author: Option<String>,
    #[serde(default)]
    pub homepage: Option<String>,
    /// Read one at a time, so one entry this version can't read doesn't
    /// hide the rest.
    #[serde(default)]
    pub items: Vec<Value>,
}

#[derive(Debug, Clone, Deserialize)]
struct CatalogItemFile {
    kind: ItemKind,
    name: String,
    #[serde(default)]
    description: Option<String>,
    #[serde(default)]
    author: Option<String>,
    #[serde(default)]
    job: Option<String>,
    #[serde(default)]
    tags: Vec<String>,
    url: String,
}

pub fn parse_catalog(bytes: &[u8]) -> Result<CatalogFile> {
    match format_of(bytes).as_deref() {
        Some(CATALOG_FILE_FORMAT) => {}
        Some(RECIPE_FILE_FORMAT) => return Err(Error::invalid("This is a recipe, not a catalog. Add it from the editor's Recipes button.")),
        Some(db::PROJECT_FILE_FORMAT) => return Err(Error::invalid("This is a project file, not a catalog. Import it from the Projects page.")),
        _ => return Err(Error::invalid("This is not a Gearswap Lab catalog.")),
    }
    let file: CatalogFile =
        serde_json::from_slice(bytes).map_err(|e| Error::invalid(format!("This catalog is damaged ({e}).")))?;
    if file.format_version > 1 {
        return Err(Error::invalid("This catalog was made for a newer version of Gearswap Lab. Update the app to read it."));
    }
    if file.name.trim().is_empty() {
        return Err(Error::invalid("This catalog has no name."));
    }
    Ok(file)
}

/// A catalog as the page shows it.
#[derive(Debug, Clone, Serialize)]
pub struct Catalog {
    pub id: String,
    pub source: String,
    pub name: String,
    pub description: Option<String>,
    pub author: Option<String>,
    pub homepage: Option<String>,
    pub added_at: i64,
    pub refreshed_at: i64,
    /// The starter catalog that comes with the app.
    pub starter: bool,
    /// The user's own recipes, saved from the editor.
    pub mine: bool,
    pub items: Vec<CatalogItem>,
    /// Entries left out because this version can't read them.
    pub skipped: usize,
}

#[derive(Debug, Clone, Serialize)]
pub struct CatalogItem {
    /// The entry's place in the catalog, which is how the page asks for it.
    pub index: usize,
    pub kind: ItemKind,
    pub name: String,
    pub description: Option<String>,
    pub author: Option<String>,
    pub job: Option<String>,
    pub tags: Vec<String>,
    /// Where its file is, worked out; or why it can't be reached.
    pub location: Option<String>,
    pub problem: Option<String>,
}

struct Row {
    id: String,
    source: String,
    content: String,
    added_at: i64,
    refreshed_at: i64,
}

fn row(r: &rusqlite::Row) -> rusqlite::Result<Row> {
    Ok(Row { id: r.get(0)?, source: r.get(1)?, content: r.get(2)?, added_at: r.get(3)?, refreshed_at: r.get(4)? })
}

const ROW_COLUMNS: &str = "id, source, content, added_at, refreshed_at";

/// An entry this version can read, or nothing.
fn item_of(raw: &Value) -> Option<CatalogItemFile> {
    serde_json::from_value::<CatalogItemFile>(raw.clone()).ok().filter(|i| !i.name.trim().is_empty())
}

fn view(r: &Row) -> Result<Catalog> {
    let file = parse_catalog(r.content.as_bytes())?;
    let base = Location::parse(&r.source)?;
    let mut items = Vec::new();
    let mut skipped = 0;
    for (index, raw) in file.items.iter().enumerate() {
        let Some(item) = item_of(raw) else {
            skipped += 1;
            continue;
        };
        let (location, problem) = match base.resolve(&item.url) {
            Ok(l) => (Some(l.display()), None),
            Err(e) => (None, Some(e.to_string())),
        };
        items.push(CatalogItem {
            index,
            kind: item.kind,
            name: item.name.trim().to_string(),
            description: trim_optional(item.description),
            author: trim_optional(item.author),
            job: trim_optional(item.job).map(|j| j.to_uppercase()),
            tags: item.tags.into_iter().map(|t| t.trim().to_string()).filter(|t| !t.is_empty()).collect(),
            location,
            problem,
        });
    }
    Ok(Catalog {
        id: r.id.clone(),
        source: r.source.clone(),
        starter: r.source == STARTER_CATALOG_URL,
        mine: Path::new(&r.source).ends_with(Path::new(MY_RECIPES_DIR).join("catalog.json")),
        name: file.name.trim().to_string(),
        description: trim_optional(file.description),
        author: trim_optional(file.author),
        // Only a web page is worth offering to open.
        homepage: trim_optional(file.homepage).filter(|h| h.to_ascii_lowercase().starts_with("https://")),
        added_at: r.added_at,
        refreshed_at: r.refreshed_at,
        items,
        skipped,
    })
}

fn get_row(conn: &Connection, id: &str) -> Result<Row> {
    conn.query_row(&format!("SELECT {ROW_COLUMNS} FROM catalogs WHERE id = ?1"), [id], row)
        .optional()?
        .ok_or_else(|| Error::NotFound("That catalog has been removed.".into()))
}

pub fn list(conn: &Connection) -> Result<Vec<Catalog>> {
    let mut stmt = conn.prepare(&format!("SELECT {ROW_COLUMNS} FROM catalogs ORDER BY added_at, id"))?;
    let rows = stmt.query_map([], row)?.collect::<rusqlite::Result<Vec<_>>>()?;
    // A stored catalog that no longer reads is left out rather than breaking
    // the list; it is replaced the next time it is fetched.
    Ok(rows.iter().filter_map(|r| view(r).inspect_err(|e| log::warn!("catalog {}: {e}", r.source)).ok()).collect())
}

/// Stores a freshly fetched catalog, as a new one or over the copy kept.
pub fn store(conn: &Connection, source: &Location, content: &[u8]) -> Result<Catalog> {
    parse_catalog(content)?;
    let content = String::from_utf8(content.to_vec()).map_err(|_| Error::invalid("This catalog isn't UTF-8 text."))?;
    let source = source.display();
    let now = db::now();
    let existing: Option<String> =
        conn.query_row("SELECT id FROM catalogs WHERE source = ?1", [&source], |r| r.get(0)).optional()?;
    let id = match existing {
        Some(id) => {
            conn.execute("UPDATE catalogs SET content = ?2, refreshed_at = ?3 WHERE id = ?1", params![id, content, now])?;
            id
        }
        None => {
            let id = uuid::Uuid::new_v4().to_string();
            conn.execute(
                "INSERT INTO catalogs (id, source, content, added_at, refreshed_at) VALUES (?1, ?2, ?3, ?4, ?4)",
                params![id, source, content, now],
            )?;
            id
        }
    };
    view(&get_row(conn, &id)?)
}

// ----------------------------------------------------------------- starter

/// Where the starter catalog lives: the repository's `catalog/` folder, so a
/// refresh brings in what has been added since this version was built.
pub const STARTER_CATALOG_URL: &str =
    "https://raw.githubusercontent.com/danielkrainas/gearswaplab/main/catalog/catalog.json";

/// The starter catalog as it was when this version was built. It is stored
/// under its web address, so it can be browsed with no connection while its
/// entries are fetched from the web when used, like any other web catalog.
const STARTER_CATALOG: &str = include_str!("../../../catalog/catalog.json");

/// Set once the starter catalog has been added, so removing it is final.
const STARTER_ADDED: &str = "starter_catalog_added";

/// Adds the starter catalog the first time the app runs, and never again:
/// someone who removed it meant to.
pub fn add_starter_once(conn: &Connection) -> Result<()> {
    if db::get_setting(conn, STARTER_ADDED)?.is_some() {
        return Ok(());
    }
    add_starter(conn)?;
    db::set_setting(conn, STARTER_ADDED, Some("1"))
}

/// Adds the starter catalog, or puts back the copy this version came with.
fn add_starter(conn: &Connection) -> Result<Catalog> {
    store(conn, &Location::parse(STARTER_CATALOG_URL)?, STARTER_CATALOG.as_bytes())
}

// -------------------------------------------------------------- my recipes

/// The folder in the data folder that holds recipes saved from the editor,
/// with a catalog listing them, so they show in the recipe picker like any
/// other catalog's and can be shared as one folder.
pub const MY_RECIPES_DIR: &str = "my-recipes";

/// Writes a recipe into the my-recipes folder, lists it in that folder's
/// catalog, and stores the catalog (adding it the first time).
pub fn add_to_my_recipes(conn: &Connection, data_dir: &Path, file: &RecipeFile) -> Result<Catalog> {
    let dir = data_dir.join(MY_RECIPES_DIR);
    std::fs::create_dir_all(&dir)?;
    let catalog_path = dir.join("catalog.json");

    let mut catalog: Value = match std::fs::read(&catalog_path) {
        Ok(bytes) if parse_catalog(&bytes).is_ok() => serde_json::from_slice(&bytes)?,
        _ => serde_json::json!({
            "format": CATALOG_FILE_FORMAT,
            "format_version": 1,
            "name": "My recipes",
            "description": "Recipes you saved in Gearswap Lab.",
            "items": [],
        }),
    };

    let base = slug(&file.recipe.name, "recipe");
    let mut name = format!("{base}.recipe.json");
    for n in 2.. {
        if !dir.join(&name).exists() {
            break;
        }
        name = format!("{base}-{n}.recipe.json");
    }
    crate::commands::write_file(&dir.join(&name), &serde_json::to_string_pretty(file)?)?;

    let r = &file.recipe;
    let item = serde_json::json!({
        "kind": "recipe",
        "name": r.name,
        "description": r.description,
        "author": r.author,
        "job": r.job,
        "tags": r.tags,
        "url": name,
    });
    match catalog.get_mut("items").and_then(Value::as_array_mut) {
        Some(items) => items.push(item),
        None => catalog["items"] = Value::Array(vec![item]),
    }
    let content = serde_json::to_string_pretty(&catalog)?;
    crate::commands::write_file(&catalog_path, &content)?;
    store(conn, &Location::Local(catalog_path), content.as_bytes())
}

/// Saves a recipe to the user's own catalog, for the recipe picker.
#[tauri::command(async)]
pub fn save_my_recipe(state: State<'_, AppState>, recipe: Recipe) -> Result<Catalog> {
    let file = recipe_file(&state, recipe)?;
    state.db(|c| add_to_my_recipes(c, &state.data_dir, &file))
}

pub fn remove(conn: &Connection, id: &str) -> Result<()> {
    if conn.execute("DELETE FROM catalogs WHERE id = ?1", [id])? == 0 {
        return Err(Error::NotFound("That catalog has been removed.".into()));
    }
    Ok(())
}

/// Where entry `index` of a stored catalog points, and what it says it is.
fn locate(conn: &Connection, id: &str, index: usize) -> Result<(ItemKind, Location)> {
    let r = get_row(conn, id)?;
    let file = parse_catalog(r.content.as_bytes())?;
    let item = file
        .items
        .get(index)
        .and_then(item_of)
        .ok_or_else(|| Error::NotFound("That entry is no longer in the catalog. Refresh it and try again.".into()))?;
    Ok((item.kind, Location::parse(&r.source)?.resolve(&item.url)?))
}

#[tauri::command(async)]
pub fn list_catalogs(state: State<'_, AppState>) -> Result<Vec<Catalog>> {
    state.db(|c| list(c))
}

/// Adds the catalog at `source`, or one the user picks when there is none.
/// Adding one that is already there fetches it again.
#[tauri::command]
pub async fn add_catalog(app: AppHandle, state: State<'_, AppState>, source: Option<String>) -> Result<Option<Catalog>> {
    let location = match source {
        Some(s) => Location::parse(&s)?,
        None => {
            let picked = tauri::async_runtime::spawn_blocking(move || {
                app.dialog()
                    .file()
                    .add_filter("Gearswap Lab catalog", &["json"])
                    .set_title("Add a catalog")
                    .blocking_pick_file()
                    .and_then(|p| p.into_path().ok())
            })
            .await
            .map_err(|e| Error::msg(e.to_string()))?;
            match picked {
                Some(p) => Location::Local(p),
                None => return Ok(None),
            }
        }
    };
    let bytes = location.read(&state.client, MAX_CATALOG_BYTES).await?;
    state.db(|c| store(c, &location, &bytes)).map(Some)
}

#[tauri::command]
pub async fn refresh_catalog(state: State<'_, AppState>, id: String) -> Result<Catalog> {
    let source = state.db(|c| get_row(c, &id))?.source;
    let location = Location::parse(&source)?;
    let bytes = location.read(&state.client, MAX_CATALOG_BYTES).await?;
    state.db(|c| store(c, &location, &bytes))
}

#[tauri::command(async)]
pub fn remove_catalog(state: State<'_, AppState>, id: String) -> Result<()> {
    state.db(|c| remove(c, &id))
}

/// Puts the starter catalog back after it was removed.
#[tauri::command]
pub fn add_starter_catalog(state: State<'_, AppState>) -> Result<Catalog> {
    state.db(|c| add_starter(c))
}

/// Fetches a recipe from a catalog, for the page to add to a project.
#[tauri::command]
pub async fn catalog_recipe(state: State<'_, AppState>, id: String, index: usize) -> Result<RecipeFile> {
    let (kind, location) = state.db(|c| locate(c, &id, index))?;
    if kind != ItemKind::Recipe {
        return Err(Error::invalid("That entry is a project template, not a recipe."));
    }
    let bytes = location.read(&state.client, MAX_RECIPE_BYTES).await?;
    parse_recipe(&bytes)
}

/// Fetches a project template from a catalog and makes a project of it.
#[tauri::command]
pub async fn catalog_project(state: State<'_, AppState>, id: String, index: usize) -> Result<Project> {
    let (kind, location) = state.db(|c| locate(c, &id, index))?;
    if kind != ItemKind::Project {
        return Err(Error::invalid("That entry is a recipe, not a project template."));
    }
    let bytes = location.read(&state.client, MAX_PROJECT_BYTES).await?;
    if format_of(&bytes).as_deref() == Some(RECIPE_FILE_FORMAT) {
        return Err(Error::invalid("The catalog lists this as a project, but its file is a recipe."));
    }
    state.db(|c| db::import_file(c, &bytes))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn local(p: &str) -> Location {
        Location::Local(PathBuf::from(p))
    }

    #[test]
    fn web_catalogs_point_only_at_the_web() {
        let base = Location::parse("https://example.com/lab/catalog.json").unwrap();
        assert_eq!(base.resolve("recipes/cure.json").unwrap().display(), "https://example.com/lab/recipes/cure.json");
        assert_eq!(base.resolve("../x.json").unwrap().display(), "https://example.com/x.json");
        assert_eq!(base.resolve("/root.json").unwrap().display(), "https://example.com/root.json");
        assert_eq!(base.resolve("https://other.org/a.json").unwrap().display(), "https://other.org/a.json");
        assert!(base.resolve("file:///etc/passwd").is_err());
        assert!(base.resolve("ftp://example.com/a.json").is_err());
        assert!(base.resolve("javascript:alert(1)").is_err());
        assert!(base.resolve("  ").is_err());
    }

    #[test]
    fn local_catalogs_point_anywhere() {
        let dir = std::env::temp_dir();
        let base = Location::Local(dir.join("lab").join("catalog.json"));
        assert_eq!(base.resolve("recipes/cure.json").unwrap(), Location::Local(dir.join("lab").join("recipes/cure.json")));
        let abs = dir.join("elsewhere.json");
        assert_eq!(base.resolve(&abs.to_string_lossy()).unwrap(), Location::Local(abs.clone()));
        assert!(base.resolve("https://example.com/a.json").unwrap().is_remote());
        assert!(base.resolve("ftp://example.com/a.json").is_err());
        #[cfg(unix)]
        assert_eq!(base.resolve("file:///tmp/a.json").unwrap(), local("/tmp/a.json"));
    }

    #[test]
    fn sources_are_whole() {
        assert!(Location::parse("https://example.com/c.json").unwrap().is_remote());
        assert!(Location::parse("catalog.json").is_err());
        assert!(Location::parse("").is_err());
        #[cfg(unix)]
        assert_eq!(Location::parse(" /srv/c.json ").unwrap(), local("/srv/c.json"));
    }

    fn recipe(kind: RecipeKind) -> Recipe {
        Recipe {
            name: " Sublimation ".into(),
            description: None,
            author: Some(" me ".into()),
            job: Some("sch".into()),
            tags: vec![],
            framework: FrameworkRef { id: "snugswap".into(), version: "1.0.0".into() },
            kind,
            tree: serde_json::json!({ "version": 1, "registrations": [{ "id": "a", "phase": "idle", "keys": [] }] }),
            gear: serde_json::json!({ "id": "g", "kind": "empty" }),
            gearsets: vec![GearsetInput { id: Some("keep-out".into()), name: "idle".into(), description: None, tags: vec![], gear: None }],
            modes: vec![],
        }
    }

    #[test]
    fn recipes_are_checked() {
        let r = check_recipe(recipe(RecipeKind::Flow)).unwrap();
        assert_eq!(r.name, "Sublimation");
        assert_eq!(r.author.as_deref(), Some("me"));
        assert_eq!(r.job.as_deref(), Some("SCH"));
        assert!(r.gear.is_null(), "a flow recipe carries no loose gear");
        assert_eq!(r.gearsets[0].id, None, "ids from elsewhere are dropped");

        let g = check_recipe(recipe(RecipeKind::Gear)).unwrap();
        assert!(g.tree.is_null());

        let mut empty = recipe(RecipeKind::Flow);
        empty.tree = serde_json::json!({ "registrations": [] });
        assert!(check_recipe(empty).is_err());

        let mut unknown = recipe(RecipeKind::Flow);
        unknown.framework.version = "9".into();
        assert!(check_recipe(unknown).is_err());

        let file = serde_json::json!({ "format": RECIPE_FILE_FORMAT, "format_version": 1, "recipe": recipe(RecipeKind::Gear) });
        assert!(parse_recipe(file.to_string().as_bytes()).is_ok());
        assert!(parse_recipe(br#"{"format":"gearswaplab.project"}"#).unwrap_err().to_string().contains("whole project"));
        let newer = serde_json::json!({ "format": RECIPE_FILE_FORMAT, "format_version": 2, "recipe": recipe(RecipeKind::Gear) });
        assert!(parse_recipe(newer.to_string().as_bytes()).is_err());
    }

    #[test]
    fn saved_recipes_gather_in_a_catalog_of_their_own() {
        let conn = db::open_in_memory().unwrap();
        let dir = std::env::temp_dir().join(format!("gsl-my-recipes-{}", uuid::Uuid::new_v4()));
        let file = RecipeFile {
            format: RECIPE_FILE_FORMAT.into(),
            format_version: 1,
            exported_at: 0,
            app_version: "test".into(),
            recipe: check_recipe(recipe(RecipeKind::Flow)).unwrap(),
        };
        add_to_my_recipes(&conn, &dir, &file).unwrap();
        let mine = add_to_my_recipes(&conn, &dir, &file).unwrap();
        assert!(mine.mine && !mine.starter);
        assert_eq!(mine.name, "My recipes");
        assert_eq!(mine.items.len(), 2);
        assert!(mine.items.iter().all(|i| i.problem.is_none()));
        assert_eq!(list(&conn).unwrap().len(), 1, "saving again updates the same catalog");
        assert!(dir.join(MY_RECIPES_DIR).join("sublimation-2.recipe.json").exists());
        let (_, location) = locate(&conn, &mine.id, 1).unwrap();
        assert!(parse_recipe(&std::fs::read(location.display()).unwrap()).is_ok());
        std::fs::remove_dir_all(&dir).unwrap();
    }

    #[test]
    fn the_starter_catalog_is_added_once() {
        let conn = db::open_in_memory().unwrap();
        add_starter_once(&conn).unwrap();
        let all = list(&conn).unwrap();
        assert_eq!(all.len(), 1);
        let starter = &all[0];
        assert!(starter.starter);
        assert_eq!(starter.skipped, 0);
        // Its entries come from the web, beside the catalog.
        for item in &starter.items {
            let at = item.location.as_deref().unwrap();
            assert!(at.starts_with("https://raw.githubusercontent.com/danielkrainas/gearswaplab/main/catalog/"), "{at}");
        }

        // Once removed, it stays removed, until asked for again.
        remove(&conn, &starter.id).unwrap();
        add_starter_once(&conn).unwrap();
        assert!(list(&conn).unwrap().is_empty());
        assert!(add_starter(&conn).unwrap().starter);
    }

    /// The starter catalog in the repository's catalog/ folder opens the way
    /// a user's copy would: every entry resolves, and every file it points at
    /// is a recipe or project this version reads.
    #[test]
    fn the_starter_catalog_opens() {
        let path = Path::new(env!("CARGO_MANIFEST_DIR")).join("../../catalog/catalog.json");
        let conn = db::open_in_memory().unwrap();
        let mut projects = db::open_in_memory().unwrap();
        let catalog = store(&conn, &Location::Local(path.clone()), &std::fs::read(&path).unwrap()).unwrap();
        assert_eq!(catalog.skipped, 0);
        assert!(!catalog.items.is_empty());
        for item in &catalog.items {
            assert_eq!(item.problem, None, "{}", item.name);
            let Location::Local(file) = locate(&conn, &catalog.id, item.index).unwrap().1 else {
                panic!("{} is not a file", item.name)
            };
            let bytes = std::fs::read(&file).unwrap_or_else(|e| panic!("{}: {e}", file.display()));
            match item.kind {
                ItemKind::Recipe => {
                    parse_recipe(&bytes).unwrap_or_else(|e| panic!("{}: {e}", item.name));
                }
                ItemKind::Project => {
                    db::import_file(&mut projects, &bytes).unwrap_or_else(|e| panic!("{}: {e}", item.name));
                }
            }
        }
    }

    #[test]
    fn catalogs_are_stored_and_read() {
        let conn = db::open_in_memory().unwrap();
        let source = Location::parse("https://example.com/c.json").unwrap();
        let content = serde_json::json!({
            "format": CATALOG_FILE_FORMAT,
            "format_version": 1,
            "name": "Snug's kitchen",
            "homepage": "javascript:alert(1)",
            "items": [
                { "kind": "recipe", "name": "Sublimation", "url": "recipes/sub.json", "job": "sch" },
                { "kind": "project", "name": "WHM", "url": "file:///etc/passwd" },
                { "kind": "spaceship", "name": "?", "url": "x" },
            ]
        })
        .to_string();
        let c = store(&conn, &source, content.as_bytes()).unwrap();
        assert_eq!(c.name, "Snug's kitchen");
        assert_eq!(c.homepage, None);
        assert_eq!(c.skipped, 1);
        assert_eq!(c.items.len(), 2);
        assert_eq!(c.items[0].location.as_deref(), Some("https://example.com/recipes/sub.json"));
        assert_eq!(c.items[0].job.as_deref(), Some("SCH"));
        assert!(c.items[1].problem.is_some());

        assert_eq!(locate(&conn, &c.id, 0).unwrap().1.display(), "https://example.com/recipes/sub.json");
        assert!(locate(&conn, &c.id, 1).is_err());
        assert!(locate(&conn, &c.id, 9).is_err());

        // The same address again is a refresh, not a second catalog.
        let again = store(&conn, &source, content.as_bytes()).unwrap();
        assert_eq!(again.id, c.id);
        assert_eq!(list(&conn).unwrap().len(), 1);

        assert!(store(&conn, &source, br#"{"format":"gearswaplab.recipe"}"#).is_err());
        remove(&conn, &c.id).unwrap();
        assert!(list(&conn).unwrap().is_empty());
    }
}
