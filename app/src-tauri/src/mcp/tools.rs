//! What an agent can do.
//!
//! Reading is free. Changing needs "Allow changes" in Settings, and every change
//! is an ordinary save: validated by the same rules as the editor's, recorded
//! as a new version whose note names the agent, and restorable. Flows and gear
//! go through the page before they are stored (see `bridge.rs`), so what an
//! agent writes is tidied exactly as the editor would tidy it, and the agent
//! hears about references that lead nowhere.

use std::path::PathBuf;

use serde::de::DeserializeOwned;
use serde::Deserialize;
use serde_json::{json, Value};
use tauri::{AppHandle, Manager};

use super::{bridge, Activity, Client};
use crate::commands::write_file;
use crate::db;
use crate::error::{Error, Result};
use crate::model::*;
use crate::settings;
use crate::state::AppState;

const REFERENCE: &str = include_str!("reference.md");

/// Longest note an agent's change carries, leaving room for its name.
const NOTE_ROOM: usize = 420;

struct Def {
    name: &'static str,
    title: &'static str,
    description: &'static str,
    schema: fn() -> Value,
    writes: bool,
    destructive: bool,
}

const PROJECT_ID: &str = "The project's id, from list_projects.";

fn defs() -> Vec<Def> {
    vec![
        Def {
            name: "list_projects",
            title: "List projects",
            description: "Every project on this computer: id, name, job, tags, current version, and how many gear sets and modes it has.",
            schema: || json!({ "type": "object", "properties": {} }),
            writes: false,
            destructive: false,
        },
        Def {
            name: "get_project",
            title: "Read a project",
            description: "One project in full: details, the flow (as JSON), its modes and its named gear sets, and its current version, which update_project needs.",
            schema: || object(json!({ "project_id": { "type": "string", "description": PROJECT_ID } }), &["project_id"]),
            writes: false,
            destructive: false,
        },
        Def {
            name: "get_lua",
            title: "Generate the Lua",
            description: "The GearSwap Lua file the project generates right now, with its file name, plus warnings about references that lead nowhere.",
            schema: || object(json!({ "project_id": { "type": "string", "description": PROJECT_ID } }), &["project_id"]),
            writes: false,
            destructive: false,
        },
        Def {
            name: "get_project_history",
            title: "Read a project's history",
            description: "The project's versions, newest first, with the note saved with each. Versions marked restorable can be put back with restore_version.",
            schema: || object(json!({ "project_id": { "type": "string", "description": PROJECT_ID } }), &["project_id"]),
            writes: false,
            destructive: false,
        },
        Def {
            name: "get_flow_reference",
            title: "Flow format reference",
            description: "How a project's flow, gear and modes are written as JSON: registration phases, gear expressions, conditions, slots. Read this before writing a flow or a gear set's gear.",
            schema: || json!({ "type": "object", "properties": {} }),
            writes: false,
            destructive: false,
        },
        Def {
            name: "create_project",
            title: "Create a project",
            description: "Starts a new, empty project. Returns its id.",
            schema: || {
                object(
                    json!({
                        "name": { "type": "string", "description": "Up to 120 characters." },
                        "job": { "type": "string", "description": "The job it is for, such as WHM." },
                        "description": { "type": "string" },
                        "tags": { "type": "array", "items": { "type": "string" }, "description": "Up to 10 short labels." }
                    }),
                    &["name"],
                )
            },
            writes: true,
            destructive: false,
        },
        Def {
            name: "set_gear_set",
            title: "Create or change a gear set",
            description: "Creates the named gear set, or replaces what an existing one (matched by name, ignoring case) wears. Give `slots` for a plain set, or `gear` for a set with conditions or layers (see get_flow_reference). Fields you leave out keep their current value.",
            schema: || {
                object(
                    json!({
                        "project_id": { "type": "string", "description": PROJECT_ID },
                        "name": { "type": "string", "description": "The set's name, used by named_gearset blocks and mode mappings." },
                        "slots": {
                            "type": "object",
                            "description": "Slot to item, for a plain set: {\"head\": \"Bunzi's Hat\", \"left_ring\": {\"name\": \"Stikini Ring +1\", \"bag\": \"wardrobe2\"}}. Replaces the set's gear entirely.",
                            "additionalProperties": {
                                "anyOf": [
                                    { "type": "string" },
                                    { "type": "object", "properties": {
                                        "name": { "type": "string" },
                                        "augments": { "type": "array", "items": { "type": "string" } },
                                        "bag": { "type": "string" },
                                        "priority": { "type": "number" }
                                    }, "required": ["name"] }
                                ]
                            }
                        },
                        "gear": { "type": "object", "description": "A gear expression, for sets that decide for themselves. See get_flow_reference." },
                        "description": { "type": "string" },
                        "tags": { "type": "array", "items": { "type": "string" } },
                        "rename_to": { "type": "string", "description": "A new name for an existing set." },
                        "note": { "type": "string", "description": "What changed, for the project's history." },
                        "base_version": { "type": "integer", "description": "The version you read. Given, the change is refused if the project has moved on since." }
                    }),
                    &["project_id", "name"],
                )
            },
            writes: true,
            destructive: false,
        },
        Def {
            name: "delete_gear_set",
            title: "Delete a gear set",
            description: "Removes a named gear set. Blocks that name it will lead nowhere until they are changed. Restorable from history.",
            schema: || {
                object(
                    json!({
                        "project_id": { "type": "string", "description": PROJECT_ID },
                        "name": { "type": "string" },
                        "note": { "type": "string" },
                        "base_version": { "type": "integer" }
                    }),
                    &["project_id", "name"],
                )
            },
            writes: true,
            destructive: true,
        },
        Def {
            name: "update_project",
            title: "Change a project",
            description: "Changes a project's details, and replaces its flow or its modes wholesale when given. Read the project first: base_version must be the version you read. Fields you leave out stay as they are; an empty string clears description, job or lua_file_name.",
            schema: || {
                object(
                    json!({
                        "project_id": { "type": "string", "description": PROJECT_ID },
                        "base_version": { "type": "integer", "description": "The version from get_project." },
                        "note": { "type": "string", "description": "What changed and why, for the project's history." },
                        "name": { "type": "string" },
                        "description": { "type": "string" },
                        "job": { "type": "string" },
                        "tags": { "type": "array", "items": { "type": "string" } },
                        "lua_file_name": { "type": "string", "description": "File name to export as, such as Snug_WHM.lua." },
                        "tree": { "type": "object", "description": "The whole flow. See get_flow_reference." },
                        "modes": {
                            "type": "array",
                            "description": "Every mode, in order. See get_flow_reference.",
                            "items": { "type": "object", "properties": {
                                "name": { "type": "string" },
                                "kind": { "type": "string", "enum": ["cycle", "boolean"] },
                                "values": { "type": "array", "items": { "type": "string" } },
                                "initial_value": { "type": "string" },
                                "shortcut": { "type": "string" },
                                "description": { "type": "string" },
                                "gearset_mappings": { "type": "object", "additionalProperties": { "type": "string" } }
                            }, "required": ["name", "kind"] }
                        }
                    }),
                    &["project_id", "base_version"],
                )
            },
            writes: true,
            destructive: true,
        },
        Def {
            name: "restore_version",
            title: "Restore an earlier version",
            description: "Puts the project back the way it was at an earlier version, saved as a new version, so nothing in between is lost.",
            schema: || {
                object(
                    json!({
                        "project_id": { "type": "string", "description": PROJECT_ID },
                        "version": { "type": "integer" },
                        "note": { "type": "string" }
                    }),
                    &["project_id", "version"],
                )
            },
            writes: true,
            destructive: false,
        },
        Def {
            name: "duplicate_project",
            title: "Duplicate a project",
            description: "Copies a project (flow, modes, gear sets) into a new one. A safe place to try a big change.",
            schema: || {
                object(
                    json!({
                        "project_id": { "type": "string", "description": PROJECT_ID },
                        "name": { "type": "string", "description": "Defaults to the original's name with (copy)." }
                    }),
                    &["project_id"],
                )
            },
            writes: true,
            destructive: false,
        },
        Def {
            name: "export_lua",
            title: "Export the Lua",
            description: "Writes the project's Lua into the user's GearSwap data folder (set in the app's Settings), where the game loads it on //gs reload. Refuses to replace an existing file unless overwrite is true.",
            schema: || {
                object(
                    json!({
                        "project_id": { "type": "string", "description": PROJECT_ID },
                        "overwrite": { "type": "boolean", "description": "Replace the file if it is there already." }
                    }),
                    &["project_id"],
                )
            },
            writes: true,
            destructive: true,
        },
    ]
}

