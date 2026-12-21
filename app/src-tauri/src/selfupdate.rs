//! Self-update, driven by a static `version.json` on the latest GitHub release.
//!
//! The release workflow (`.github/workflows/app-release.yml`) attaches a
//! manifest to every release, and GitHub serves the newest published one at a
//! fixed address:
//!
//! ```text
//! https://github.com/<owner>/<repo>/releases/latest/download/version.json
//! ```
//!
//! ```json
//! {
//!   "version": "0.2.0",
//!   "minimumVersion": "0.1.5",
//!   "released": "2026-11-08",
//!   "notes": "What changed",
//!   "page": "https://github.com/<owner>/<repo>/releases/latest",
//!   "platforms": {
//!     "linux":         { "url": "…AppImage", "sha256": "…", "size": 123 },
//!     "windows":       { "url": "…portable.zip", "sha256": "…", "executable": "gearswaplab.exe" },
//!     "macos-aarch64": { "url": "…app.zip", "sha256": "…" }
//!   }
//! }
//! ```
//!
//! Rules (the same as toybox's launcher):
//! * An update is offered when `version` is newer than the running app (or
//!   merely different, with `allowDowngrade`, for pulling a bad release).
//! * Below `minimumVersion` the update is *required*: the UI says so loudly.
//!   Nothing is locked — your projects are yours either way.
//! * The build is picked by `"<os>-<arch>"`, then `"<os>"`.
//! * `sha256` is mandatory: the app never replaces itself with unverified bytes.
//! * The artifact is the raw executable / AppImage, or a zip holding it (found
//!   by `executable`, else the current file name). On macOS it is a zip of the
//!   `.app` bundle.
//!
//! The build is downloaded and staged in the background, then swapped in when
//! the user clicks "Restart" or, failing that, when the app exits.
//!
//! The feed address is baked in at build time from `GSL_UPDATE_URL` (CI sets it
//! to the repository it builds in), and can be overridden at run time with the
//! same variable for testing. With `GSL_UPDATE_PUBLIC_KEY` set at build time,
//! `version.json` must carry a valid Ed25519 signature in `version.json.sig`
//! (made by `tools/sign.py`); since the manifest holds each build's sha256,
//! that covers the builds too.

use std::cmp::Ordering;
use std::collections::BTreeMap;
use std::path::{Path, PathBuf};
use std::time::Duration;

use futures_util::StreamExt;
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};
use tauri::{AppHandle, Emitter, Manager};
use tokio::io::AsyncWriteExt;

use crate::error::{Error, Result};
use crate::state::AppState;

const EVENT: &str = "app://update";

const DEFAULT_FEED: &str = "https://github.com/danielkrainas/gearswaplab/releases/latest/download/version.json";

/// Where to look for updates: the run-time override, else what the build was
/// given, else this repository. Empty switches updates off.
pub fn feed_url() -> Option<String> {
    let url = std::env::var("GSL_UPDATE_URL")
        .ok()
        .or_else(|| option_env!("GSL_UPDATE_URL").map(str::to_string))
        .unwrap_or_else(|| DEFAULT_FEED.to_string());
    let url = url.trim().to_string();
    (!url.is_empty()).then_some(url)
}

fn public_key() -> Option<&'static str> {
    option_env!("GSL_UPDATE_PUBLIC_KEY").map(str::trim).filter(|k| !k.is_empty())
}

// ---------------------------------------------------------------- manifest

#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Manifest {
    pub version: String,
    #[serde(default)]
    pub minimum_version: Option<String>,
    #[serde(default)]
    pub released: Option<String>,
    #[serde(default)]
    pub notes: Option<String>,
    #[serde(default)]
    pub page: Option<String>,
    #[serde(default)]
    pub allow_downgrade: bool,
    #[serde(default)]
    pub platforms: BTreeMap<String, Artifact>,
}

#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Artifact {
    pub url: String,
    #[serde(default)]
    pub sha256: Option<String>,
    #[serde(default)]
    pub size: Option<u64>,
    /// Path of the executable inside a zip artifact.
    #[serde(default)]
    pub executable: Option<String>,
}

pub fn platform_keys() -> [String; 2] {
    let os = std::env::consts::OS;
    [format!("{os}-{}", std::env::consts::ARCH), os.to_string()]
}

