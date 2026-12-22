//! The records the app works with, and the rules about what makes one valid.
//!
//! These are the rules the web service enforced, moved here unchanged: a
//! project's name and tags, a mode list's names, values and shortcuts, and
//! gear set names that a flow can tell apart. The UI checks the same things as
//! you type; this is the copy that cannot be skipped.
//!
//! JSON field names are snake_case, the way the web API spelled them, so the
//! editor code that grew up against that API reads these unchanged.

use std::collections::BTreeMap;

use serde::{Deserialize, Serialize};
use serde_json::Value;

use crate::error::{Error, Result};

pub const MAX_NAME_LENGTH: usize = 120;
pub const MAX_PROJECT_TAGS: usize = 10;
pub const MAX_TAG_LENGTH: usize = 32;
pub const MAX_CHANGE_REASON_LENGTH: usize = 500;
pub const MAX_FILE_NAME_LENGTH: usize = 120;

pub const MAX_MODE_NAME_LENGTH: usize = 64;
pub const MAX_MODE_VALUE_LENGTH: usize = 64;
pub const MAX_MODE_VALUES: usize = 32;
pub const MAX_MODES_PER_PROJECT: usize = 64;
pub const MAX_SHORTCUT_LENGTH: usize = 32;
pub const MAX_GEARSET_REF_LENGTH: usize = 120;

pub const MAX_GEARSET_TAGS: usize = 16;

// ---------------------------------------------------------------- frameworks

/// A code generation target a project can be pinned to.
#[derive(Debug, Clone, Serialize)]
pub struct Framework {
    pub id: &'static str,
    pub name: &'static str,
    pub version: &'static str,
    pub supports: BTreeMap<&'static str, bool>,
}

pub fn frameworks() -> Vec<Framework> {
    let everything = || {
        [("modes", true), ("namedGearsets", true), ("midcastAll", true), ("weaponSets", true), ("utilSets", true)]
            .into_iter()
            .collect()
    };
    vec![
        Framework { id: "snugswap", name: "SnugSwap", version: "1.0.0", supports: everything() },
        // Mote's include, which comes with GearSwap. The version is the one a
        // job file declares (mote_include_version = 2).
        Framework { id: "mote", name: "Mote-Include", version: "2", supports: everything() },
    ]
}

