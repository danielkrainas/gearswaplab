import { invoke } from '@tauri-apps/api/core'
import { listen, type UnlistenFn } from '@tauri-apps/api/event'

/**
 * The bridge to the Rust side of the app.
 *
 * The web version talked to a Go service through a client generated from its
 * OpenAPI document. Here the "service" is the app's own process, reached with
 * Tauri's `invoke`, and this module is the contract: one typed function per
 * command in `src-tauri/src/commands.rs`. Field names are snake_case on both
 * sides, the way the web API spelled them, so the editor code that grew up
 * against that API reads these records unchanged.
 */

export interface FrameworkRef {
  id: string
  version: string
}

export interface FrameworkTarget extends FrameworkRef {
  name: string
  supports: Record<string, boolean>
}

export interface Project {
  id: string
  name: string
  description: string | null
  job: string | null
  tags: string[]
  framework: FrameworkRef
  /** The file name to export as, when one was chosen. */
  lua_file_name: string | null
  version: number
  /** Present when the project was read whole; listings leave it out. */
  tree?: unknown
  mode_count: number
  gearset_count: number
  duplicated_from: string | null
  /** Milliseconds since the epoch, like every timestamp here. */
  created_at: number
  updated_at: number
  last_exported_at: number | null
  last_export_path: string | null
}

export interface ProjectVersion {
  version: number
  reason: string | null
  created_at: number
  /** A copy was kept with this version, so it can be put back. */
  restorable: boolean
}

export type ModeKind = 'boolean' | 'cycle'

export interface Mode {
  id: string
  name: string
  description: string | null
  kind: ModeKind
  values: string[]
  initial_value: string | null
  shortcut: string | null
  gearset_mappings: Record<string, string>
}

export interface NamedGearset {
  id: string
  name: string
  description: string | null
  tags: string[]
  gear: unknown
  created_at: number
  updated_at: number
}

export interface ProjectDocument {
  project: Project
  modes: Mode[]
  gearsets: NamedGearset[]
}

export interface NewProject {
  name: string
  description?: string
  job?: string
  tags?: string[]
  framework: FrameworkRef
}

export interface ModeInput {
  name: string
  description?: string
  kind: ModeKind
  values?: string[]
  initial_value?: string
  shortcut?: string
  gearset_mappings?: Record<string, string>
}

export interface GearsetInput {
  id?: string
  name: string
  description?: string
  tags?: string[]
  gear?: unknown
}

export interface SaveProject {
  /** The version the editor loaded; a save against anything else is refused. */
  base_version: number
  name: string
  description?: string
  job?: string
  tags: string[]
  lua_file_name?: string
  /** The framework to write the Lua for; left out, it stays as it was. */
  framework?: FrameworkRef
  tree: unknown
  modes: ModeInput[]
  gearsets: GearsetInput[]
  reason?: string
}

/**
 * A piece of a flow saved on its own, with the gear sets and modes it names.
 * A flow recipe is whole stacks; a gear recipe is one fragment of gear.
 */
export interface Recipe {
  name: string
  description?: string | null
  author?: string | null
  job?: string | null
  tags: string[]
  framework: FrameworkRef
  kind: 'flow' | 'gear'
  /** Flow recipes: a tree holding only the recipe's stacks. */
  tree?: unknown
  /** Gear recipes: one gear expression. */
  gear?: unknown
  gearsets: GearsetInput[]
  modes: ModeInput[]
}

export interface RecipeFile {
  format: 'gearswaplab.recipe'
  format_version: number
  exported_at: number
  app_version: string
  recipe: Recipe
}

export type CatalogItemKind = 'recipe' | 'project'

export interface CatalogItem {
  /** The entry's place in its catalog, which is how it is asked for. */
  index: number
  kind: CatalogItemKind
  name: string
  description: string | null
  author: string | null
  job: string | null
  tags: string[]
  /** Where its file is, worked out from the catalog; absent with a problem. */
  location: string | null
  problem: string | null
}