impl Manifest {
    pub fn artifact(&self) -> Option<&Artifact> {
        platform_keys().iter().find_map(|k| self.platforms.get(k))
    }

    pub fn is_update_for(&self, current: &str) -> bool {
        match compare_versions(&self.version, current) {
            Ordering::Greater => true,
            Ordering::Less => self.allow_downgrade,
            Ordering::Equal => false,
        }
    }

    pub fn is_required_for(&self, current: &str) -> bool {
        self.minimum_version
            .as_deref()
            .filter(|m| !m.trim().is_empty())
            .is_some_and(|m| compare_versions(current, m) == Ordering::Less)
    }
}

/// Compare dotted versions ("1.2.10" > "1.2.9"), ignoring a leading "v" and
/// "+build" metadata. A pre-release ("1.0.0-beta.2") sorts before its release.
pub fn compare_versions(a: &str, b: &str) -> Ordering {
    fn split(v: &str) -> (Vec<&str>, Option<&str>) {
        let v = v.trim().trim_start_matches(['v', 'V']);
        let v = v.split('+').next().unwrap_or("");
        let (core, pre) = match v.split_once('-') {
            Some((c, p)) => (c, Some(p)),
            None => (v, None),
        };
        (core.split('.').collect(), pre)
    }
    fn part(a: &str, b: &str) -> Ordering {
        match (a.parse::<u64>(), b.parse::<u64>()) {
            (Ok(x), Ok(y)) => x.cmp(&y),
            (Ok(_), Err(_)) => Ordering::Less,
            (Err(_), Ok(_)) => Ordering::Greater,
            _ => a.cmp(b),
        }
    }
    let ((ca, pa), (cb, pb)) = (split(a), split(b));
    for i in 0..ca.len().max(cb.len()) {
        let o = part(ca.get(i).copied().unwrap_or("0"), cb.get(i).copied().unwrap_or("0"));
        if o != Ordering::Equal {
            return o;
        }
    }
    match (pa, pb) {
        (None, None) => Ordering::Equal,
        (None, Some(_)) => Ordering::Greater,
        (Some(_), None) => Ordering::Less,
        (Some(x), Some(y)) => {
            let (xs, ys): (Vec<_>, Vec<_>) = (x.split('.').collect(), y.split('.').collect());
            for i in 0..xs.len().max(ys.len()) {
                let o = match (xs.get(i), ys.get(i)) {
                    (Some(p), Some(q)) => part(p, q),
                    (Some(_), None) => Ordering::Greater,
                    (None, Some(_)) => Ordering::Less,
                    (None, None) => Ordering::Equal,
                };
                if o != Ordering::Equal {
                    return o;
                }
            }
            Ordering::Equal
        }
    }
}

// ---------------------------------------------------------------- state

#[derive(Debug, Clone, Copy, Serialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub enum Phase {
    /// No feed configured.
    Disabled,
    Idle,
    Checking,
    UpToDate,
    Available,
    Downloading,
    /// Downloaded, verified and staged; applied on restart / exit.
    Ready,
    Error,
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Status {
    pub phase: Phase,
    pub current: String,
    pub latest: Option<String>,
    pub released: Option<String>,
    pub notes: Option<String>,
    pub page: Option<String>,
    /// The running app is below minimumVersion.
    pub required: bool,
    /// Why this install can't update itself (no build for this platform, a
    /// read-only install location, a dev build…). The UI then links to `page`.
    pub blocked: Option<String>,
    pub downloaded: u64,
    pub total: Option<u64>,
    pub error: Option<String>,
    pub checked_at: Option<i64>,
    pub source: Option<String>,
}

/// What gets swapped in on apply.
#[derive(Debug, Clone)]
enum Staged {
    /// Replace the executable / AppImage at `target` with `file`.
    File { file: PathBuf, target: PathBuf },
    /// Replace the macOS bundle at `target` with the bundle at `bundle`.
    #[allow(dead_code)]
    Bundle { bundle: PathBuf, target: PathBuf },
}

pub struct Updater {
    status: Status,
    manifest: Option<(Manifest, reqwest::Url)>,
    staged: Option<(String, Staged)>,
}

