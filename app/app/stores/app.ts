import { defineStore } from 'pinia'

import {
  backend,
  errorMessage,
  type AgentServer,
  type AppInfo,
  type Catalog,
  type Project,
  type ProjectChange,
  type Settings,
  type UpdateStatus,
} from '~/lib/backend'

/**
 * What the whole window shares: who the app is (version, data folder), the
 * user's settings, the project list the sidebar and home page both read, the
 * updater's progress, and the short-lived notices in the corner.
 */

export interface Toast {
  id: number
  kind: 'success' | 'danger' | 'info'
  message: string
  /** A follow-up the toast offers, such as "Add a note". */
  action?: { label: string; run: () => void }
}

let toastIds = 0

export const useAppStore = defineStore('app', {
  state: () => ({
    info: null as AppInfo | null,
    settings: null as Settings | null,
    projects: [] as Project[],
    projectsLoaded: false,
    projectsError: '',
    update: null as UpdateStatus | null,
    toasts: [] as Toast[],
    /** The saved version the note dialog is open for, if any. */
    noting: null as { projectId: string; projectName?: string; version: number } | null,
    /** Bumped when a project's history changes outside its page, so it reloads. */
    historyChanged: 0,
    /** Set by the editor while it holds unsaved work, so leaving can ask. */
    unsavedWork: false,
    agents: null as AgentServer | null,
    /**
     * The last project changed from outside the page that shows it — by an
     * agent, mostly. Pages that show that project watch this to catch up.
     */
    projectChange: null as (ProjectChange & { at: number }) | null,
    /** Catalogs the user added, as last fetched. */
    catalogs: [] as Catalog[],
    catalogsLoaded: false,
    /**
     * Where GearSwap would find SnugSwap, as last checked: a path, null when
     * it isn't there, or undefined before any check or with no data folder.
     */
    snugswapAt: undefined as string | null | undefined,
  }),

  getters: {
    recent: (state) => state.projects.slice(0, 6),
    frameworks: (state) => state.info?.frameworks ?? [],
    /** Something worth showing in the sidebar about the next version. */
    updateWorthShowing: (state) =>
      !!state.update && ['available', 'downloading', 'ready'].includes(state.update.phase),
  },

  actions: {
    async boot() {
      const [info, settings, update] = await Promise.all([
        backend.appInfo(),
        backend.getSettings(),
        backend.updateStatus(),
      ])
      this.info = info
      this.settings = settings
      this.update = update
      applyTheme(settings.theme)
      await backend.onUpdate((status) => (this.update = status))
      await backend.onAgentServer((server) => (this.agents = server))
      await backend.onProjectChanged((change) => {
        this.projectChange = { ...change, at: Date.now() }
        this.refreshProjects()
        if (change.by) {
          this.toast(`${change.by} updated ${change.name}.`, 'info', 5000)
        }
      })
      this.agents = await backend.agentServer()
      await this.refreshProjects()
      await this.checkSnugswap()
    },

    /** Looks again for SnugSwap beside the data folder; cheap, so asked often. */
    async checkSnugswap() {
      if (!this.settings?.gearswap_dir) {
        this.snugswapAt = undefined
        return
      }
      try {
        this.snugswapAt = await backend.findSnugswap()
      } catch {
        this.snugswapAt = undefined
      }
    },

    async loadCatalogs() {
      try {
        this.catalogs = await backend.listCatalogs()
      } catch (error) {
        this.toast(errorMessage(error, 'Could not read your catalogs'), 'danger')
      } finally {
        this.catalogsLoaded = true
      }
    },

    /** A catalog added or fetched again, in its place in the list. */
    keepCatalog(catalog: Catalog) {
      const at = this.catalogs.findIndex((entry) => entry.id === catalog.id)
      if (at >= 0) {
        this.catalogs.splice(at, 1, catalog)
      } else {
        this.catalogs.push(catalog)
      }
    },

    forgetCatalog(id: string) {
      this.catalogs = this.catalogs.filter((entry) => entry.id !== id)
    },

    async refreshProjects() {
      try {
        this.projects = await backend.listProjects()
        this.projectsError = ''
      } catch (error) {
        this.projectsError = errorMessage(error, 'Could not read your projects')
      } finally {
        this.projectsLoaded = true
      }
    },

    async saveSettings(next: Settings) {
      this.settings = await backend.updateSettings(next)
      applyTheme(this.settings.theme)
      await this.checkSnugswap()
      return this.settings
    },

    toast(message: string, kind: Toast['kind'] = 'success', ms = 3500, action?: Toast['action']) {
      const id = ++toastIds
      this.toasts.push({ id, kind, message, action })
      setTimeout(() => this.dismiss(id), ms)
    },

    dismiss(id: number) {
      this.toasts = this.toasts.filter((toast) => toast.id !== id)
    },
  },
})

/**
 * Bulma 1 follows `prefers-color-scheme` on its own and takes an explicit
 * choice from `data-theme` on the root element.
 */
export function applyTheme(theme: Settings['theme']) {
  const root = document.documentElement
  if (theme === 'system') {
    delete root.dataset.theme
  } else {
    root.dataset.theme = theme
  }
}
