<script setup lang="ts">
import { backend, errorMessage, relativeTime, type Settings } from '~/lib/backend'

/**
 * Settings → Agents: the MCP server that lets the user's own agent work with
 * their projects. Turning it on, whether agents may change anything, where it
 * listens, the token, how to connect a client, and what agents have done.
 */
const props = defineProps<{ settings: Settings }>()
const emit = defineEmits<{ commit: [patch: Partial<Settings>] }>()

const app = useAppStore()
const server = computed(() => app.agents)

const port = ref(String(props.settings.mcp_port))
watch(
  () => props.settings.mcp_port,
  (value) => (port.value = String(value)),
)

function commitPort() {
  const value = Number(port.value)
  if (!Number.isInteger(value) || value < 1024 || value > 65535) {
    app.toast('A port is a whole number from 1024 to 65535.', 'danger')
    port.value = String(props.settings.mcp_port)
    return
  }
  if (value !== props.settings.mcp_port) {
    emit('commit', { mcp_port: value })
  }
}

const showToken = ref(false)
const confirmingNewToken = ref(false)
const renewing = ref(false)

const shownToken = computed(() => {
  const token = server.value?.token ?? ''
  return showToken.value ? token : `${token.slice(0, 8)}${'•'.repeat(18)}`
})

async function newToken() {
  renewing.value = true
  try {
    app.agents = await backend.newAgentToken()
    confirmingNewToken.value = false
    app.toast('New token made. Agents connected over HTTP need it; the command connection picks it up itself.')
  } catch (failure) {
    app.toast(errorMessage(failure, 'Could not make a new token'), 'danger')
  } finally {
    renewing.value = false
  }
}

async function copy(text: string, what: string) {
  try {
    await navigator.clipboard.writeText(text)
    app.toast(`${what} copied.`)
  } catch {
    app.toast('Could not reach the clipboard. Select the text and copy it.', 'danger')
  }
}

/* -------------------------------------------------------------- connect -- */

type Client = 'desktop' | 'code' | 'other'
const client = ref<Client>('desktop')

const CLIENTS: { value: Client; label: string }[] = [
  { value: 'desktop', label: 'Claude Desktop' },
  { value: 'code', label: 'Claude Code' },
  { value: 'other', label: 'Other agents' },
]

/** A shell argument, quoted when it needs to be. */
function shellArg(value: string): string {
  return /^[\w@%+=:,./\\-]+$/.test(value) ? value : `"${value.replace(/(["\\$`])/g, '\\$1')}"`
}

const desktopConfig = computed(() =>
  JSON.stringify({ mcpServers: { gearswaplab: { command: server.value?.command ?? '', args: ['mcp'] } } }, null, 2),
)

const codeCommand = computed(() => `claude mcp add gearswaplab -- ${shellArg(server.value?.command ?? '')} mcp`)

const codeHttpCommand = computed(
  () =>
    `claude mcp add --transport http gearswaplab ${server.value?.url ?? ''} --header "Authorization: Bearer ${server.value?.token ?? ''}"`,
)
</script>

