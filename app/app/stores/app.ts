import { defineStore } from 'pinia'

import {
  backend,
  errorMessage,
  type AppInfo,
  type Project,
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
    /** Set by the editor while it holds unsaved work, so leaving can ask. */
    unsavedWork: false,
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
      await this.refreshProjects()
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
      return this.settings
    },

    toast(message: string, kind: Toast['kind'] = 'success', ms = 3500) {
      const id = ++toastIds
      this.toasts.push({ id, kind, message })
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