fn object(properties: Value, required: &[&str]) -> Value {
    json!({ "type": "object", "properties": properties, "required": required })
}

pub fn list() -> Vec<Value> {
    defs()
        .into_iter()
        .map(|d| {
            json!({
                "name": d.name,
                "title": d.title,
                "description": d.description,
                "inputSchema": (d.schema)(),
                "annotations": {
                    "title": d.title,
                    "readOnlyHint": !d.writes,
                    "destructiveHint": d.destructive,
                    "openWorldHint": false
                }
            })
        })
        .collect()
}

enum Output {
    Json(Value),
    Text(String),
}

/// Runs a tool. A tool that fails answers with `isError`, so the agent reads
/// why; only a call that names no tool at all is a protocol error.
pub async fn call(app: &AppHandle, client: &Client, params: Value) -> std::result::Result<Value, (i64, String)> {
    let name = params.get("name").and_then(Value::as_str).unwrap_or_default().to_string();
    let Some(def) = defs().into_iter().find(|d| d.name == name) else {
        return Err((-32602, format!("There is no tool called {name}.")));
    };
    let args = params.get("arguments").cloned().filter(|v| !v.is_null()).unwrap_or_else(|| json!({}));

    let outcome = if def.writes && !writes_allowed(app) {
        Err(Error::invalid(
            "Changing projects is turned off. The user can allow it in Gearswap Lab: Settings → Agents → Allow changes.",
        ))
    } else {
        run(app, client, &name, args).await
    };

    let (ok, detail, result) = match outcome {
        Ok((detail, output)) => {
            let text = match output {
                Output::Json(v) => serde_json::to_string_pretty(&v).unwrap_or_default(),
                Output::Text(t) => t,
            };
            (true, detail, json!({ "content": [{ "type": "text", "text": text }], "isError": false }))
        }
        Err(e) => {
            let message = e.to_string();
            (false, message.clone(), json!({ "content": [{ "type": "text", "text": message }], "isError": true }))
        }
    };
    super::record(
        app,
        Activity { at: db::now(), client: client.name.clone(), tool: def.title.to_string(), ok, detail },
    );
    Ok(result)
}