<template>
  <section class="settings-group">
    <h2 class="settings-group-title">Agents</h2>
    <div class="settings-card">
      <label class="settings-row is-toggle">
        <div class="settings-row-text">
          <p class="settings-row-label">Let your own agent connect</p>
          <p class="settings-row-help">
            Runs an MCP server on this computer, so an AI agent you already use — Claude Desktop,
            Claude Code, or any other MCP client — can read your projects, explain them and help edit
            them. Only programs on this computer can reach it, and only with the token below.
          </p>
        </div>
        <input
          type="checkbox"
          class="switch"
          :checked="settings.mcp_enabled"
          @change="emit('commit', { mcp_enabled: ($event.target as HTMLInputElement).checked })"
        >
      </label>

      <template v-if="settings.mcp_enabled">
        <div class="settings-row">
          <div class="settings-row-text">
            <p class="settings-row-label">
              <span class="agent-dot" :class="server?.running ? 'is-on' : server?.error ? 'is-error' : ''" />
              {{ server?.running ? 'Listening' : server?.error ? 'Not running' : 'Starting…' }}
            </p>
            <p v-if="server?.error" class="settings-row-help has-text-danger">{{ server.error }}</p>
            <p v-else class="settings-path">
              <span>{{ server?.url }}</span>
            </p>
            <p v-if="server?.clients.length" class="settings-row-help">
              Connected: {{ server.clients.join(', ') }}
            </p>
          </div>
          <div class="field has-addons mb-0 agent-port">
            <p class="control">
              <span class="button is-small is-static">Port</span>
            </p>
            <p class="control">
              <input
                v-model="port"
                class="input is-small"
                inputmode="numeric"
                aria-label="Port"
                @change="commitPort"
                @keydown.enter="($event.target as HTMLInputElement).blur()"
              >
            </p>
          </div>
        </div>

        <label class="settings-row is-toggle">
          <div class="settings-row-text">
            <p class="settings-row-label">Allow changes</p>
            <p class="settings-row-help">
              Agents may create projects, change gear sets, flows and modes, and export Lua to your
              GearSwap folder. Every change is saved as a new version with a note naming the agent, and
              any version can be restored from the project's history. Off, agents can only read.
            </p>
          </div>
          <input
            type="checkbox"
            class="switch"
            :checked="settings.mcp_allow_writes"
            @change="emit('commit', { mcp_allow_writes: ($event.target as HTMLInputElement).checked })"
          >
        </label>

        <div class="settings-row">
          <div class="settings-row-text">
            <p class="settings-row-label">Access token</p>
            <p class="settings-row-help">Agents connecting over HTTP send this. Treat it like a password.</p>
            <p class="settings-path"><span>{{ shownToken }}</span></p>
          </div>
          <div class="buttons mb-0">
            <button class="button is-small" @click="showToken = !showToken">{{ showToken ? 'Hide' : 'Show' }}</button>
            <button class="button is-small" @click="copy(server?.token ?? '', 'Token')">Copy</button>
            <button class="button is-small" @click="confirmingNewToken = true">New token</button>
          </div>
        </div>
      </template>
    </div>

    <template v-if="settings.mcp_enabled">
      <div class="settings-notes agent-connect">
        <div class="agent-connect-head">
          <p class="settings-row-label">Connect an agent</p>
          <div class="segmented is-small">
            <button
              v-for="entry in CLIENTS"
              :key="entry.value"
              class="segmented-item"
              :class="{ 'is-active': client === entry.value }"
              @click="client = entry.value"
            >
              {{ entry.label }}
            </button>
          </div>
        </div>

        <template v-if="client === 'desktop'">
          <p class="settings-row-help">
            In Claude Desktop, open <strong>Settings → Developer → Edit Config</strong>, add this to
            <code>claude_desktop_config.json</code> (merge it into <code>mcpServers</code> if you already
            have one), and restart Claude.
          </p>
          <div class="agent-snippet">
            <pre>{{ desktopConfig }}</pre>
            <button class="button is-small" @click="copy(desktopConfig, 'Configuration')">Copy</button>
          </div>
        </template>

        <template v-else-if="client === 'code'">
          <p class="settings-row-help">Run this once in a terminal:</p>
          <div class="agent-snippet">
            <pre>{{ codeCommand }}</pre>
            <button class="button is-small" @click="copy(codeCommand, 'Command')">Copy</button>
          </div>
          <p class="settings-row-help mt-3">Or connect over HTTP, with the token:</p>
          <div class="agent-snippet">
            <pre>{{ codeHttpCommand }}</pre>
            <button class="button is-small" @click="copy(codeHttpCommand, 'Command')">Copy</button>
          </div>
        </template>

        <template v-else>
          <p class="settings-row-help">Any MCP client works, either way:</p>
          <dl class="agent-facts">
            <dt>Streamable HTTP</dt>
            <dd><code>{{ server?.url }}</code> with the header <code>Authorization: Bearer &lt;token&gt;</code></dd>
            <dt>Command (stdio)</dt>
            <dd><code>{{ server?.command }}</code> with the argument <code>mcp</code></dd>
          </dl>
        </template>

        <p class="settings-row-help mt-3">
          Gearswap Lab has to be open while the agent works. The command connection finds the port and
          token by itself, so it keeps working if you change either.
        </p>
      </div>

      <div v-if="server?.activity.length" class="settings-notes">
        <p class="settings-row-label mb-2">Recent activity</p>
        <ul class="agent-activity">
          <li v-for="(entry, index) in server.activity.slice(0, 12)" :key="index">
            <span class="agent-dot" :class="entry.ok ? 'is-on' : 'is-error'" />
            <span class="agent-activity-text">
              <strong>{{ entry.client }}</strong> · {{ entry.tool }}
              <span class="has-text-grey">— {{ entry.detail }}</span>
            </span>
            <span class="agent-activity-time has-text-grey">{{ relativeTime(entry.at) }}</span>
          </li>
        </ul>
      </div>
    </template>

    <ConfirmDialog
      v-if="confirmingNewToken"
      title="Make a new token?"
      confirm-label="Make a new token"
      :busy="renewing"
      @confirm="newToken"
      @cancel="confirmingNewToken = false"
    >
      The current token stops working at once. Agents connected over HTTP will need the new one;
      agents using the command connection carry on without changes.
    </ConfirmDialog>
  </section>
</template>
