fn main() {
    // The update feed and its signing key are baked in at build time (see
    // src/selfupdate.rs); a change to either must rebuild the binary.
    println!("cargo:rerun-if-env-changed=GSL_UPDATE_URL");
    println!("cargo:rerun-if-env-changed=GSL_UPDATE_PUBLIC_KEY");
    tauri_build::build()
}