fn writes_allowed(app: &AppHandle) -> bool {
    app.state::<AppState>().db(|c| settings::load(c)).map(|s| s.mcp_allow_writes).unwrap_or(false)
}

fn parse<T: DeserializeOwned>(args: Value) -> Result<T> {
    serde_json::from_value(args).map_err(|e| Error::invalid(format!("The arguments don't fit this tool: {e}.")))
}

#[derive(Deserialize)]
struct ProjectArg {
    project_id: String,
}

async fn run(app: &AppHandle, client: &Client, name: &str, args: Value) -> Result<(String, Output)> {
    let state = app.state::<AppState>();
    match name {
        "list_projects" => {
            let projects = state.db(|c| db::list_projects(c))?;
            let list: Vec<Value> = projects
                .iter()
                .map(|p| {
                    json!({
                        "id": p.id, "name": p.name, "job": p.job, "description": p.description, "tags": p.tags,
                        "version": p.version, "gear_sets": p.gearset_count, "modes": p.mode_count,
                        "updated_at_ms": p.updated_at, "last_export_path": p.last_export_path,
                    })
                })
                .collect();
            Ok((format!("{} projects", list.len()), Output::Json(json!({ "projects": list }))))
        }

        "get_project" => {
            let a: ProjectArg = parse(args)?;
            let doc = state.db(|c| db::get_document(c, &a.project_id))?;
            let editing = state.mcp.editing().as_deref() == Some(a.project_id.as_str());
            let p = &doc.project;
            let out = json!({
                "id": p.id,
                "name": p.name,
                "description": p.description,
                "job": p.job,
                "tags": p.tags,
                "lua_file_name": p.lua_file_name,
                "framework": p.framework,
                "version": p.version,
                "tree": p.tree,
                "modes": db::modes_as_input(&doc.modes),
                "gear_sets": doc.gearsets.iter().map(|g| json!({
                    "name": g.name, "description": g.description, "tags": g.tags, "gear": g.gear,
                })).collect::<Vec<_>>(),
                "open_with_unsaved_changes": editing,
            });
            Ok((p.name.clone(), Output::Json(out)))
        }

        "get_lua" => {
            let a: ProjectArg = parse(args)?;
            let doc = state.db(|c| db::get_document(c, &a.project_id))?;
            let prepared = prepare(app, &Draft::of(&doc)).await?;
            let mut text = format!("File: {} (version {})\n\n{}", prepared.file_name, doc.project.version, prepared.lua);
            if !prepared.warnings.is_empty() {
                text.push_str("\n\nWarnings:\n");
                for w in &prepared.warnings {
                    text.push_str(&format!("- {w}\n"));
                }
            }
            Ok((doc.project.name.clone(), Output::Text(text)))
        }

        "get_project_history" => {
            let a: ProjectArg = parse(args)?;
            let project = state.db(|c| db::get_project(c, &a.project_id))?;
            let versions = state.db(|c| db::project_versions(c, &a.project_id))?;
            Ok((project.name, Output::Json(json!({ "versions": versions }))))
        }

        "get_flow_reference" => Ok(("Flow reference".into(), Output::Text(REFERENCE.into()))),

        "create_project" => {
            #[derive(Deserialize)]
            struct A {
                name: String,
                #[serde(default)]
                job: Option<String>,
                #[serde(default)]
                description: Option<String>,
                #[serde(default)]
                tags: Vec<String>,
            }
            let a: A = parse(args)?;
            let framework = frameworks().into_iter().next().map(|f| FrameworkRef { id: f.id.into(), version: f.version.into() });
            let framework = framework.ok_or_else(|| Error::msg("No framework to generate for."))?;
            let p = state.db(|c| {
                db::create_project(c, NewProject { name: a.name, description: a.description, job: a.job, tags: a.tags, framework })
            })?;
            super::project_changed(app, &p.id, p.version, &p.name, Some(&client.name));
            Ok((format!("{} created", p.name), Output::Json(json!({ "project_id": p.id, "name": p.name, "version": p.version }))))
        }

        "set_gear_set" => {
            #[derive(Deserialize)]
            struct A {
                project_id: String,
                name: String,
                #[serde(default)]
                slots: Option<serde_json::Map<String, Value>>,
                #[serde(default)]
                gear: Option<Value>,
                #[serde(default)]
                description: Option<String>,
                #[serde(default)]
                tags: Option<Vec<String>>,
                #[serde(default)]
                rename_to: Option<String>,
                #[serde(default)]
                note: Option<String>,
                #[serde(default)]
                base_version: Option<i64>,
            }
            let a: A = parse(args)?;
            if a.slots.is_some() && a.gear.is_some() {
                return Err(Error::invalid("Give slots or gear, not both."));
            }
            let gear = match (a.slots, a.gear) {
                (Some(slots), _) => Some(json!({ "kind": "gearset", "slots": slots })),
                (_, Some(gear)) if gear.get("kind").and_then(Value::as_str).is_some() => Some(gear),
                (_, Some(_)) => return Err(Error::invalid("gear must be a gear expression with a kind; see get_flow_reference.")),
                _ => None,
            };
            let mut draft = Draft::load(app, &a.project_id, a.base_version)?;
            let wanted = a.name.trim().to_string();
            let found = draft.gearsets.iter().position(|g| g.name.trim().eq_ignore_ascii_case(&wanted));
            let created = found.is_none();
            let index = match found {
                Some(i) => i,
                None => {
                    if gear.is_none() {
                        return Err(Error::invalid(format!("There is no gear set called {wanted} yet; give slots or gear to create it.")));
                    }
                    draft.gearsets.push(GearsetInput { id: None, name: wanted.clone(), description: None, tags: vec![], gear: None });
                    draft.gearsets.len() - 1
                }
            };
            let set = &mut draft.gearsets[index];
            if let Some(g) = gear {
                set.gear = Some(g);
            }
            if let Some(d) = a.description {
                set.description = Some(d);
            }
            if let Some(t) = a.tags {
                set.tags = t;
            }
            if let Some(n) = a.rename_to.filter(|n| !n.trim().is_empty()) {
                set.name = n.trim().to_string();
            }
            let set_name = set.name.clone();
            let default_note = if created { format!("Added gear set {set_name}") } else { format!("Changed gear set {set_name}") };
            let out = commit(app, client, draft, a.note, default_note).await?;
            Ok((format!("{set_name} in {} → v{}", out.name, out.version), Output::Json(out.into_json())))
        }

        "delete_gear_set" => {
            #[derive(Deserialize)]
            struct A {
                project_id: String,
                name: String,
                #[serde(default)]
                note: Option<String>,
                #[serde(default)]
                base_version: Option<i64>,
            }
            let a: A = parse(args)?;
            let mut draft = Draft::load(app, &a.project_id, a.base_version)?;
            let before = draft.gearsets.len();
            draft.gearsets.retain(|g| !g.name.trim().eq_ignore_ascii_case(a.name.trim()));
            if draft.gearsets.len() == before {
                return Err(Error::NotFound(format!("There is no gear set called {}.", a.name.trim())));
            }
            let out = commit(app, client, draft, a.note, format!("Deleted gear set {}", a.name.trim())).await?;
            Ok((format!("{} from {} → v{}", a.name.trim(), out.name, out.version), Output::Json(out.into_json())))
        }

        "update_project" => {
            #[derive(Deserialize)]
            struct A {
                project_id: String,
                base_version: i64,
                #[serde(default)]
                note: Option<String>,
                #[serde(default)]
                name: Option<String>,
                #[serde(default)]
                description: Option<String>,
                #[serde(default)]
                job: Option<String>,
                #[serde(default)]
                tags: Option<Vec<String>>,
                #[serde(default)]
                lua_file_name: Option<String>,
                #[serde(default)]
                tree: Option<Value>,
                #[serde(default)]
                modes: Option<Vec<ModeInput>>,
            }
            let a: A = parse(args)?;
            let mut draft = Draft::load(app, &a.project_id, Some(a.base_version))?;
            let mut changed = vec![];
            if let Some(v) = a.name {
                draft.name = v;
                changed.push("name");
            }
            if let Some(v) = a.description {
                draft.description = Some(v);
                changed.push("description");
            }
            if let Some(v) = a.job {
                draft.job = Some(v);
                changed.push("job");
            }
            if let Some(v) = a.tags {
                draft.tags = v;
                changed.push("tags");
            }
            if let Some(v) = a.lua_file_name {
                draft.lua_file_name = Some(v);
                changed.push("file name");
            }
            if let Some(v) = a.tree {
                if !v.is_object() || !v.get("registrations").is_some_and(Value::is_array) {
                    return Err(Error::invalid("tree must be an object with a registrations list; see get_flow_reference."));
                }
                draft.tree = v;
                changed.push("flow");
            }
            if let Some(v) = a.modes {
                draft.modes = v;
                changed.push("modes");
            }
            if changed.is_empty() {
                return Err(Error::invalid("Nothing to change: give at least one of name, description, job, tags, lua_file_name, tree or modes."));
            }
            let out = commit(app, client, draft, a.note, format!("Changed the {}", changed.join(", "))).await?;
            Ok((format!("{} → v{}", out.name, out.version), Output::Json(out.into_json())))
        }

        "restore_version" => {
            #[derive(Deserialize)]
            struct A {
                project_id: String,
                version: i64,
                #[serde(default)]
                note: Option<String>,
            }
            let a: A = parse(args)?;
            let reason = reason_from(client, a.note, format!("Restored version {}", a.version));
            let doc = state.db(|c| db::restore_version(c, &a.project_id, a.version, Some(reason)))?;
            let p = &doc.project;
            super::project_changed(app, &p.id, p.version, &p.name, Some(&client.name));
            Ok((
                format!("{} back to v{} → v{}", p.name, a.version, p.version),
                Output::Json(json!({ "project_id": p.id, "version": p.version, "restored": a.version })),
            ))
        }

        "duplicate_project" => {
            #[derive(Deserialize)]
            struct A {
                project_id: String,
                #[serde(default)]
                name: Option<String>,
            }
            let a: A = parse(args)?;
            let p = state.db(|c| db::duplicate_project(c, &a.project_id, a.name))?;
            super::project_changed(app, &p.id, p.version, &p.name, Some(&client.name));
            Ok((format!("{} created", p.name), Output::Json(json!({ "project_id": p.id, "name": p.name, "version": p.version }))))
        }

        "export_lua" => {
            #[derive(Deserialize)]
            struct A {
                project_id: String,
                #[serde(default)]
                overwrite: bool,
            }
            let a: A = parse(args)?;
            let dir = state.db(|c| settings::load(c))?.gearswap_dir.ok_or_else(|| {
                Error::invalid("The user hasn't chosen their GearSwap data folder yet (Gearswap Lab: Settings → GearSwap).")
            })?;
            let dir = PathBuf::from(dir);
            if !dir.is_dir() {
                return Err(Error::invalid(format!("The GearSwap folder {} isn't there any more.", dir.display())));
            }
            let doc = state.db(|c| db::get_document(c, &a.project_id))?;
            let prepared = prepare(app, &Draft::of(&doc)).await?;
            let file_name = normalize_file_name(Some(prepared.file_name.clone()))?
                .ok_or_else(|| Error::msg("The project has no file name."))?;
            let path = dir.join(&file_name);
            if path.exists() && !a.overwrite {
                return Err(Error::Conflict(format!(
                    "{} is there already. Ask the user, then call again with overwrite: true to replace it.",
                    path.display()
                )));
            }
            write_file(&path, &prepared.lua)?;
            let shown = path.to_string_lossy().to_string();
            state.db(|c| db::mark_exported(c, &a.project_id, &shown))?;
            let p = state.db(|c| db::get_project(c, &a.project_id))?;
            super::project_changed(app, &p.id, p.version, &p.name, Some(&client.name));
            Ok((
                format!("{} → {}", p.name, file_name),
                Output::Json(json!({ "path": shown, "version": p.version, "warnings": prepared.warnings, "next": "In game: //gs reload" })),
            ))
        }

        _ => Err(Error::msg(format!("{name} isn't implemented."))),
    }
}