impl Updater {
    pub fn new(current: String) -> Self {
        let source = feed_url();
        Updater {
            status: Status {
                phase: if source.is_some() { Phase::Idle } else { Phase::Disabled },
                current,
                latest: None,
                released: None,
                notes: None,
                page: None,
                required: false,
                blocked: None,
                downloaded: 0,
                total: None,
                error: None,
                checked_at: None,
                source,
            },
            manifest: None,
            staged: None,
        }
    }
}

fn st(app: &AppHandle) -> tauri::State<'_, AppState> {
    app.state::<AppState>()
}

fn with<T>(app: &AppHandle, f: impl FnOnce(&mut Updater) -> T) -> T {
    let state = st(app);
    let mut u = state.updater.lock().unwrap();
    let out = f(&mut u);
    let snapshot = u.status.clone();
    drop(u);
    let _ = app.emit(EVENT, &snapshot);
    out
}

pub fn status(app: &AppHandle) -> Status {
    st(app).updater.lock().unwrap().status.clone()
}

fn update_dir(app: &AppHandle) -> PathBuf {
    st(app).data_dir.join("update")
}

// ---------------------------------------------------------------- check / download

/// Fetch version.json, update the status and, if asked, download the build.
pub async fn check(app: &AppHandle, auto_download: bool) -> Result<Status> {
    let state = st(app);
    let guard = state.update_lock.lock().await;
    let Some(feed) = feed_url() else {
        with(app, |u| u.status.phase = Phase::Disabled);
        return Ok(status(app));
    };
    let url = reqwest::Url::parse(&feed).map_err(|e| Error::msg(format!("The update address is invalid: {e}")))?;

    with(app, |u| {
        if !matches!(u.status.phase, Phase::Ready | Phase::Downloading) {
            u.status.phase = Phase::Checking;
        }
        u.status.source = Some(feed.clone());
    });

    let fetched = async {
        let bytes = fetch(&state.client, &url).await?;
        match public_key() {
            Some(key) => {
                let sig = fetch(&state.client, &crate::signing::signature_url(&url)).await.map_err(|e| {
                    Error::msg(format!("The update isn't signed, so it won't be installed (couldn't get version.json.sig: {e})"))
                })?;
                verify_manifest(key, &bytes, &sig)?;
            }
            None => log::info!("updates aren't signature-checked (built without GSL_UPDATE_PUBLIC_KEY)"),
        }
        serde_json::from_slice::<Manifest>(&bytes).map_err(|e| Error::msg(format!("version.json is invalid: {e}")))
    }
    .await;

    let manifest = match fetched {
        Ok(m) => m,
        Err(e) => {
            with(app, |u| {
                if u.status.phase == Phase::Checking {
                    u.status.phase = Phase::Error;
                }
                u.status.error = Some(e.to_string());
                u.status.checked_at = Some(crate::db::now());
            });
            return Err(e);
        }
    };

    let current = status(app).current;
    let is_update = manifest.is_update_for(&current);
    let blocked = if is_update { why_blocked(&manifest) } else { None };
    let already_staged = with(app, |u| {
        let s = &mut u.status;
        s.latest = Some(manifest.version.clone());
        s.released = manifest.released.clone();
        s.notes = manifest.notes.clone();
        s.page = manifest.page.as_deref().and_then(|p| url.join(p).ok()).map(|u| u.to_string());
        s.required = is_update && manifest.is_required_for(&current);
        s.blocked = blocked.clone();
        s.error = None;
        s.checked_at = Some(crate::db::now());
        u.manifest = Some((manifest.clone(), url.clone()));
        // A newer manifest invalidates a build staged for another version.
        if u.staged.as_ref().is_some_and(|(v, _)| *v != manifest.version) || !is_update {
            u.staged = None;
        }
        let ready = u.staged.is_some();
        u.status.phase = if !is_update {
            Phase::UpToDate
        } else if ready {
            Phase::Ready
        } else {
            Phase::Available
        };
        ready
    });

    let required = status(app).required;
    if is_update && blocked.is_none() && !already_staged && (auto_download || required) {
        drop(guard);
        download(app).await?;
    }
    Ok(status(app))
}

async fn fetch(client: &reqwest::Client, url: &reqwest::Url) -> Result<Vec<u8>> {
    let resp = client.get(url.clone()).send().await?;
    if resp.status() == reqwest::StatusCode::NOT_FOUND {
        return Err(Error::msg("No release has been published yet."));
    }
    Ok(resp.error_for_status()?.bytes().await?.to_vec())
}