export interface Catalog {
  id: string
  /** The address or path it was added from. */
  source: string
  name: string
  description: string | null
  author: string | null
  homepage: string | null
  added_at: number
  refreshed_at: number
  /** The starter catalog that comes with the app. */
  starter: boolean
  /** The user's own recipes, saved from the editor. */
  mine: boolean
  items: CatalogItem[]
  /** Entries this version of the app could not read. */
  skipped: number
}

export interface Settings {
  gearswap_dir: string | null
  check_updates: boolean
  auto_download_updates: boolean
  theme: 'system' | 'light' | 'dark'
  /** Run the MCP server for the user's own agents. */
  mcp_enabled: boolean
  /** Let agents change projects, not only read them. */
  mcp_allow_writes: boolean
  mcp_port: number
}

/** One thing an agent did, newest first. */
export interface AgentActivity {
  at: number
  client: string
  tool: string
  ok: boolean
  detail: string
}

/** The MCP server, as Settings shows it. */
export interface AgentServer {
  enabled: boolean
  allow_writes: boolean
  running: boolean
  port: number
  url: string
  error: string | null
  token: string
  /** What an MCP client runs for the stdio relay. */
  command: string
  clients: string[]
  activity: AgentActivity[]
}

/** A project changed somewhere other than this page: an agent, usually. */
export interface ProjectChange {
  project_id: string
  version: number
  name: string
  /** The agent that made the change; absent when it was the app itself. */
  by: string | null
}

export interface AppInfo {
  version: string
  data_dir: string
  db_path: string
  os: string
  arch: string
  frameworks: FrameworkTarget[]
}

export type ExportDestination = 'gearswap_dir' | 'last' | 'choose'

export interface ExportOutcome {
  /** Where the file went; absent when the dialog was dismissed. */
  path?: string | null
  /** The file is already there: ask before writing over it. */
  exists?: string | null
}

export type UpdatePhase =
  | 'disabled'
  | 'idle'
  | 'checking'
  | 'upToDate'
  | 'available'
  | 'downloading'
  | 'ready'
  | 'error'

export interface UpdateStatus {
  phase: UpdatePhase
  current: string
  latest: string | null
  released: string | null
  notes: string | null
  page: string | null
  required: boolean
  blocked: string | null
  downloaded: number
  total: number | null
  error: string | null
  checkedAt: number | null
  source: string | null
}

/** What a failed command carries across the bridge. */
export interface BackendError {
  code: 'not_found' | 'invalid' | 'conflict' | 'internal'
  message: string
}

/** Turns whatever a command failed with into a message worth showing. */
export function errorMessage(error: unknown, fallback = 'Something went wrong'): string {
  if (typeof error === 'string' && error !== '') {
    return error
  }
  if (typeof error === 'object' && error !== null) {
    const message = (error as Partial<BackendError>).message
    if (typeof message === 'string' && message !== '') {
      return message
    }
  }
  if (error instanceof Error && error.message !== '') {
    return error.message
  }
  return fallback
}

export function errorCode(error: unknown): BackendError['code'] | undefined {
  if (typeof error === 'object' && error !== null) {
    return (error as Partial<BackendError>).code
  }
  return undefined
}