// ---------------------------------------------------------------- changing

/// A project as an agent edits it: everything a save writes.
struct Draft {
    id: String,
    version: i64,
    framework: FrameworkRef,
    name: String,
    description: Option<String>,
    job: Option<String>,
    tags: Vec<String>,
    lua_file_name: Option<String>,
    tree: Value,
    modes: Vec<ModeInput>,
    gearsets: Vec<GearsetInput>,
}

impl Draft {
    fn of(doc: &ProjectDocument) -> Draft {
        let p = &doc.project;
        Draft {
            id: p.id.clone(),
            version: p.version,
            framework: p.framework.clone(),
            name: p.name.clone(),
            description: p.description.clone(),
            job: p.job.clone(),
            tags: p.tags.clone(),
            lua_file_name: p.lua_file_name.clone(),
            tree: p.tree.clone().unwrap_or_else(|| json!({})),
            modes: db::modes_as_input(&doc.modes),
            gearsets: db::gearsets_as_input(&doc.gearsets, true),
        }
    }

    /// The project as it stands, refusing if it moved on from `base_version`.
    fn load(app: &AppHandle, id: &str, base_version: Option<i64>) -> Result<Draft> {
        let doc = app.state::<AppState>().db(|c| db::get_document(c, id))?;
        if let Some(base) = base_version {
            if base != doc.project.version {
                return Err(Error::Conflict(format!(
                    "The project is at version {} now, not {base}: it was saved since you read it (perhaps by the user). Read it again with get_project.",
                    doc.project.version
                )));
            }
        }
        Ok(Draft::of(&doc))
    }
}