/// Check `manifest` against a base64 Ed25519 signature (`sig_file`, the
/// contents of version.json.sig) and `public_key` (base64).
pub fn verify_manifest(public_key: &str, manifest: &[u8], sig_file: &[u8]) -> Result<()> {
    use crate::signing::SigError;
    crate::signing::verify(public_key, manifest, sig_file).map_err(|e| match e {
        SigError::BadKey => Error::msg("The update signing key built into this app isn't valid (expected base64 of 32 bytes)."),
        SigError::BadSignatureFile => Error::msg("version.json.sig isn't a valid signature file."),
        SigError::Mismatch => {
            log::error!("version.json failed signature verification");
            Error::msg("The update failed its signature check, so it won't be installed. It may have been tampered with.")
        }
    })
}

/// Why the running app can't replace itself with this manifest's build.
fn why_blocked(m: &Manifest) -> Option<String> {
    if m.artifact().is_none() {
        return Some(format!("No build is published for {}.", platform_keys()[0]));
    }
    target().err().map(|e| e.to_string())
}

pub async fn download(app: &AppHandle) -> Result<()> {
    let state = st(app);
    let _guard = state.update_lock.lock().await;
    let (manifest, base) =
        state.updater.lock().unwrap().manifest.clone().ok_or_else(|| Error::msg("Check for updates first."))?;
    if let Some(b) = why_blocked(&manifest) {
        return Err(Error::msg(b));
    }
    let art = manifest.artifact().cloned().ok_or_else(|| Error::msg("No build for this platform."))?;
    let expected = art
        .sha256
        .clone()
        .filter(|s| !s.trim().is_empty())
        .ok_or_else(|| Error::msg("The update has no sha256 in version.json, so it can't be verified."))?;
    let src = base.join(&art.url).map_err(|e| Error::msg(format!("The update's download address is invalid: {e}")))?;

    let dir = update_dir(app);
    let _ = tokio::fs::remove_dir_all(&dir).await;
    tokio::fs::create_dir_all(&dir).await?;
    let part = dir.join("download.part");

    with(app, |u| {
        u.status.phase = Phase::Downloading;
        u.status.downloaded = 0;
        u.status.total = art.size;
        u.status.error = None;
    });

    let res = async {
        let digest = download_to(app, &state.client, &src, &part).await?;
        if !expected.trim().eq_ignore_ascii_case(&digest) {
            return Err(Error::msg("The update failed its integrity check (sha256 mismatch)."));
        }
        let (dir, part, exe) = (dir.clone(), part.clone(), art.executable.clone());
        tokio::task::spawn_blocking(move || stage(&dir, &part, exe.as_deref(), target()?))
            .await
            .map_err(|e| Error::msg(e.to_string()))?
    }
    .await;

    match res {
        Ok(staged) => {
            log::info!("update {} downloaded; it installs on restart", manifest.version);
            with(app, |u| {
                u.staged = Some((manifest.version.clone(), staged));
                u.status.phase = Phase::Ready;
            });
            Ok(())
        }
        Err(e) => {
            log::error!("downloading update {} failed: {e}", manifest.version);
            let _ = tokio::fs::remove_dir_all(&dir).await;
            with(app, |u| {
                u.status.phase = Phase::Error;
                u.status.error = Some(e.to_string());
            });
            Err(e)
        }
    }
}

/// Stream `url` into `dest`, reporting progress. Returns the hex sha256.
async fn download_to(app: &AppHandle, client: &reqwest::Client, url: &reqwest::Url, dest: &Path) -> Result<String> {
    let resp = client.get(url.clone()).send().await?.error_for_status()?;
    if let Some(total) = resp.content_length() {
        with(app, |u| u.status.total = Some(total));
    }
    let mut file = tokio::fs::File::create(dest).await?;
    let mut hasher = Sha256::new();
    let mut stream = resp.bytes_stream();
    let mut last = std::time::Instant::now();
    while let Some(chunk) = stream.next().await {
        let chunk = chunk.map_err(|e| Error::msg(format!("The download was interrupted ({e}). Try again.")))?;
        hasher.update(&chunk);
        file.write_all(&chunk).await?;
        st(app).updater.lock().unwrap().status.downloaded += chunk.len() as u64;
        if last.elapsed() >= Duration::from_millis(150) {
            last = std::time::Instant::now();
            with(app, |_| {});
        }
    }
    file.flush().await?;
    file.sync_all().await.ok();
    with(app, |_| {});
    Ok(hex::encode(hasher.finalize()))
}