pub fn framework_known(f: &FrameworkRef) -> bool {
    frameworks().iter().any(|t| t.id == f.id && t.version == f.version)
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct FrameworkRef {
    pub id: String,
    pub version: String,
}

// ---------------------------------------------------------------- records

/// One project: one generated Lua file. `tree` is left out of listings.
#[derive(Debug, Clone, Serialize)]
pub struct Project {
    pub id: String,
    pub name: String,
    pub description: Option<String>,
    pub job: Option<String>,
    pub tags: Vec<String>,
    pub framework: FrameworkRef,
    /// The file name to export as, when the author chose one.
    pub lua_file_name: Option<String>,
    pub version: i64,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tree: Option<Value>,
    pub mode_count: i64,
    pub gearset_count: i64,
    pub duplicated_from: Option<String>,
    /// Milliseconds since the epoch, like every timestamp here.
    pub created_at: i64,
    pub updated_at: i64,
    pub last_exported_at: Option<i64>,
    pub last_export_path: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ProjectVersion {
    pub version: i64,
    pub reason: Option<String>,
    pub created_at: i64,
    /// A copy of the project was kept with this version, so it can be put back.
    #[serde(default)]
    pub restorable: bool,
}

#[derive(Debug, Clone, Copy, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "lowercase")]
pub enum ModeKind {
    /// Flipped between true and false, which are the framework's values.
    Boolean,
    /// Steps through the values the project gave it, in order.
    Cycle,
}

impl ModeKind {
    pub fn as_str(self) -> &'static str {
        match self {
            ModeKind::Boolean => "boolean",
            ModeKind::Cycle => "cycle",
        }
    }

    pub fn parse(s: &str) -> Self {
        // A kind this version does not know reads as a cycle, which keeps its
        // values; a boolean would drop them.
        if s == "boolean" {
            ModeKind::Boolean
        } else {
            ModeKind::Cycle
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct Mode {
    pub id: String,
    pub name: String,
    pub description: Option<String>,
    pub kind: ModeKind,
    pub values: Vec<String>,
    pub initial_value: Option<String>,
    pub shortcut: Option<String>,
    pub gearset_mappings: BTreeMap<String, String>,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct Gearset {
    pub id: String,
    pub name: String,
    pub description: Option<String>,
    pub tags: Vec<String>,
    pub gear: Value,
    pub created_at: i64,
    pub updated_at: i64,
}

/// Everything the editor opens at once.
#[derive(Debug, Clone, Serialize)]
pub struct ProjectDocument {
    pub project: Project,
    pub modes: Vec<Mode>,
    pub gearsets: Vec<Gearset>,
}

// ---------------------------------------------------------------- inputs

#[derive(Debug, Clone, Deserialize)]
pub struct NewProject {
    pub name: String,
    #[serde(default)]
    pub description: Option<String>,
    #[serde(default)]
    pub job: Option<String>,
    #[serde(default)]
    pub tags: Vec<String>,
    pub framework: FrameworkRef,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct ModeInput {
    pub name: String,
    #[serde(default)]
    pub description: Option<String>,
    pub kind: ModeKind,
    #[serde(default)]
    pub values: Vec<String>,
    #[serde(default)]
    pub initial_value: Option<String>,
    #[serde(default)]
    pub shortcut: Option<String>,
    #[serde(default)]
    pub gearset_mappings: BTreeMap<String, String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct GearsetInput {
    /// Present for a set that already exists, so it keeps its identity and
    /// creation date across saves.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub id: Option<String>,
    pub name: String,
    #[serde(default)]
    pub description: Option<String>,
    #[serde(default)]
    pub tags: Vec<String>,
    #[serde(default)]
    pub gear: Option<Value>,
}

/// A whole save: what the project is, what it does, and what was said about
/// the change. The editor saves every tab at once, so a version is one thing
/// that happened rather than one per tab.
#[derive(Debug, Clone, Deserialize)]
pub struct SaveProject {
    /// The version the editor loaded. A save against anything else is refused
    /// rather than quietly overwriting newer work.
    pub base_version: i64,
    pub name: String,
    #[serde(default)]
    pub description: Option<String>,
    #[serde(default)]
    pub job: Option<String>,
    #[serde(default)]
    pub tags: Vec<String>,
    #[serde(default)]
    pub lua_file_name: Option<String>,
    pub tree: Value,
    #[serde(default)]
    pub modes: Vec<ModeInput>,
    #[serde(default)]
    pub gearsets: Vec<GearsetInput>,
    #[serde(default)]
    pub reason: Option<String>,
    /// The framework to write the Lua for, when it changes; left out, it stays.
    #[serde(default)]
    pub framework: Option<FrameworkRef>,
}

// ---------------------------------------------------------------- rules

pub fn trim_optional(v: Option<String>) -> Option<String> {
    v.map(|s| s.trim().to_string()).filter(|s| !s.is_empty())
}

fn len(s: &str) -> usize {
    s.chars().count()
}

pub fn normalize_name(name: &str) -> Result<String> {
    let name = name.trim();
    if name.is_empty() || len(name) > MAX_NAME_LENGTH {
        return Err(Error::invalid(format!("A project name is 1 to {MAX_NAME_LENGTH} characters.")));
    }
    Ok(name.to_string())
}

pub fn normalize_job(job: Option<String>) -> Result<Option<String>> {
    let job = trim_optional(job).map(|j| j.to_uppercase());
    if job.as_deref().is_some_and(|j| len(j) > 8) {
        return Err(Error::invalid("A job is at most 8 characters."));
    }
    Ok(job)
}

/// Each tag trimmed, the blank ones dropped, repeats (however capitalized)
/// kept once in the order first written.
pub fn normalize_tags(tags: &[String], max: usize, what: &str) -> Result<Vec<String>> {
    let mut out: Vec<String> = Vec::new();
    for tag in tags {
        let tag = tag.trim();
        if tag.is_empty() {
            continue;
        }
        if len(tag) > MAX_TAG_LENGTH {
            return Err(Error::invalid(format!("The tag \"{tag}\" is longer than {MAX_TAG_LENGTH} characters.")));
        }
        if !out.iter().any(|t| t.to_lowercase() == tag.to_lowercase()) {
            out.push(tag.to_string());
        }
    }
    if out.len() > max {
        return Err(Error::invalid(format!("{what} carries at most {max} tags.")));
    }
    Ok(out)
}

pub fn normalize_reason(reason: Option<String>) -> Result<Option<String>> {
    let reason = trim_optional(reason);
    if reason.as_deref().is_some_and(|r| len(r) > MAX_CHANGE_REASON_LENGTH) {
        return Err(Error::invalid(format!("A note on a save is at most {MAX_CHANGE_REASON_LENGTH} characters.")));
    }
    Ok(reason)
}

/// A file name the export can write into a folder: no directories, no
/// characters Windows refuses, and ending in `.lua`.
pub fn normalize_file_name(name: Option<String>) -> Result<Option<String>> {
    let Some(mut name) = trim_optional(name) else {
        return Ok(None);
    };
    if name.chars().any(|c| matches!(c, '/' | '\\' | ':' | '*' | '?' | '"' | '<' | '>' | '|') || c.is_control()) {
        return Err(Error::invalid("A file name cannot contain / \\ : * ? \" < > or |."));
    }
    if name.starts_with('.') {
        return Err(Error::invalid("A file name cannot start with a dot."));
    }
    if !name.to_lowercase().ends_with(".lua") {
        name.push_str(".lua");
    }
    if len(&name) > MAX_FILE_NAME_LENGTH {
        return Err(Error::invalid(format!("A file name is at most {MAX_FILE_NAME_LENGTH} characters.")));
    }
    Ok(Some(name))
}

fn contains_fold(values: &[String], want: &str) -> bool {
    values.iter().any(|v| v.to_lowercase() == want.to_lowercase())
}

fn check_value(name: &str, kind: ModeKind, values: &[String], value: &str) -> Result<()> {
    match kind {
        ModeKind::Boolean if value != "true" && value != "false" => Err(Error::invalid(format!(
            "The boolean mode {name} starts at true or false, not \"{value}\"."
        ))),
        ModeKind::Cycle if !contains_fold(values, value) => Err(Error::invalid(format!(
            "{name} cannot start at \"{value}\", which is not one of its values."
        ))),
        _ => Ok(()),
    }
}

pub fn normalize_mode(m: &ModeInput) -> Result<ModeInput> {
    let name = m.name.trim().to_string();
    if name.is_empty() || len(&name) > MAX_MODE_NAME_LENGTH {
        return Err(Error::invalid(format!("A mode name is 1 to {MAX_MODE_NAME_LENGTH} characters.")));
    }

    let mut values = Vec::new();
    match m.kind {
        ModeKind::Cycle => {
            if m.values.is_empty() || m.values.len() > MAX_MODE_VALUES {
                return Err(Error::invalid(format!("{name} needs 1 to {MAX_MODE_VALUES} values.")));
            }
            for v in &m.values {
                let v = v.trim();
                if v.is_empty() || len(v) > MAX_MODE_VALUE_LENGTH {
                    return Err(Error::invalid(format!("A value of {name} is 1 to {MAX_MODE_VALUE_LENGTH} characters.")));
                }
                if contains_fold(&values, v) {
                    return Err(Error::invalid(format!("{name} lists \"{v}\" twice.")));
                }
                values.push(v.to_string());
            }
        }
        ModeKind::Boolean => {
            if !m.values.is_empty() {
                return Err(Error::invalid(format!("The boolean mode {name} carries no values of its own.")));
            }
        }
    }

    let initial_value = trim_optional(m.initial_value.clone());
    if let Some(initial) = &initial_value {
        check_value(&name, m.kind, &values, initial)?;
    }

    let shortcut = trim_optional(m.shortcut.clone());
    if let Some(s) = &shortcut {
        if len(s) > MAX_SHORTCUT_LENGTH || s.contains([' ', '\t']) {
            return Err(Error::invalid(format!("{name} has a shortcut that is not a single key.")));
        }
    }

    let mut gearset_mappings = BTreeMap::new();
    for (value, gearset) in &m.gearset_mappings {
        let key = value.trim();
        let reference = gearset.trim();
        if reference.is_empty() || len(reference) > MAX_GEARSET_REF_LENGTH {
            return Err(Error::invalid(format!(
                "{name} maps \"{key}\" to a gear set name of 1 to {MAX_GEARSET_REF_LENGTH} characters."
            )));
        }
        if check_value(&name, m.kind, &values, key).is_err() {
            return Err(Error::invalid(format!("{name} has gear for \"{key}\", which it never holds.")));
        }
        gearset_mappings.insert(key.to_string(), reference.to_string());
    }

    Ok(ModeInput {
        name,
        description: trim_optional(m.description.clone()),
        kind: m.kind,
        values,
        initial_value,
        shortcut,
        gearset_mappings,
    })
}

/// A whole mode list: each mode valid, and no two sharing a name or a key.
pub fn normalize_modes(modes: &[ModeInput]) -> Result<Vec<ModeInput>> {
    if modes.len() > MAX_MODES_PER_PROJECT {
        return Err(Error::invalid(format!("A project may hold {MAX_MODES_PER_PROJECT} modes.")));
    }
    let mut names = Vec::new();
    let mut shortcuts = Vec::new();
    let mut out = Vec::with_capacity(modes.len());
    for m in modes {
        let m = normalize_mode(m)?;
        if contains_fold(&names, &m.name) {
            return Err(Error::invalid(format!("More than one mode is called {}.", m.name)));
        }
        names.push(m.name.clone());
        if let Some(s) = &m.shortcut {
            if contains_fold(&shortcuts, s) {
                return Err(Error::invalid(format!("{s} is bound to more than one mode.")));
            }
            shortcuts.push(s.clone());
        }
        out.push(m);
    }
    Ok(out)
}

/// A whole gear set list: each named, and no two named alike, since the flow
/// refers to a set by its name.
pub fn normalize_gearsets(sets: &[GearsetInput]) -> Result<Vec<GearsetInput>> {
    let mut names: Vec<String> = Vec::new();
    let mut out = Vec::with_capacity(sets.len());
    for g in sets {
        let name = g.name.trim().to_string();
        if name.is_empty() || len(&name) > MAX_NAME_LENGTH {
            return Err(Error::invalid(format!("A gear set name is 1 to {MAX_NAME_LENGTH} characters.")));
        }
        if contains_fold(&names, &name) {
            return Err(Error::invalid(format!("More than one gear set is called {name}.")));
        }
        names.push(name.clone());
        let gear = match &g.gear {
            Some(v) if v.is_object() => v.clone(),
            _ => Value::Object(Default::default()),
        };
        out.push(GearsetInput {
            id: g.id.clone().filter(|s| !s.is_empty()),
            name,
            description: trim_optional(g.description.clone()),
            tags: normalize_tags(&g.tags, MAX_GEARSET_TAGS, "A gear set")?,
            gear: Some(gear),
        });
    }
    Ok(out)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn cycle(name: &str, values: &[&str]) -> ModeInput {
        ModeInput {
            name: name.into(),
            description: None,
            kind: ModeKind::Cycle,
            values: values.iter().map(|s| s.to_string()).collect(),
            initial_value: None,
            shortcut: None,
            gearset_mappings: BTreeMap::new(),
        }
    }

    #[test]
    fn tags_are_tidied() {
        let tags = vec![" cure ".into(), "".into(), "Cure".into(), "endgame".into()];
        assert_eq!(normalize_tags(&tags, 10, "A project").unwrap(), vec!["cure", "endgame"]);
        let many: Vec<String> = (0..11).map(|i| format!("t{i}")).collect();
        assert!(normalize_tags(&many, 10, "A project").is_err());
        assert!(normalize_tags(&["x".repeat(33)], 10, "A project").is_err());
    }

    #[test]
    fn names_and_files() {
        assert_eq!(normalize_name("  WHM ").unwrap(), "WHM");
        assert!(normalize_name("   ").is_err());
        assert!(normalize_name(&"x".repeat(121)).is_err());
        assert_eq!(normalize_file_name(Some("Snug_WHM".into())).unwrap().as_deref(), Some("Snug_WHM.lua"));
        assert_eq!(normalize_file_name(Some("whm.LUA".into())).unwrap().as_deref(), Some("whm.LUA"));
        assert_eq!(normalize_file_name(Some("  ".into())).unwrap(), None);
        assert!(normalize_file_name(Some("../evil".into())).is_err());
        assert!(normalize_file_name(Some("a\\b.lua".into())).is_err());
        assert!(normalize_file_name(Some(".hidden".into())).is_err());
        assert_eq!(normalize_job(Some(" whm ".into())).unwrap().as_deref(), Some("WHM"));
    }

    #[test]
    fn modes_follow_the_framework_rules() {
        let mut m = cycle("IdleMode", &["Normal", " DT "]);
        m.initial_value = Some("dt".into());
        m.gearset_mappings.insert("Normal".into(), " idle ".into());
        let out = normalize_modes(&[m]).unwrap();
        assert_eq!(out[0].values, vec!["Normal", "DT"]);
        assert_eq!(out[0].gearset_mappings["Normal"], "idle");

        assert!(normalize_modes(&[cycle("Empty", &[])]).is_err());
        assert!(normalize_modes(&[cycle("Dup", &["a", "A"])]).is_err());
        assert!(normalize_modes(&[cycle("X", &["a"]), cycle("x", &["b"])]).is_err());

        let mut bad_start = cycle("X", &["a"]);
        bad_start.initial_value = Some("b".into());
        assert!(normalize_modes(&[bad_start]).is_err());

        let mut boolean = cycle("Kite", &[]);
        boolean.kind = ModeKind::Boolean;
        boolean.initial_value = Some("true".into());
        assert!(normalize_modes(&[boolean.clone()]).is_ok());
        boolean.values = vec!["on".into()];
        assert!(normalize_modes(&[boolean]).is_err());

        let mut a = cycle("A", &["x"]);
        a.shortcut = Some("^f1".into());
        let mut b = cycle("B", &["y"]);
        b.shortcut = Some("^F1".into());
        assert!(normalize_modes(&[a.clone(), b]).is_err());
        a.shortcut = Some("ctrl f1".into());
        assert!(normalize_modes(&[a]).is_err());

        let mut stray = cycle("S", &["x"]);
        stray.gearset_mappings.insert("y".into(), "set".into());
        assert!(normalize_modes(&[stray]).is_err());
    }

    #[test]
    fn gearsets_need_distinct_names() {
        let g = |n: &str| GearsetInput { id: None, name: n.into(), description: None, tags: vec![], gear: None };
        let out = normalize_gearsets(&[g(" cure "), g("idle")]).unwrap();
        assert_eq!(out[0].name, "cure");
        assert!(out[0].gear.as_ref().unwrap().is_object());
        assert!(normalize_gearsets(&[g("cure"), g("CURE")]).is_err());
        assert!(normalize_gearsets(&[g("")]).is_err());
    }
}