struct Prepared {
    tree: Value,
    gear: Vec<Value>,
    lua: String,
    file_name: String,
    warnings: Vec<String>,
}

/// The page tidies the flow and gear the way the editor would, generates the
/// Lua, and says what in them leads nowhere.
async fn prepare(app: &AppHandle, draft: &Draft) -> Result<Prepared> {
    let payload = json!({
        "project": {
            "name": draft.name,
            "description": draft.description,
            "job": draft.job,
            "version": draft.version,
            "framework": draft.framework,
            "lua_file_name": draft.lua_file_name,
        },
        "tree": draft.tree,
        "modes": draft.modes,
        "gearsets": draft.gearsets.iter().map(|g| json!({
            "name": g.name, "description": g.description, "gear": g.gear,
        })).collect::<Vec<_>>(),
    });
    let out = bridge::call(app, "prepare", payload).await?;
    let text = |k: &str| out.get(k).and_then(Value::as_str).unwrap_or_default().to_string();
    Ok(Prepared {
        tree: out.get("tree").cloned().unwrap_or_else(|| draft.tree.clone()),
        gear: out.get("gear").and_then(Value::as_array).cloned().unwrap_or_default(),
        lua: text("lua"),
        file_name: text("file_name"),
        warnings: out
            .get("warnings")
            .and_then(Value::as_array)
            .map(|w| w.iter().filter_map(Value::as_str).map(str::to_string).collect())
            .unwrap_or_default(),
    })
}

