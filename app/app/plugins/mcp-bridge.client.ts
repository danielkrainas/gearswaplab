import { invoke } from '@tauri-apps/api/core'
import { listen } from '@tauri-apps/api/event'

import { prepare, type PrepareInput } from '~/lib/agent'
import { errorMessage } from '~/lib/backend'

/**
 * Answers the MCP server's questions for as long as the window is open; see
 * `lib/agent.ts` and `src-tauri/src/mcp/bridge.rs`.
 */
interface BridgeRequest {
  id: number
  op: string
  payload: unknown
}

export default defineNuxtPlugin(() => {
  listen<BridgeRequest>('mcp://request', async ({ payload: request }) => {
    let result: unknown = null
    let error: string | null = null
    try {
      if (request.op !== 'prepare') {
        throw new Error(`The window doesn't know how to ${request.op}.`)
      }
      result = prepare(request.payload as PrepareInput)
    } catch (failure) {
      error = errorMessage(failure, 'The window could not read that project.')
    }
    await invoke('mcp_bridge_reply', { id: request.id, result, error })
  })
})
