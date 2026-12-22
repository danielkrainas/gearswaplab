import type * as BlocklyType from 'blockly'

import type { RecipePiece } from '~/lib/recipe'

import { workspaceToGear, workspaceToTree, type BlockState } from './convert'

/**
 * "Save as recipe…" on the canvas's right-click menus.
 *
 * Blockly keeps one menu registry for every workspace on the page, so the
 * items are registered once and each canvas that offers recipes says so here;
 * a canvas that does not (a gear set's, a read-only one) never shows them.
 */

/** Blocks that are gear, which a gear recipe can start from. */
const GEAR_BLOCKS = new Set([
  'gsl_gearset',
  'gsl_named_gearset',
  'gsl_mode_switch',
  'gsl_when',
  'gsl_choose_first',
  'gsl_choose_all',
  'gsl_empty',
])

/** Blocks that belong to a whole stack: the registration and its Lua. */
const STACK_BLOCKS = new Set(['gsl_registration', 'gsl_code', 'gsl_code_placement'])

const owners = new WeakMap<BlocklyType.Workspace, (piece: RecipePiece) => void>()

function asWorkspace(blocks: BlockState[]) {
  return { blocks: { languageVersion: 0, blocks } }
}

/**
 * What a right-click on `block` would save. Gear is the block and what is
 * stacked under it, since that is what it wears; anything in a registration's
 * stack saves the whole stack, which is the smallest piece that means
 * something on its own. Lua under no registration means nothing yet.
 */
function pieceFor(Blockly: typeof BlocklyType, block: BlocklyType.Block): RecipePiece | undefined {
  if (GEAR_BLOCKS.has(block.type)) {
    const state = Blockly.serialization.blocks.save(block, { addNextBlocks: true }) as BlockState | null
    const gear = state ? workspaceToGear(asWorkspace([state])) : undefined
    return gear ? { kind: 'gear', gear } : undefined
  }
  if (STACK_BLOCKS.has(block.type)) {
    const state = Blockly.serialization.blocks.save(block.getRootBlock(), { addCoordinates: true }) as BlockState | null
    const tree = state ? workspaceToTree(asWorkspace([state])) : undefined
    return tree && (tree.registrations.length || tree.code?.length) ? { kind: 'flow', tree } : undefined
  }
  return undefined
}

function wholeFlow(Blockly: typeof BlocklyType, workspace: BlocklyType.WorkspaceSvg): RecipePiece | undefined {
  const tree = workspaceToTree(Blockly.serialization.workspaces.save(workspace))
  return tree.registrations.length || tree.code?.length ? { kind: 'flow', tree } : undefined
}

/** Offers recipes on `workspace`, handing each one saved to `save`. */
export function offerRecipes(
  Blockly: typeof BlocklyType,
  workspace: BlocklyType.WorkspaceSvg,
  save: (piece: RecipePiece) => void,
) {
  owners.set(workspace, save)

  const registry = Blockly.ContextMenuRegistry.registry
  const { ScopeType } = Blockly.ContextMenuRegistry

  if (!registry.getItem('gsl_recipe_block')) {
    registry.register({
      id: 'gsl_recipe_block',
      scopeType: ScopeType.BLOCK,
      weight: 50,
      displayText: (scope) =>
        scope.block && GEAR_BLOCKS.has(scope.block.type) ? 'Save this gear as a recipe…' : 'Save this stack as a recipe…',
      preconditionFn: (scope) => {
        const block = scope.block
        if (!block || block.isInFlyout || !owners.has(block.workspace)) return 'hidden'
        return pieceFor(Blockly, block) ? 'enabled' : 'hidden'
      },
      callback: (scope) => {
        const block = scope.block
        const piece = block && pieceFor(Blockly, block)
        if (block && piece) owners.get(block.workspace)?.(piece)
      },
    })
  }

  if (!registry.getItem('gsl_recipe_workspace')) {
    registry.register({
      id: 'gsl_recipe_workspace',
      scopeType: ScopeType.WORKSPACE,
      weight: 50,
      displayText: 'Save the whole flow as a recipe…',
      preconditionFn: (scope) => {
        const ws = scope.workspace
        if (!ws || !owners.has(ws)) return 'hidden'
        return wholeFlow(Blockly, ws) ? 'enabled' : 'disabled'
      },
      callback: (scope) => {
        const ws = scope.workspace
        const piece = ws && wholeFlow(Blockly, ws)
        if (ws && piece) owners.get(ws)?.(piece)
      },
    })
  }
}