fn is_zip(path: &Path) -> bool {
    use std::io::Read;
    let mut magic = [0u8; 4];
    std::fs::File::open(path).and_then(|mut f| f.read_exact(&mut magic)).is_ok() && magic == *b"PK\x03\x04"
}

/// Unpack a zip into `dest`, refusing entries that would land outside it.
fn extract(zip_path: &Path, dest: &Path) -> Result<()> {
    let mut archive = zip::ZipArchive::new(std::io::BufReader::new(std::fs::File::open(zip_path)?))?;
    std::fs::create_dir_all(dest)?;
    for i in 0..archive.len() {
        let mut entry = archive.by_index(i)?;
        // enclosed_name() rejects absolute paths and `..` traversal (zip-slip).
        let Some(rel) = entry.enclosed_name() else { continue };
        let out = dest.join(rel);
        if entry.is_dir() {
            std::fs::create_dir_all(&out)?;
            continue;
        }
        if let Some(parent) = out.parent() {
            std::fs::create_dir_all(parent)?;
        }
        let mode = entry.unix_mode();

        #[cfg(unix)]
        if mode.is_some_and(|m| m & 0o170000 == 0o120000) {
            // Symlink (common inside macOS .app bundles).
            use std::io::Read;
            let mut link = String::new();
            entry.read_to_string(&mut link)?;
            if !Path::new(&link).is_absolute() {
                let _ = std::fs::remove_file(&out);
                std::os::unix::fs::symlink(&link, &out)?;
            }
            continue;
        }

        let mut f = std::fs::File::create(&out)?;
        std::io::copy(&mut entry, &mut f)?;
        drop(f);

        #[cfg(unix)]
        if let Some(m) = mode {
            use std::os::unix::fs::PermissionsExt;
            std::fs::set_permissions(&out, std::fs::Permissions::from_mode((m & 0o777) | 0o600))?;
        }
        #[cfg(not(unix))]
        let _ = mode;
    }
    Ok(())
}

/// Turn the verified download into something ready to swap in.
fn stage(dir: &Path, download: &Path, executable: Option<&str>, target: Target) -> Result<Staged> {
    let zipped = is_zip(download);
    let extracted = dir.join("staged");
    if zipped {
        extract(download, &extracted)?;
    }

    // Look in the root of the zip and inside a single wrapping folder.
    let find = |pred: &dyn Fn(&Path) -> bool| -> Option<PathBuf> {
        let mut roots = vec![extracted.clone()];
        if let Ok(rd) = std::fs::read_dir(&extracted) {
            roots.extend(rd.flatten().map(|e| e.path()).filter(|p| p.is_dir()));
        }
        roots.into_iter().find_map(|r| std::fs::read_dir(&r).ok()?.flatten().map(|e| e.path()).find(|p| pred(p)))
    };

    match target {
        Target::Bundle(app) => {
            if !zipped {
                return Err(Error::msg("macOS updates must be a zip containing the .app bundle."));
            }
            let bundle = find(&|p: &Path| p.is_dir() && p.extension().is_some_and(|e| e == "app"))
                .ok_or_else(|| Error::msg("The update zip doesn't contain a .app bundle."))?;
            Ok(Staged::Bundle { bundle, target: app })
        }
        Target::File(target) => {
            let file = if zipped {
                let name = executable
                    .map(str::to_string)
                    .or_else(|| target.file_name().map(|n| n.to_string_lossy().to_string()))
                    .unwrap_or_default();
                let direct = extracted.join(&name);
                if direct.is_file() {
                    direct
                } else {
                    let base = Path::new(&name).file_name().map(|n| n.to_os_string()).unwrap_or_default();
                    find(&|p: &Path| p.is_file() && p.file_name() == Some(base.as_os_str()))
                        .ok_or_else(|| Error::msg(format!("\"{name}\" was not found inside the update zip.")))?
                }
            } else {
                let f = dir.join("app.bin");
                std::fs::rename(download, &f)?;
                f
            };
            #[cfg(unix)]
            {
                use std::os::unix::fs::PermissionsExt;
                std::fs::set_permissions(&file, std::fs::Permissions::from_mode(0o755))?;
            }
            Ok(Staged::File { file, target })
        }
    }
}