struct Committed {
    project_id: String,
    name: String,
    version: i64,
    warnings: Vec<String>,
    notice: Option<String>,
}

impl Committed {
    fn into_json(self) -> Value {
        let mut out = json!({ "project_id": self.project_id, "version": self.version, "warnings": self.warnings });
        if let Some(n) = self.notice {
            out["notice"] = json!(n);
        }
        out
    }
}

fn reason_from(client: &Client, note: Option<String>, fallback: String) -> String {
    let note = note.map(|n| n.trim().to_string()).filter(|n| !n.is_empty()).unwrap_or(fallback);
    let note: String = note.chars().take(NOTE_ROOM).collect();
    format!("{note} (via {})", client.name)
}

/// Tidies the draft through the page and saves it as the next version.
async fn commit(app: &AppHandle, client: &Client, mut draft: Draft, note: Option<String>, fallback: String) -> Result<Committed> {
    let prepared = prepare(app, &draft).await?;
    draft.tree = prepared.tree;
    if prepared.gear.len() == draft.gearsets.len() {
        for (set, gear) in draft.gearsets.iter_mut().zip(prepared.gear) {
            set.gear = Some(gear);
        }
    }
    // The empty string is how an agent clears a field.
    let clear = |v: Option<String>| v.filter(|s| !s.trim().is_empty());

    let state = app.state::<AppState>();
    let editing = state.mcp.editing().as_deref() == Some(draft.id.as_str());
    let id = draft.id.clone();
    let doc = state.db(|c| {
        db::save_project(
            c,
            &id,
            SaveProject {
                base_version: draft.version,
                name: draft.name,
                description: clear(draft.description),
                job: clear(draft.job),
                tags: draft.tags,
                lua_file_name: clear(draft.lua_file_name),
                tree: draft.tree,
                modes: draft.modes,
                gearsets: draft.gearsets,
                reason: Some(reason_from(client, note, fallback)),
                framework: None,
            },
        )
    })?;
    let p = &doc.project;
    super::project_changed(app, &p.id, p.version, &p.name, Some(&client.name));
    Ok(Committed {
        project_id: p.id.clone(),
        name: p.name.clone(),
        version: p.version,
        warnings: prepared.warnings,
        notice: editing.then(|| {
            "The user has this project open with unsaved changes of their own. The app has told them you saved a newer version.".into()
        }),
    })
}
