//! Local storage: one SQLite file in the app's data folder.
//!
//! The web service kept projects, modes and gear sets as separate resources
//! and wrote them one request at a time. Here they live in one file on one
//! machine, so a save is a single transaction: the project, its modes, its gear
//! sets and the version that records the save land together or not at all.
//!
//! Trees and gear are stored as JSON text. Their shape belongs to the editor
//! and the framework target, not to this layer, exactly as it did on the
//! server.

use std::path::Path;
use std::time::{SystemTime, UNIX_EPOCH};

use rusqlite::{params, Connection, OptionalExtension, Row, Transaction};
use serde_json::Value;

use crate::error::{Error, Result};
use crate::model::*;

pub fn now() -> i64 {
    SystemTime::now().duration_since(UNIX_EPOCH).map(|d| d.as_millis() as i64).unwrap_or(0)
}

pub fn new_id() -> String {
    uuid::Uuid::new_v4().to_string()
}

/// Each entry moves the schema one step; `user_version` records how far a
/// database has come. Never edit a step that has shipped: add another.
const MIGRATIONS: &[&str] = &[r#"
CREATE TABLE projects (
    id               TEXT PRIMARY KEY,
    name             TEXT NOT NULL,
    description      TEXT,
    job              TEXT,
    tags             TEXT NOT NULL DEFAULT '[]',
    framework_id     TEXT NOT NULL,
    framework_ver    TEXT NOT NULL,
    lua_file_name    TEXT,
    version          INTEGER NOT NULL DEFAULT 1,
    tree             TEXT NOT NULL DEFAULT '{}',
    duplicated_from  TEXT,
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL,
    last_exported_at INTEGER,
    last_export_path TEXT
);

CREATE TABLE project_versions (
    project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    version    INTEGER NOT NULL,
    reason     TEXT,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (project_id, version)
);

CREATE TABLE modes (
    id               TEXT PRIMARY KEY,
    project_id       TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    position         INTEGER NOT NULL,
    name             TEXT NOT NULL,
    description      TEXT,
    kind             TEXT NOT NULL,
    vals             TEXT NOT NULL DEFAULT '[]',
    initial_value    TEXT,
    shortcut         TEXT,
    gearset_mappings TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX modes_project ON modes(project_id, position);

CREATE TABLE gearsets (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    position    INTEGER NOT NULL,
    name        TEXT NOT NULL,
    description TEXT,
    tags        TEXT NOT NULL DEFAULT '[]',
    gear        TEXT NOT NULL DEFAULT '{}',
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);
CREATE INDEX gearsets_project ON gearsets(project_id, position);

CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
"#,
// Every version keeps a copy of the whole project as it was saved, so any of
// them can be put back: an agent that rewrites a flow, or a person who wishes
// they had not, is one restore away from where they were. Versions saved
// before this have no copy and say so.
r#"
ALTER TABLE project_versions ADD COLUMN snapshot TEXT;
"#,
// Catalogs the user added: where each is, and the copy last fetched, so they
// can be browsed without a connection.
r#"
CREATE TABLE catalogs (
    id           TEXT PRIMARY KEY,
    source       TEXT NOT NULL UNIQUE,
    content      TEXT NOT NULL,
    added_at     INTEGER NOT NULL,
    refreshed_at INTEGER NOT NULL
);
"#];

pub fn open(path: &Path) -> Result<Connection> {
    if let Some(dir) = path.parent() {
        std::fs::create_dir_all(dir)?;
    }
    let conn = Connection::open(path)?;
    prepare(conn)
}

#[cfg(test)]
pub fn open_in_memory() -> Result<Connection> {
    prepare(Connection::open_in_memory()?)
}

fn prepare(mut conn: Connection) -> Result<Connection> {
    conn.pragma_update(None, "foreign_keys", "ON")?;
    conn.pragma_update(None, "journal_mode", "WAL")?;
    conn.busy_timeout(std::time::Duration::from_secs(5))?;
    migrate(&mut conn)?;
    Ok(conn)
}

fn migrate(conn: &mut Connection) -> Result<()> {
    let current: usize = conn.pragma_query_value(None, "user_version", |r| r.get::<_, i64>(0))? as usize;
    if current > MIGRATIONS.len() {
        return Err(Error::msg(
            "This data was written by a newer version of Gearswap Lab. Update the app to open it.",
        ));
    }
    for (i, step) in MIGRATIONS.iter().enumerate().skip(current) {
        let tx = conn.transaction()?;
        tx.execute_batch(step)?;
        tx.pragma_update(None, "user_version", (i + 1) as i64)?;
        tx.commit()?;
    }
    Ok(())
}

fn json_list(s: String) -> Vec<String> {
    serde_json::from_str(&s).unwrap_or_default()
}

fn to_json<T: serde::Serialize>(v: &T) -> String {
    serde_json::to_string(v).unwrap_or_else(|_| "null".into())
}

// ---------------------------------------------------------------- projects

const PROJECT_COLUMNS: &str = "p.id, p.name, p.description, p.job, p.tags, p.framework_id, p.framework_ver, \
     p.lua_file_name, p.version, p.duplicated_from, p.created_at, p.updated_at, p.last_exported_at, \
     p.last_export_path, \
     (SELECT COUNT(*) FROM modes m WHERE m.project_id = p.id), \
     (SELECT COUNT(*) FROM gearsets g WHERE g.project_id = p.id)";

fn project_row(r: &Row) -> rusqlite::Result<Project> {
    Ok(Project {
        id: r.get(0)?,
        name: r.get(1)?,
        description: r.get(2)?,
        job: r.get(3)?,
        tags: json_list(r.get(4)?),
        framework: FrameworkRef { id: r.get(5)?, version: r.get(6)? },
        lua_file_name: r.get(7)?,
        version: r.get(8)?,
        duplicated_from: r.get(9)?,
        created_at: r.get(10)?,
        updated_at: r.get(11)?,
        last_exported_at: r.get(12)?,
        last_export_path: r.get(13)?,
        mode_count: r.get(14)?,
        gearset_count: r.get(15)?,
        tree: None,
    })
}

/// Every project, most recently updated first, without trees. A local list is
/// small enough that searching and filtering belong to the UI.
pub fn list_projects(conn: &Connection) -> Result<Vec<Project>> {
    let mut stmt = conn.prepare(&format!("SELECT {PROJECT_COLUMNS} FROM projects p ORDER BY p.updated_at DESC, p.id"))?;
    let rows = stmt.query_map([], project_row)?.collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(rows)
}

pub fn get_project(conn: &Connection, id: &str) -> Result<Project> {
    let mut p = conn
        .query_row(&format!("SELECT {PROJECT_COLUMNS} FROM projects p WHERE p.id = ?1"), [id], project_row)
        .optional()?
        .ok_or_else(|| Error::NotFound("That project no longer exists.".into()))?;
    let tree: String = conn.query_row("SELECT tree FROM projects WHERE id = ?1", [id], |r| r.get(0))?;
    p.tree = Some(serde_json::from_str(&tree).unwrap_or(Value::Object(Default::default())));
    Ok(p)
}

pub fn get_document(conn: &Connection, id: &str) -> Result<ProjectDocument> {
    Ok(ProjectDocument { project: get_project(conn, id)?, modes: project_modes(conn, id)?, gearsets: project_gearsets(conn, id)? })
}

pub fn create_project(conn: &mut Connection, input: NewProject) -> Result<Project> {
    let name = normalize_name(&input.name)?;
    if !framework_known(&input.framework) {
        return Err(Error::invalid(format!(
            "Gearswap Lab cannot generate for {} {}.",
            input.framework.id, input.framework.version
        )));
    }
    let tags = normalize_tags(&input.tags, MAX_PROJECT_TAGS, "A project")?;
    let job = normalize_job(input.job)?;
    let description = trim_optional(input.description);
    let tree = serde_json::json!({ "version": 1, "registrations": [] });

    let tx = conn.transaction()?;
    let id = insert_project(&tx, &name, description.as_deref(), job.as_deref(), &tags, &input.framework, None, &tree, None)?;
    record_snapshot(&tx, &id)?;
    tx.commit()?;
    get_project(conn, &id)
}

#[allow(clippy::too_many_arguments)]
fn insert_project(
    tx: &Transaction,
    name: &str,
    description: Option<&str>,
    job: Option<&str>,
    tags: &[String],
    framework: &FrameworkRef,
    lua_file_name: Option<&str>,
    tree: &Value,
    duplicated_from: Option<&str>,
) -> Result<String> {
    let id = new_id();
    let ts = now();
    tx.execute(
        "INSERT INTO projects (id, name, description, job, tags, framework_id, framework_ver, lua_file_name, \
         version, tree, duplicated_from, created_at, updated_at) \
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, 1, ?9, ?10, ?11, ?11)",
        params![id, name, description, job, to_json(&tags), framework.id, framework.version, lua_file_name, to_json(tree), duplicated_from, ts],
    )?;
    tx.execute("INSERT INTO project_versions (project_id, version, reason, created_at) VALUES (?1, 1, NULL, ?2)", params![id, ts])?;
    Ok(id)
}

/// Writes everything the editor holds and moves the project to its next
/// version, as one transaction.
pub fn save_project(conn: &mut Connection, id: &str, input: SaveProject) -> Result<ProjectDocument> {
    let name = normalize_name(&input.name)?;
    let description = trim_optional(input.description);
    let job = normalize_job(input.job)?;
    let tags = normalize_tags(&input.tags, MAX_PROJECT_TAGS, "A project")?;
    let lua_file_name = normalize_file_name(input.lua_file_name)?;
    let reason = normalize_reason(input.reason)?;
    let modes = normalize_modes(&input.modes)?;
    let gearsets = normalize_gearsets(&input.gearsets)?;
    if !input.tree.is_object() {
        return Err(Error::invalid("The flow is not a document the Lab can store."));
    }
    if let Some(framework) = &input.framework {
        if !framework_known(framework) {
            return Err(Error::invalid(format!(
                "Gearswap Lab can't write Lua for {} {}.",
                framework.id, framework.version
            )));
        }
    }

    let tx = conn.transaction()?;
    let current: i64 = tx
        .query_row("SELECT version FROM projects WHERE id = ?1", [id], |r| r.get(0))
        .optional()?
        .ok_or_else(|| Error::NotFound("That project no longer exists.".into()))?;
    if current != input.base_version {
        return Err(Error::Conflict(format!(
            "This project was saved elsewhere since you opened it (it is now at version {current}). Reload it to see the newer copy."
        )));
    }
    let version = current + 1;
    let ts = now();

    tx.execute(
        "UPDATE projects SET name = ?2, description = ?3, job = ?4, tags = ?5, lua_file_name = ?6, tree = ?7, \
         version = ?8, updated_at = ?9 WHERE id = ?1",
        params![id, name, description, job, to_json(&tags), lua_file_name, to_json(&input.tree), version, ts],
    )?;
    if let Some(framework) = &input.framework {
        tx.execute(
            "UPDATE projects SET framework_id = ?2, framework_ver = ?3 WHERE id = ?1",
            params![id, framework.id, framework.version],
        )?;
    }
    tx.execute(
        "INSERT INTO project_versions (project_id, version, reason, created_at) VALUES (?1, ?2, ?3, ?4)",
        params![id, version, reason, ts],
    )?;
    write_modes(&tx, id, &modes)?;
    write_gearsets(&tx, id, &gearsets, ts)?;
    record_snapshot(&tx, id)?;
    tx.commit()?;

    get_document(conn, id)
}

/// Puts a project back the way it was at `version`, as a new version: nothing
/// in between is lost, so a restore can itself be undone.
/// Puts a note on a version after it was saved: saving doesn't stop to ask,
/// so the note comes afterwards when there is one. An empty note clears it.
pub fn set_version_note(conn: &Connection, id: &str, version: i64, reason: Option<String>) -> Result<()> {
    let reason = normalize_reason(reason)?;
    let changed = conn.execute(
        "UPDATE project_versions SET reason = ?3 WHERE project_id = ?1 AND version = ?2",
        params![id, version, reason],
    )?;
    if changed == 0 {
        return Err(Error::NotFound("That version is no longer there.".into()));
    }
    Ok(())
}

pub fn restore_version(conn: &mut Connection, id: &str, version: i64, reason: Option<String>) -> Result<ProjectDocument> {
    let current = get_project(conn, id)?.version;
    if version == current {
        return Err(Error::invalid(format!("Version {version} is the current version already.")));
    }
    let snapshot: Option<Option<String>> = conn
        .query_row("SELECT snapshot FROM project_versions WHERE project_id = ?1 AND version = ?2", params![id, version], |r| r.get(0))
        .optional()?;
    let body: ProjectFileBody = match snapshot {
        None => return Err(Error::NotFound(format!("This project has no version {version}."))),
        Some(None) => {
            return Err(Error::invalid(format!(
                "Version {version} was saved before Gearswap Lab kept a copy of each version, so it can't be put back."
            )))
        }
        Some(Some(text)) => serde_json::from_str(&text)?,
    };
    save_project(
        conn,
        id,
        SaveProject {
            base_version: current,
            name: body.name,
            description: body.description,
            job: body.job,
            tags: body.tags,
            lua_file_name: body.lua_file_name,
            tree: body.tree,
            modes: body.modes,
            gearsets: body.gearsets,
            reason: Some(reason.unwrap_or_else(|| format!("Restored version {version}"))),
            framework: Some(body.framework),
        },
    )
}

/// The project as it stands, kept beside the version that made it so.
fn record_snapshot(conn: &Connection, id: &str) -> Result<()> {
    let doc = get_document(conn, id)?;
    let body = body_of(&doc, true);
    conn.execute(
        "UPDATE project_versions SET snapshot = ?3 WHERE project_id = ?1 AND version = ?2",
        params![id, doc.project.version, to_json(&body)],
    )?;
    Ok(())
}

/// What a project is, apart from its identity and bookkeeping: what a project
/// file carries and what a version keeps.
fn body_of(doc: &ProjectDocument, keep_gearset_ids: bool) -> ProjectFileBody {
    let p = &doc.project;
    ProjectFileBody {
        name: p.name.clone(),
        description: p.description.clone(),
        job: p.job.clone(),
        tags: p.tags.clone(),
        framework: p.framework.clone(),
        lua_file_name: p.lua_file_name.clone(),
        tree: p.tree.clone().unwrap_or(Value::Null),
        modes: modes_as_input(&doc.modes),
        gearsets: gearsets_as_input(&doc.gearsets, keep_gearset_ids),
    }
}

pub fn delete_project(conn: &Connection, id: &str) -> Result<()> {
    let n = conn.execute("DELETE FROM projects WHERE id = ?1", [id])?;
    if n == 0 {
        return Err(Error::NotFound("That project no longer exists.".into()));
    }
    Ok(())
}

/// A deep copy — tree, modes, gear sets — as a new project at version one.
pub fn duplicate_project(conn: &mut Connection, id: &str, name: Option<String>) -> Result<Project> {
    let doc = get_document(conn, id)?;
    let src = doc.project;
    let name = match trim_optional(name) {
        Some(n) => normalize_name(&n)?,
        None => copy_name(&src.name),
    };
    let tx = conn.transaction()?;
    let new = insert_project(
        &tx,
        &name,
        src.description.as_deref(),
        src.job.as_deref(),
        &src.tags,
        &src.framework,
        src.lua_file_name.as_deref(),
        src.tree.as_ref().unwrap_or(&Value::Null),
        Some(&src.id),
    )?;
    write_modes(&tx, &new, &modes_as_input(&doc.modes))?;
    write_gearsets(&tx, &new, &gearsets_as_input(&doc.gearsets, false), now())?;
    record_snapshot(&tx, &new)?;
    tx.commit()?;
    get_project(conn, &new)
}

fn copy_name(name: &str) -> String {
    let suffix = " (copy)";
    let room = MAX_NAME_LENGTH - suffix.chars().count();
    let base: String = name.chars().take(room).collect();
    format!("{base}{suffix}")
}

pub fn modes_as_input(modes: &[Mode]) -> Vec<ModeInput> {
    modes
        .iter()
        .map(|m| ModeInput {
            name: m.name.clone(),
            description: m.description.clone(),
            kind: m.kind,
            values: m.values.clone(),
            initial_value: m.initial_value.clone(),
            shortcut: m.shortcut.clone(),
            gearset_mappings: m.gearset_mappings.clone(),
        })
        .collect()
}

pub fn gearsets_as_input(sets: &[Gearset], keep_ids: bool) -> Vec<GearsetInput> {
    sets.iter()
        .map(|g| GearsetInput {
            id: keep_ids.then(|| g.id.clone()),
            name: g.name.clone(),
            description: g.description.clone(),
            tags: g.tags.clone(),
            gear: Some(g.gear.clone()),
        })
        .collect()
}

/// Records where the Lua was last written, so the project can offer to write
/// it there again.
pub fn mark_exported(conn: &Connection, id: &str, path: &str) -> Result<()> {
    conn.execute(
        "UPDATE projects SET last_exported_at = ?2, last_export_path = ?3 WHERE id = ?1",
        params![id, now(), path],
    )?;
    Ok(())
}

pub fn project_versions(conn: &Connection, id: &str) -> Result<Vec<ProjectVersion>> {
    let mut stmt = conn.prepare(
        "SELECT version, reason, created_at, snapshot IS NOT NULL FROM project_versions WHERE project_id = ?1 ORDER BY version DESC",
    )?;
    let rows = stmt
        .query_map([id], |r| {
            Ok(ProjectVersion { version: r.get(0)?, reason: r.get(1)?, created_at: r.get(2)?, restorable: r.get(3)? })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(rows)
}

// ---------------------------------------------------------------- modes

pub fn project_modes(conn: &Connection, project_id: &str) -> Result<Vec<Mode>> {
    let mut stmt = conn.prepare(
        "SELECT id, name, description, kind, vals, initial_value, shortcut, gearset_mappings \
         FROM modes WHERE project_id = ?1 ORDER BY position",
    )?;
    let rows = stmt
        .query_map([project_id], |r| {
            Ok(Mode {
                id: r.get(0)?,
                name: r.get(1)?,
                description: r.get(2)?,
                kind: ModeKind::parse(&r.get::<_, String>(3)?),
                values: json_list(r.get(4)?),
                initial_value: r.get(5)?,
                shortcut: r.get(6)?,
                gearset_mappings: serde_json::from_str(&r.get::<_, String>(7)?).unwrap_or_default(),
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(rows)
}

/// The list sent becomes the list stored, in its order.
fn write_modes(tx: &Transaction, project_id: &str, modes: &[ModeInput]) -> Result<()> {
    tx.execute("DELETE FROM modes WHERE project_id = ?1", [project_id])?;
    let mut stmt = tx.prepare(
        "INSERT INTO modes (id, project_id, position, name, description, kind, vals, initial_value, shortcut, gearset_mappings) \
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10)",
    )?;
    for (i, m) in modes.iter().enumerate() {
        stmt.execute(params![
            new_id(),
            project_id,
            i as i64,
            m.name,
            m.description,
            m.kind.as_str(),
            to_json(&m.values),
            m.initial_value,
            m.shortcut,
            to_json(&m.gearset_mappings)
        ])?;
    }
    Ok(())
}

// ---------------------------------------------------------------- gear sets

pub fn project_gearsets(conn: &Connection, project_id: &str) -> Result<Vec<Gearset>> {
    let mut stmt = conn.prepare(
        "SELECT id, name, description, tags, gear, created_at, updated_at \
         FROM gearsets WHERE project_id = ?1 ORDER BY position",
    )?;
    let rows = stmt
        .query_map([project_id], |r| {
            Ok(Gearset {
                id: r.get(0)?,
                name: r.get(1)?,
                description: r.get(2)?,
                tags: json_list(r.get(3)?),
                gear: serde_json::from_str(&r.get::<_, String>(4)?).unwrap_or(Value::Object(Default::default())),
                created_at: r.get(5)?,
                updated_at: r.get(6)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(rows)
}

/// Makes `sets` the project's whole list. A set sent with the id of one this
/// project already has is that set, rewritten; anything else is new; and a
/// set the list no longer mentions is deleted.
fn write_gearsets(tx: &Transaction, project_id: &str, sets: &[GearsetInput], ts: i64) -> Result<()> {
    let existing: Vec<(String, String, i64)> = {
        let mut stmt = tx.prepare("SELECT id, gear, created_at FROM gearsets WHERE project_id = ?1")?;
        let rows = stmt
            .query_map([project_id], |r| Ok((r.get(0)?, r.get(1)?, r.get(2)?)))?
            .collect::<rusqlite::Result<Vec<_>>>()?;
        rows
    };
    tx.execute("DELETE FROM gearsets WHERE project_id = ?1", [project_id])?;

    let mut stmt = tx.prepare(
        "INSERT INTO gearsets (id, project_id, position, name, description, tags, gear, created_at, updated_at) \
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9)",
    )?;
    for (i, g) in sets.iter().enumerate() {
        let gear = to_json(g.gear.as_ref().unwrap_or(&Value::Null));
        let prior = g.id.as_ref().and_then(|id| existing.iter().find(|(e, _, _)| e == id));
        let (id, created) = match prior {
            Some((id, _, created)) => (id.clone(), *created),
            None => (new_id(), ts),
        };
        stmt.execute(params![id, project_id, i as i64, g.name, g.description, to_json(&g.tags), gear, created, ts])?;
    }
    Ok(())
}

// ---------------------------------------------------------------- import

/// A project as one file, for moving between machines or handing to someone.
#[derive(Debug, serde::Serialize, serde::Deserialize)]
pub struct ProjectFile {
    pub format: String,
    pub format_version: u32,
    pub exported_at: i64,
    pub app_version: String,
    pub project: ProjectFileBody,
}

#[derive(Debug, serde::Serialize, serde::Deserialize)]
pub struct ProjectFileBody {
    pub name: String,
    #[serde(default)]
    pub description: Option<String>,
    #[serde(default)]
    pub job: Option<String>,
    #[serde(default)]
    pub tags: Vec<String>,
    pub framework: FrameworkRef,
    #[serde(default)]
    pub lua_file_name: Option<String>,
    #[serde(default)]
    pub tree: Value,
    #[serde(default)]
    pub modes: Vec<ModeInput>,
    #[serde(default)]
    pub gearsets: Vec<GearsetInput>,
}

pub const PROJECT_FILE_FORMAT: &str = "gearswaplab.project";

pub fn export_file(conn: &Connection, id: &str, app_version: &str) -> Result<ProjectFile> {
    let doc = get_document(conn, id)?;
    Ok(ProjectFile {
        format: PROJECT_FILE_FORMAT.into(),
        format_version: 1,
        exported_at: now(),
        app_version: app_version.into(),
        project: body_of(&doc, false),
    })
}

/// Reads a project file in as a new project. Everything in it goes through the
/// same rules a save does: a file is someone else's data until it passes them.
pub fn import_file(conn: &mut Connection, bytes: &[u8]) -> Result<Project> {
    let file: ProjectFile = serde_json::from_slice(bytes)
        .map_err(|e| Error::invalid(format!("This is not a Gearswap Lab project file ({e}).")))?;
    if file.format != PROJECT_FILE_FORMAT {
        return Err(Error::invalid("This is not a Gearswap Lab project file."));
    }
    if file.format_version > 1 {
        return Err(Error::invalid("This project file was made by a newer version of Gearswap Lab. Update the app to open it."));
    }
    let p = file.project;
    let name = normalize_name(&p.name)?;
    if !framework_known(&p.framework) {
        return Err(Error::invalid(format!(
            "This project generates for {} {}, which this version of the Lab does not know.",
            p.framework.id, p.framework.version
        )));
    }
    let tags = normalize_tags(&p.tags, MAX_PROJECT_TAGS, "A project")?;
    let job = normalize_job(p.job)?;
    let file_name = normalize_file_name(p.lua_file_name)?;
    let modes = normalize_modes(&p.modes)?;
    let mut gearsets = normalize_gearsets(&p.gearsets)?;
    for g in &mut gearsets {
        g.id = None;
    }
    let tree = if p.tree.is_object() { p.tree } else { serde_json::json!({ "version": 1, "registrations": [] }) };

    let tx = conn.transaction()?;
    let id = insert_project(&tx, &name, trim_optional(p.description).as_deref(), job.as_deref(), &tags, &p.framework, file_name.as_deref(), &tree, None)?;
    write_modes(&tx, &id, &modes)?;
    write_gearsets(&tx, &id, &gearsets, now())?;
    record_snapshot(&tx, &id)?;
    tx.commit()?;
    get_project(conn, &id)
}

// ---------------------------------------------------------------- settings

pub fn get_setting(conn: &Connection, key: &str) -> Result<Option<String>> {
    Ok(conn.query_row("SELECT value FROM settings WHERE key = ?1", [key], |r| r.get(0)).optional()?)
}

pub fn set_setting(conn: &Connection, key: &str, value: Option<&str>) -> Result<()> {
    match value {
        Some(v) => conn.execute(
            "INSERT INTO settings (key, value) VALUES (?1, ?2) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
            params![key, v],
        )?,
        None => conn.execute("DELETE FROM settings WHERE key = ?1", [key])?,
    };
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::collections::BTreeMap;

    fn snug() -> FrameworkRef {
        FrameworkRef { id: "snugswap".into(), version: "1.0.0".into() }
    }

    fn new_project(conn: &mut Connection, name: &str) -> Project {
        create_project(
            conn,
            NewProject { name: name.into(), description: None, job: Some("whm".into()), tags: vec!["cure".into()], framework: snug() },
        )
        .unwrap()
    }

    fn save_input(base: i64) -> SaveProject {
        SaveProject {
            base_version: base,
            name: "WHM Endgame".into(),
            description: Some(" Cure first ".into()),
            job: Some("WHM".into()),
            tags: vec!["cure".into(), "endgame".into()],
            lua_file_name: Some("Snug_WHM".into()),
            tree: serde_json::json!({"version": 1, "registrations": [{"id": "r1"}]}),
            modes: vec![ModeInput {
                name: "IdleMode".into(),
                description: None,
                kind: ModeKind::Cycle,
                values: vec!["Normal".into(), "DT".into()],
                initial_value: Some("Normal".into()),
                shortcut: Some("^f1".into()),
                gearset_mappings: BTreeMap::new(),
            }],
            gearsets: vec![GearsetInput {
                id: None,
                name: "cure".into(),
                description: None,
                tags: vec![],
                gear: Some(serde_json::json!({"kind": "gearset", "slots": {"head": {"name": "Ebers Cap"}}})),
            }],
            reason: Some("first pass".into()),
            framework: None,
        }
    }

    #[test]
    fn creates_and_lists() {
        let mut c = open_in_memory().unwrap();
        let p = new_project(&mut c, " WHM ");
        assert_eq!(p.name, "WHM");
        assert_eq!(p.job.as_deref(), Some("WHM"));
        assert_eq!(p.version, 1);
        assert_eq!(list_projects(&c).unwrap().len(), 1);
        assert_eq!(project_versions(&c, &p.id).unwrap().len(), 1);
        assert!(create_project(&mut c, NewProject { name: "x".into(), description: None, job: None, tags: vec![], framework: FrameworkRef { id: "nope".into(), version: "1".into() } }).is_err());
    }

    #[test]
    fn save_is_one_version_and_keeps_gearset_identity() {
        let mut c = open_in_memory().unwrap();
        let p = new_project(&mut c, "WHM");
        let doc = save_project(&mut c, &p.id, save_input(1)).unwrap();
        assert_eq!(doc.project.version, 2);
        assert_eq!(doc.project.lua_file_name.as_deref(), Some("Snug_WHM.lua"));
        assert_eq!(doc.project.description.as_deref(), Some("Cure first"));
        assert_eq!(doc.modes.len(), 1);
        assert_eq!(doc.gearsets.len(), 1);
        assert_eq!(doc.project.mode_count, 1);
        let set_id = doc.gearsets[0].id.clone();
        let created = doc.gearsets[0].created_at;

        let mut again = save_input(2);
        again.gearsets[0].id = Some(set_id.clone());
        again.gearsets.push(GearsetInput { id: None, name: "idle".into(), description: None, tags: vec![], gear: None });
        let doc = save_project(&mut c, &p.id, again).unwrap();
        assert_eq!(doc.project.version, 3);
        assert_eq!(doc.gearsets[0].id, set_id, "an existing set keeps its id");
        assert_eq!(doc.gearsets[0].created_at, created);
        assert_eq!(doc.gearsets[1].name, "idle");

        let history = project_versions(&c, &p.id).unwrap();
        assert_eq!(history.iter().map(|v| v.version).collect::<Vec<_>>(), vec![3, 2, 1]);
        assert_eq!(history[1].reason.as_deref(), Some("first pass"));
    }

    #[test]
    fn stale_or_invalid_saves_change_nothing() {
        let mut c = open_in_memory().unwrap();
        let p = new_project(&mut c, "WHM");
        assert!(matches!(save_project(&mut c, &p.id, save_input(7)), Err(Error::Conflict(_))));

        let mut bad = save_input(1);
        bad.gearsets.push(GearsetInput { id: None, name: "CURE".into(), description: None, tags: vec![], gear: None });
        assert!(save_project(&mut c, &p.id, bad).is_err());
        let doc = get_document(&c, &p.id).unwrap();
        assert_eq!(doc.project.version, 1);
        assert!(doc.gearsets.is_empty());
    }

    #[test]
    fn duplicate_and_file_round_trip() {
        let mut c = open_in_memory().unwrap();
        let p = new_project(&mut c, "WHM");
        save_project(&mut c, &p.id, save_input(1)).unwrap();

        let copy = duplicate_project(&mut c, &p.id, None).unwrap();
        assert_eq!(copy.name, "WHM Endgame (copy)");
        assert_eq!(copy.version, 1);
        assert_eq!(copy.duplicated_from.as_deref(), Some(p.id.as_str()));
        let copied = get_document(&c, &copy.id).unwrap();
        assert_eq!(copied.modes.len(), 1);
        assert_eq!(copied.gearsets.len(), 1);
        assert_ne!(copied.gearsets[0].id, get_document(&c, &p.id).unwrap().gearsets[0].id);

        let file = export_file(&c, &p.id, "0.1.0").unwrap();
        let bytes = serde_json::to_vec(&file).unwrap();
        let imported = import_file(&mut c, &bytes).unwrap();
        let doc = get_document(&c, &imported.id).unwrap();
        assert_eq!(doc.project.name, "WHM Endgame");
        assert_eq!(doc.project.tree.unwrap()["registrations"][0]["id"], "r1");
        assert_eq!(doc.gearsets[0].gear["slots"]["head"]["name"], "Ebers Cap");

        assert!(import_file(&mut c, b"{\"format\":\"other\"}").is_err());
        assert!(import_file(&mut c, b"not json").is_err());

        delete_project(&c, &p.id).unwrap();
        assert!(matches!(get_project(&c, &p.id), Err(Error::NotFound(_))));
        assert!(project_modes(&c, &p.id).unwrap().is_empty(), "children go with the project");
    }

    #[test]
    fn settings_round_trip() {
        let c = open_in_memory().unwrap();
        assert_eq!(get_setting(&c, "x").unwrap(), None);
        set_setting(&c, "x", Some("1")).unwrap();
        set_setting(&c, "x", Some("2")).unwrap();
        assert_eq!(get_setting(&c, "x").unwrap().as_deref(), Some("2"));
        set_setting(&c, "x", None).unwrap();
        assert_eq!(get_setting(&c, "x").unwrap(), None);
    }

    #[test]
    fn a_save_can_move_the_project_to_another_framework() {
        let mut c = open_in_memory().unwrap();
        let id = new_project(&mut c, "Fw").id;
        let mote = FrameworkRef { id: "mote".into(), version: "2".into() };
        let doc = save_project(&mut c, &id, SaveProject { framework: Some(mote.clone()), ..save_input(1) }).unwrap();
        assert_eq!(doc.project.framework.id, "mote");
        // Left out, it stays.
        let doc = save_project(&mut c, &id, save_input(2)).unwrap();
        assert_eq!(doc.project.framework.id, "mote");
        let nope = FrameworkRef { id: "nope".into(), version: "1".into() };
        assert!(save_project(&mut c, &id, SaveProject { framework: Some(nope), ..save_input(3) }).is_err());
        // Restoring version 1 brings its framework back.
        let doc = restore_version(&mut c, &id, 1, None).unwrap();
        assert_eq!(doc.project.framework.id, "snugswap");
    }

    #[test]
    fn a_saved_version_takes_a_note_afterwards() {
        let mut c = open_in_memory().unwrap();
        let p = new_project(&mut c, "WHM");
        save_project(&mut c, &p.id, save_input(1)).unwrap();
        set_version_note(&c, &p.id, 2, Some("  Faster cures ".into())).unwrap();
        assert_eq!(project_versions(&c, &p.id).unwrap()[0].reason.as_deref(), Some("Faster cures"));
        set_version_note(&c, &p.id, 2, Some(" ".into())).unwrap();
        assert_eq!(project_versions(&c, &p.id).unwrap()[0].reason, None);
        assert!(set_version_note(&c, &p.id, 9, None).is_err());
    }

    #[test]
    fn restores_an_earlier_version_as_a_new_one() {
        let mut c = open_in_memory().unwrap();
        let p = new_project(&mut c, "WHM");
        let saved = save_project(&mut c, &p.id, save_input(1)).unwrap();
        assert_eq!(saved.project.version, 2);
        assert_eq!(saved.gearsets.len(), 1);
        let set_id = saved.gearsets[0].id.clone();

        let mut emptied = save_input(2);
        emptied.gearsets.clear();
        emptied.modes.clear();
        emptied.name = "Gutted".into();
        save_project(&mut c, &p.id, emptied).unwrap();

        let back = restore_version(&mut c, &p.id, 2, None).unwrap();
        assert_eq!(back.project.version, 4);
        assert_eq!(back.project.name, "WHM Endgame");
        assert_eq!(back.modes.len(), 1);
        assert_eq!(back.gearsets.len(), 1);
        assert_ne!(back.gearsets[0].id, "", "a set that was deleted comes back with an id");
        let _ = set_id;

        let history = project_versions(&c, &p.id).unwrap();
        assert_eq!(history[0].reason.as_deref(), Some("Restored version 2"));
        assert!(history.iter().all(|v| v.restorable));

        assert!(matches!(restore_version(&mut c, &p.id, 4, None), Err(Error::Invalid(_))));
        assert!(matches!(restore_version(&mut c, &p.id, 99, None), Err(Error::NotFound(_))));

        // A version from before copies were kept says so rather than guessing.
        c.execute("UPDATE project_versions SET snapshot = NULL WHERE version = 1", []).unwrap();
        assert!(matches!(restore_version(&mut c, &p.id, 1, None), Err(Error::Invalid(_))));
        assert!(!project_versions(&c, &p.id).unwrap().last().unwrap().restorable);
    }
}