// ---------------------------------------------------------------- applying

enum Target {
    File(PathBuf),
    #[allow(dead_code)]
    Bundle(PathBuf),
}

/// What on disk is "the app" for this install, if we may replace it.
fn target() -> Result<Target> {
    if cfg!(debug_assertions) && std::env::var("GSL_ALLOW_SELF_UPDATE").as_deref() != Ok("1") {
        return Err(Error::msg("Development builds don't update themselves (set GSL_ALLOW_SELF_UPDATE=1 to test)."));
    }
    let exe = std::env::current_exe()?;
    let exe = std::fs::canonicalize(&exe).unwrap_or(exe);

    #[allow(unused_mut)]
    let mut t = Target::File(exe.clone());
    #[cfg(target_os = "linux")]
    if let Some(p) = std::env::var_os("APPIMAGE").filter(|p| !p.is_empty()) {
        t = Target::File(PathBuf::from(p));
    }
    #[cfg(target_os = "macos")]
    if let Some(app) = exe.ancestors().find(|p| p.extension().is_some_and(|e| e == "app")) {
        t = Target::Bundle(app.to_path_buf());
    }

    let path = match &t {
        Target::File(p) | Target::Bundle(p) => p,
    };
    let dir = path.parent().ok_or_else(|| Error::msg("Can't locate the app's folder."))?;
    let probe = dir.join(format!(".gearswaplab-write-test-{}", std::process::id()));
    match std::fs::write(&probe, b"") {
        Ok(()) => {
            let _ = std::fs::remove_file(&probe);
            Ok(t)
        }
        Err(_) => Err(Error::msg(format!(
            "Gearswap Lab is installed in a protected folder ({}), so it can't update itself. Download the new version from the release page instead.",
            dir.display()
        ))),
    }
}

/// Swap the staged build into place. The running process keeps working from
/// the old (unlinked/renamed) files until it exits.
fn swap(staged: &Staged) -> Result<PathBuf> {
    match staged {
        Staged::File { file, target } => {
            #[cfg(windows)]
            {
                self_replace::self_replace(file).map_err(|e| Error::msg(format!("Couldn't replace the app: {e}")))?;
                let _ = target;
            }
            #[cfg(not(windows))]
            {
                // Copy next to the target first (the staging dir may be on
                // another filesystem), then rename over it atomically.
                let name = target.file_name().map(|n| n.to_string_lossy().to_string()).unwrap_or_default();
                let tmp = target.with_file_name(format!(".{name}.new"));
                // fs::copy carries over the staged file's 0755 mode.
                std::fs::copy(file, &tmp)?;
                std::fs::rename(&tmp, target).inspect_err(|_| {
                    let _ = std::fs::remove_file(&tmp);
                })?;
            }
            Ok(target.clone())
        }
        Staged::Bundle { bundle, target } => {
            let name = target.file_name().map(|n| n.to_string_lossy().to_string()).unwrap_or_default();
            let new = target.with_file_name(format!(".{name}.new"));
            let old = target.with_file_name(format!(".{name}.old"));
            let _ = std::fs::remove_dir_all(&new);
            let _ = std::fs::remove_dir_all(&old);
            if std::fs::rename(bundle, &new).is_err() {
                copy_dir(bundle, &new)?;
            }
            std::fs::rename(target, &old)?;
            if let Err(e) = std::fs::rename(&new, target) {
                let _ = std::fs::rename(&old, target);
                return Err(e.into());
            }
            let _ = std::fs::remove_dir_all(&old);
            Ok(target.clone())
        }
    }
}

fn copy_dir(from: &Path, to: &Path) -> Result<()> {
    std::fs::create_dir_all(to)?;
    for e in std::fs::read_dir(from)?.flatten() {
        let (src, dst) = (e.path(), to.join(e.file_name()));
        let ft = e.file_type()?;
        if ft.is_dir() {
            copy_dir(&src, &dst)?;
        } else if ft.is_symlink() {
            #[cfg(unix)]
            std::os::unix::fs::symlink(std::fs::read_link(&src)?, &dst)?;
        } else {
            std::fs::copy(&src, &dst)?;
        }
    }
    Ok(())
}

