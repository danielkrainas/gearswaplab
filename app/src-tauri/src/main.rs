// Prevents an additional console window on Windows in release builds.
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

fn main() {
    // `gearswaplab mcp` is the stdio relay an MCP client starts; it never
    // opens a window, and never hands over to the window that is open.
    if std::env::args_os().nth(1).is_some_and(|a| a == "mcp") {
        std::process::exit(gearswaplab_lib::mcp_stdio());
    }
    gearswaplab_lib::run()
}