export const backend = {
  appInfo: () => invoke<AppInfo>('app_info'),

  listProjects: () => invoke<Project[]>('list_projects'),
  getProject: (id: string) => invoke<ProjectDocument>('get_project', { id }),
  projectHistory: (id: string) => invoke<ProjectVersion[]>('project_history', { id }),
  createProject: (input: NewProject) => invoke<Project>('create_project', { input }),
  saveProject: (id: string, input: SaveProject) => invoke<ProjectDocument>('save_project', { id, input }),
  deleteProject: (id: string) => invoke<void>('delete_project', { id }),
  duplicateProject: (id: string, name?: string) =>
    invoke<Project>('duplicate_project', { id, name: name ?? null }),
  /** Where GearSwap would find SnugSwap for the chosen data folder, or null. */
  findSnugswap: () => invoke<string | null>('find_snugswap'),
  setVersionNote: (id: string, version: number, reason: string) =>
    invoke<void>('set_version_note', { id, version, reason }),
  restoreVersion: (id: string, version: number) => invoke<ProjectDocument>('restore_version', { id, version }),
  onProjectChanged: (handler: (change: ProjectChange) => void): Promise<UnlistenFn> =>
    listen<ProjectChange>('app://project-changed', (event) => handler(event.payload)),

  agentServer: () => invoke<AgentServer>('mcp_status'),
  newAgentToken: () => invoke<AgentServer>('mcp_regenerate_token'),
  setEditing: (projectId: string | null) => invoke<void>('mcp_set_editing', { projectId }),
  onAgentServer: (handler: (server: AgentServer) => void): Promise<UnlistenFn> =>
    listen<AgentServer>('app://mcp', (event) => handler(event.payload)),

  getSettings: () => invoke<Settings>('get_settings'),
  updateSettings: (settings: Settings) => invoke<Settings>('update_settings', { settings }),
  chooseFolder: (start?: string | null) => invoke<string | null>('choose_folder', { start: start ?? null }),

  exportLua: (args: {
    projectId: string
    fileName: string
    contents: string
    destination: ExportDestination
    overwrite?: boolean
  }) =>
    invoke<ExportOutcome>('export_lua', {
      projectId: args.projectId,
      fileName: args.fileName,
      contents: args.contents,
      destination: args.destination,
      overwrite: args.overwrite ?? false,
    }),
  exportProjectFile: (id: string) => invoke<string | null>('export_project_file', { id }),
  importProjectFile: () => invoke<Project | null>('import_project_file'),

  saveRecipeFile: (recipe: Recipe) => invoke<string | null>('save_recipe_file', { recipe }),
  saveMyRecipe: (recipe: Recipe) => invoke<Catalog>('save_my_recipe', { recipe }),
  openRecipeFile: () => invoke<RecipeFile | null>('open_recipe_file'),
  listCatalogs: () => invoke<Catalog[]>('list_catalogs'),
  /** Without a source, asks the user to pick a catalog file. */
  addCatalog: (source?: string) => invoke<Catalog | null>('add_catalog', { source: source ?? null }),
  refreshCatalog: (id: string) => invoke<Catalog>('refresh_catalog', { id }),
  removeCatalog: (id: string) => invoke<void>('remove_catalog', { id }),
  addStarterCatalog: () => invoke<Catalog>('add_starter_catalog'),
  catalogRecipe: (id: string, index: number) => invoke<RecipeFile>('catalog_recipe', { id, index }),
  catalogProject: (id: string, index: number) => invoke<Project>('catalog_project', { id, index }),

  updateStatus: () => invoke<UpdateStatus>('update_status'),
  updateCheck: () => invoke<UpdateStatus>('update_check'),
  updateDownload: () => invoke<UpdateStatus>('update_download'),
  updateRestart: () => invoke<void>('update_restart'),
  onUpdate: (handler: (status: UpdateStatus) => void): Promise<UnlistenFn> =>
    listen<UpdateStatus>('app://update', (event) => handler(event.payload)),
}

/** The jobs a GearSwap file is usually written for, offered as suggestions. */
export const JOBS = [
  'WAR', 'MNK', 'WHM', 'BLM', 'RDM', 'THF', 'PLD', 'DRK', 'BST', 'BRD', 'RNG',
  'SAM', 'NIN', 'DRG', 'SMN', 'BLU', 'COR', 'PUP', 'DNC', 'SCH', 'GEO', 'RUN',
]

/** The limits the Rust side enforces, so forms stop where it would. */
export const LIMITS = {
  name: 120,
  tags: 10,
  tag: 32,
  reason: 500,
  fileName: 120,
}

/** "2 minutes ago", "yesterday", "12 Mar" — when something was touched. */
export function relativeTime(ms: number): string {
  const seconds = Math.round((Date.now() - ms) / 1000)
  if (seconds < 45) return 'just now'
  const minutes = Math.round(seconds / 60)
  if (minutes < 60) return `${minutes} min ago`
  const hours = Math.round(minutes / 60)
  if (hours < 24) return `${hours} h ago`
  const days = Math.round(hours / 24)
  if (days === 1) return 'yesterday'
  if (days < 7) return `${days} days ago`
  return new Date(ms).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
}

export function splitList(values: string): string[] {
  return values
    .split(',')
    .map((value) => value.trim())
    .filter((value) => value !== '')
}