fn take_staged(app: &AppHandle) -> Option<Staged> {
    st(app).updater.lock().unwrap().staged.take().map(|(_, s)| s)
}

/// Apply the staged update and relaunch.
pub fn apply_and_restart(app: &AppHandle) -> Result<()> {
    let staged = take_staged(app).ok_or_else(|| Error::msg("No update is ready to install."))?;
    let target = match swap(&staged) {
        Ok(t) => t,
        Err(e) => {
            with(app, |u| {
                u.status.phase = Phase::Error;
                u.status.error = Some(e.to_string());
            });
            return Err(e);
        }
    };
    let _ = std::fs::remove_dir_all(update_dir(app));

    let mut cmd = if matches!(staged, Staged::Bundle { .. }) {
        let mut c = std::process::Command::new("open");
        c.arg("-n").arg(&target);
        c
    } else {
        let mut c = std::process::Command::new(&target);
        c.args(std::env::args_os().skip(1));
        c
    };
    // Variables the AppImage runtime set for *this* process.
    for v in ["APPDIR", "APPIMAGE", "ARGV0", "OWD"] {
        cmd.env_remove(v);
    }
    // Let go of the single-instance lock first, or the new process would just
    // hand its arguments to this one and quit.
    #[cfg(desktop)]
    tauri_plugin_single_instance::destroy(app);
    cmd.spawn().map_err(|e| Error::msg(format!("Updated, but couldn't restart the app: {e}")))?;
    app.exit(0);
    Ok(())
}

/// Called as the app exits: install a staged update silently.
pub fn apply_on_exit(app: &AppHandle) {
    if let Some(staged) = take_staged(app) {
        match swap(&staged) {
            Ok(_) => {
                let _ = std::fs::remove_dir_all(update_dir(app));
            }
            Err(e) => log::warn!("update on exit failed: {e}"),
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    use crate::signing::tests::{MSG, PUB, SIG};

    #[test]
    fn verifies_signed_manifests() {
        verify_manifest(PUB, MSG, format!("{SIG}\n").as_bytes()).unwrap();
        verify_manifest(PUB, MSG, format!("# comment\n{SIG}").as_bytes()).unwrap();
        let tampered = b"{\"version\":\"9.9.8\"}\n";
        assert!(verify_manifest(PUB, tampered, SIG.as_bytes()).unwrap_err().to_string().contains("signature check"));
        assert!(verify_manifest(PUB, MSG, b"not base64").is_err());
        assert!(verify_manifest("AAAA", MSG, SIG.as_bytes()).unwrap_err().to_string().contains("signing key"));
    }

    fn tmpdir(name: &str) -> PathBuf {
        let d = std::env::temp_dir().join(format!("gsl-su-{name}-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&d);
        std::fs::create_dir_all(&d).unwrap();
        d
    }

    #[test]
    fn stages_raw_binary_and_swaps_it_in() {
        let root = tmpdir("raw");
        let target = root.join("install/gearswaplab");
        std::fs::create_dir_all(target.parent().unwrap()).unwrap();
        std::fs::write(&target, "old").unwrap();
        let dl = root.join("upd");
        std::fs::create_dir_all(&dl).unwrap();
        std::fs::write(dl.join("download.part"), "new build").unwrap();

        let staged = stage(&dl, &dl.join("download.part"), None, Target::File(target.clone())).unwrap();
        assert_eq!(std::fs::read_to_string(&target).unwrap(), "old", "staging must not touch the install");
        assert_eq!(swap(&staged).unwrap(), target);
        assert_eq!(std::fs::read_to_string(&target).unwrap(), "new build");
        assert_eq!(std::fs::read_dir(target.parent().unwrap()).unwrap().count(), 1, "no temp files left");
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            assert!(std::fs::metadata(&target).unwrap().permissions().mode() & 0o111 != 0);
        }
        let _ = std::fs::remove_dir_all(&root);
    }

    #[test]
    fn stages_executable_from_wrapped_zip() {
        use std::io::Write;
        let root = tmpdir("zip");
        let target = root.join("gearswaplab");
        std::fs::write(&target, "old").unwrap();
        let dl = root.join("upd");
        std::fs::create_dir_all(&dl).unwrap();
        let zp = dl.join("download.part");
        let mut z = zip::ZipWriter::new(std::fs::File::create(&zp).unwrap());
        z.start_file("Gearswap Lab-0.2.0/README.txt", zip::write::SimpleFileOptions::default()).unwrap();
        z.start_file("Gearswap Lab-0.2.0/gearswaplab", zip::write::SimpleFileOptions::default()).unwrap();
        z.write_all(b"zipped build").unwrap();
        z.finish().unwrap();

        let staged = stage(&dl, &zp, None, Target::File(target.clone())).unwrap();
        swap(&staged).unwrap();
        assert_eq!(std::fs::read_to_string(&target).unwrap(), "zipped build");

        let err = stage(&dl, &zp, Some("Other.exe"), Target::File(target.clone())).unwrap_err();
        assert!(err.to_string().contains("Other.exe"));
        let _ = std::fs::remove_dir_all(&root);
    }

    #[test]
    fn swaps_app_bundle() {
        let root = tmpdir("bundle");
        let app = root.join("Gearswap Lab.app");
        std::fs::create_dir_all(app.join("Contents/MacOS")).unwrap();
        std::fs::write(app.join("Contents/MacOS/gearswaplab"), "old").unwrap();
        let new = root.join("staged/Gearswap Lab.app");
        std::fs::create_dir_all(new.join("Contents/MacOS")).unwrap();
        std::fs::write(new.join("Contents/MacOS/gearswaplab"), "new").unwrap();
        swap(&Staged::Bundle { bundle: new, target: app.clone() }).unwrap();
        assert_eq!(std::fs::read_to_string(app.join("Contents/MacOS/gearswaplab")).unwrap(), "new");
        assert!(!root.join(".Gearswap Lab.app.old").exists());
        let _ = std::fs::remove_dir_all(&root);
    }

    #[test]
    fn version_ordering() {
        use Ordering::*;
        let cases = [
            ("0.2.0", "0.1.0", Greater),
            ("0.1.10", "0.1.9", Greater),
            ("v1.0", "1.0.0", Equal),
            ("1.0.0", "1.0.0-beta.2", Greater),
            ("1.0.0-beta.10", "1.0.0-beta.2", Greater),
            ("1.0.0-alpha", "1.0.0-beta", Less),
            ("1.0.0+build5", "1.0.0", Equal),
        ];
        for (a, b, want) in cases {
            assert_eq!(compare_versions(a, b), want, "{a} vs {b}");
        }
    }

    fn manifest(json: &str) -> Manifest {
        serde_json::from_str(json).unwrap()
    }

    #[test]
    fn update_and_required_rules() {
        let m = manifest(r#"{"version":"0.3.0","minimumVersion":"0.2.0"}"#);
        assert!(m.is_update_for("0.1.0") && m.is_required_for("0.1.0"));
        assert!(m.is_update_for("0.2.5") && !m.is_required_for("0.2.5"));
        assert!(!m.is_update_for("0.3.0"));
        assert!(!m.is_update_for("0.4.0"), "never downgrade by default");
        assert!(manifest(r#"{"version":"0.3.0","allowDowngrade":true}"#).is_update_for("0.4.0"));
    }

    #[test]
    fn picks_most_specific_platform() {
        let [specific, os] = platform_keys();
        let m = manifest(&format!(
            r#"{{"version":"1","platforms":{{"{os}":{{"url":"generic"}},"{specific}":{{"url":"specific"}}}}}}"#
        ));
        assert_eq!(m.artifact().unwrap().url, "specific");
        let m = manifest(&format!(r#"{{"version":"1","platforms":{{"{os}":{{"url":"generic"}}}}}}"#));
        assert_eq!(m.artifact().unwrap().url, "generic");
        assert!(manifest(r#"{"version":"1","platforms":{"plan9":{"url":"x"}}}"#).artifact().is_none());
    }

    #[test]
    fn relative_artifact_urls_resolve_against_the_feed() {
        let base = reqwest::Url::parse("https://github.com/o/r/releases/latest/download/version.json").unwrap();
        assert_eq!(
            base.join("Gearswap.Lab.AppImage").unwrap().as_str(),
            "https://github.com/o/r/releases/latest/download/Gearswap.Lab.AppImage"
        );
        assert_eq!(base.join("https://cdn.example/x.zip").unwrap().as_str(), "https://cdn.example/x.zip");
    }
}
