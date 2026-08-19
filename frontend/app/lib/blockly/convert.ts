import { NAME_CONDITIONS } from '~/lib/blockly/blocks'
import {
  emptyTree,
  newId,
  REGISTRATION_PHASES,
  TREE_VERSION,
  type CompositionTree,
  type ComparisonOp,
  type GearExpression,
  type GearsetScope,
  type ModeBranch,
  type Predicate,
  type Registration,
  type RegistrationPhase,
  type SelectorOption,
  type SlotMap,
  type TextPredicateKind,
} from '~/lib/tree'

/**
 * The tree and the canvas, in both directions.
 *
 * Blockly's own serialization is the meeting point rather than live block
 * objects: both sides are then plain JSON, which is easy to read, easy to
 * check, and free of the ordering traps that come with wiring connections by
 * hand.
 *
 * Two shapes differ between the two. A stack of gear blocks is a `combine`,
 * and a stack of conditions is an `all` — stacking is what those blocks mean
 * on a canvas, so the tree's node for them has no block of its own.
 */

export interface BlockState {
  type: string
  id?: string
  x?: number
  y?: number
  extraState?: Record<string, unknown>
  fields?: Record<string, unknown>
  icons?: { comment?: { text: string; pinned: boolean; height: number; width: number } }
  inputs?: Record<string, { block?: BlockState }>
  next?: { block?: BlockState }
}

export interface WorkspaceState {
  blocks?: { languageVersion: number; blocks: BlockState[] }
}

/** Where the first registration sits, and how far apart they stack. */
const ORIGIN = { x: 40, y: 40 }
const ROW_HEIGHT = 320

/* ------------------------------------------------------------- to blocks -- */

export function treeToWorkspace(tree: CompositionTree): WorkspaceState {
  return {
    blocks: {
      languageVersion: 0,
      blocks: tree.registrations.map((registration, index) => ({
        type: 'gsl_registration',
        id: registration.id,
        x: registration.x ?? ORIGIN.x,
        y: registration.y ?? ORIGIN.y + index * ROW_HEIGHT,
        fields: {
          PHASE: registration.phase,
          KEYS: registration.keys.join(', '),
        },
        ...comment(registration.description),
        inputs: gearInput(registration.gear),
      })),
    },
  }
}

/** A note becomes the block's comment, which is where a note belongs. */
function comment(text: string | undefined): Pick<BlockState, 'icons'> | Record<string, never> {
  if (!text) {
    return {}
  }
  return { icons: { comment: { text, pinned: false, height: 80, width: 160 } } }
}

/** Wraps a gear expression as the contents of a statement input named GEAR. */
function gearInput(gear: GearExpression | undefined): BlockState['inputs'] {
  const stack = gearToStack(gear)
  return stack ? { GEAR: { block: stack } } : undefined
}

/** A combine is a stack; anything else is one block. */
function gearToStack(gear: GearExpression | undefined): BlockState | undefined {
  if (!gear) {
    return undefined
  }
  if (gear.kind === 'combine') {
    return chain(gear.items.map(gearToBlock))
  }
  return gearToBlock(gear)
}

function gearToBlock(gear: GearExpression): BlockState {
  const base = { id: gear.id, ...comment(gear.description) }

  switch (gear.kind) {
    case 'gearset':
      return { ...base, type: 'gsl_gearset', extraState: { slots: gear.slots } }

    case 'named_gearset':
      return {
        ...base,
        type: 'gsl_named_gearset',
        fields: { NAME: gear.name, SCOPE: gear.scope },
      }

    case 'mode_switch':
      return {
        ...base,
        type: 'gsl_mode_switch',
        fields: { MODE: gear.mode },
        inputs: {
          BRANCHES: { block: chain(gear.branches.map(branchToBlock)) as BlockState },
        },
      }

    case 'when':
      return {
        ...base,
        type: 'gsl_when',
        inputs: {
          ...inputOf('COND', predicateToStack(gear.predicate)),
          ...inputOf('THEN', gearToStack(gear.then)),
          ...inputOf('ELSE', gearToStack(gear.otherwise)),
        },
      }

    case 'choose_first':
    case 'choose_all':
      return {
        ...base,
        type: gear.kind === 'choose_first' ? 'gsl_choose_first' : 'gsl_choose_all',
        inputs: {
          OPTIONS: { block: chain(gear.options.map(optionToBlock)) as BlockState },
        },
      }

    case 'combine':
      // Reached only when a combine is nested inside another; flatten it into
      // the stack it already is.
      return chain(gear.items.map(gearToBlock)) as BlockState

    case 'empty':
      return { ...base, type: 'gsl_empty' }
  }
}

function branchToBlock(branch: ModeBranch): BlockState {
  return {
    type: 'gsl_mode_branch',
    id: branch.id,
    fields: { VALUE: branch.value },
    inputs: inputOf('GEAR', gearToStack(branch.gear)),
  }
}

function optionToBlock(option: SelectorOption): BlockState {
  return {
    type: 'gsl_option',
    id: option.id,
    fields: { PRIORITY: option.priority },
    inputs: {
      ...inputOf('WHEN', option.when ? predicateToStack(option.when) : undefined),
      ...inputOf('GEAR', gearToStack(option.gear)),
    },
  }
}

/**
 * An `all` is a stack; anything else is one block. An `all` someone wrote as
 * an "all of" block keeps its block: the two are the same condition, so the
 * only way to put back what was there is to remember which was drawn.
 */
function predicateToStack(predicate: Predicate | undefined): BlockState | undefined {
  if (!predicate) {
    return undefined
  }
  if (predicate.kind === 'all' && !predicate.grouped) {
    return chain(predicate.tests.map(predicateToBlock))
  }
  return predicateToBlock(predicate)
}

function predicateToBlock(predicate: Predicate): BlockState {
  const base = { id: predicate.id }

  switch (predicate.kind) {
    case 'all':
    case 'any':
      return {
        ...base,
        type: predicate.kind === 'all' ? 'gsl_all' : 'gsl_any',
        inputs: inputOf('TESTS', chain(predicate.tests.map(predicateToBlock))),
      }

    case 'spell_name_any':
    case 'spell_type_any':
    case 'any_key':
      return {
        ...base,
        type: 'gsl_cond_any_of',
        fields: { KIND: predicate.kind, VALUES: predicate.values.join(', ') },
      }

    case 'has_pet':
    case 'target_self':
      return {
        ...base,
        type: 'gsl_cond_flag',
        fields: { KIND: predicate.kind, VALUE: predicate.value ? 'yes' : 'no' },
      }

    case 'hpp':
    case 'tp':
    case 'mpp':
      return {
        ...base,
        type: 'gsl_cond_stat',
        fields: { KIND: predicate.kind, OP: predicate.op, VALUE: predicate.value },
      }

    case 'mode_is':
      return {
        ...base,
        type: 'gsl_cond_mode',
        fields: { MODE: predicate.mode, VALUE: predicate.value },
      }

    default:
      return {
        ...base,
        type: 'gsl_cond_name',
        fields: { KIND: predicate.kind, VALUE: predicate.value },
      }
  }
}

function inputOf(name: string, block: BlockState | undefined): BlockState['inputs'] {
  return block ? { [name]: { block } } : {}
}

/** Links blocks into a stack, which is how a list is drawn. */
function chain(blocks: BlockState[]): BlockState | undefined {
  if (blocks.length === 0) {
    return undefined
  }

  for (let i = 0; i < blocks.length - 1; i++) {
    blocks[i]!.next = { block: blocks[i + 1]! }
  }
  return blocks[0]
}

/* --------------------------------------------------------------- to tree -- */

export function workspaceToTree(state: WorkspaceState): CompositionTree {
  const blocks = state.blocks?.blocks ?? []
  const registrations = blocks
    .filter((block) => block.type === 'gsl_registration')
    .map(blockToRegistration)

  return registrations.length ? { version: TREE_VERSION, registrations } : emptyTree()
}

function blockToRegistration(block: BlockState): Registration {
  const phase = REGISTRATION_PHASES.some((entry) => entry.value === block.fields?.PHASE)
    ? (block.fields?.PHASE as RegistrationPhase)
    : 'idle'

  const registration: Registration = {
    id: block.id ?? newId(),
    phase,
    keys: splitList(text(block, 'KEYS')),
    gear: stackToGear(block.inputs?.GEAR?.block),
  }

  const note = block.icons?.comment?.text?.trim()
  if (note) {
    registration.description = note
  }
  if (typeof block.x === 'number' && typeof block.y === 'number') {
    registration.x = Math.round(block.x)
    registration.y = Math.round(block.y)
  }
  return registration
}

/**
 * A stack of gear is a combine; one block is itself; an empty socket is
 * nothing.
 *
 * Nothing is not the `empty` node. That node is the "no gear, deliberately"
 * block, and it only ever comes from someone placing one — reading an empty
 * socket as `empty` would draw that block back into the socket on the next
 * load, over and over, which is no way to leave a socket empty.
 *
 * A combine has no block of its own, so its id is derived from the block at
 * the top of the stack rather than minted fresh. Reading the same workspace
 * twice has to produce the same tree: an id that changed every time made the
 * canvas look like it had been edited whenever it was read, and the page
 * above answered by reloading it under the cursor.
 */
function stackToGear(block: BlockState | undefined): GearExpression | undefined {
  const stack = unchain(block)
  if (stack.length === 0) {
    return undefined
  }
  if (stack.length === 1) {
    return blockToGear(stack[0]!)
  }
  return { id: `combine:${stack[0]!.id ?? newId()}`, kind: 'combine', items: stack.map(blockToGear) }
}

function blockToGear(block: BlockState): GearExpression {
  const id = block.id ?? newId()
  const description = block.icons?.comment?.text?.trim() || undefined

  switch (block.type) {
    case 'gsl_gearset': {
      const slots = (block.extraState?.slots as SlotMap | undefined) ?? {}
      return { id, kind: 'gearset', description, slots }
    }

    case 'gsl_named_gearset':
      return {
        id,
        kind: 'named_gearset',
        description,
        name: text(block, 'NAME'),
        scope: (['project', 'library', 'path'].includes(String(block.fields?.SCOPE))
          ? block.fields?.SCOPE
          : 'project') as GearsetScope,
      }

    case 'gsl_mode_switch': {
      // An empty socket is an empty socket here too: a branch invented to
      // fill one would be drawn back into it and could not be deleted.
      return {
        id,
        kind: 'mode_switch',
        description,
        mode: text(block, 'MODE'),
        branches: unchain(block.inputs?.BRANCHES?.block).map(blockToBranch),
      }
    }

    case 'gsl_when': {
      const otherwise = block.inputs?.ELSE?.block
      return {
        id,
        kind: 'when',
        description,
        predicate: stackToPredicate(block.inputs?.COND?.block),
        then: stackToGear(block.inputs?.THEN?.block),
        otherwise: stackToGear(otherwise),
      }
    }

    case 'gsl_choose_first':
    case 'gsl_choose_all': {
      return {
        id,
        kind: block.type === 'gsl_choose_first' ? 'choose_first' : 'choose_all',
        description,
        options: unchain(block.inputs?.OPTIONS?.block).map(blockToOption),
      }
    }

    default:
      return { id, kind: 'empty', description }
  }
}

function blockToBranch(block: BlockState): ModeBranch {
  return {
    id: block.id ?? newId(),
    value: text(block, 'VALUE'),
    gear: stackToGear(block.inputs?.GEAR?.block),
  }
}

function blockToOption(block: BlockState): SelectorOption {
  const option: SelectorOption = {
    id: block.id ?? newId(),
    priority: Number(block.fields?.PRIORITY ?? 0),
    gear: stackToGear(block.inputs?.GEAR?.block),
  }

  const when = stackToPredicate(block.inputs?.WHEN?.block)
  if (when) {
    option.when = when
  }
  return option
}

/**
 * A stack of conditions is an `all`; one is itself; none is no condition. Like
 * a combine, the group has no block of its own, so its id is derived from the
 * top of the stack and stays the same each time the workspace is read.
 */
function stackToPredicate(block: BlockState | undefined): Predicate | undefined {
  const stack = unchain(block)
  if (stack.length === 0) {
    return undefined
  }
  if (stack.length === 1) {
    return blockToPredicate(stack[0]!)
  }
  return { id: `all:${stack[0]!.id ?? newId()}`, kind: 'all', tests: stack.map(blockToPredicate) }
}

function blockToPredicate(block: BlockState): Predicate {
  const id = block.id ?? newId()
  const kind = String(block.fields?.KIND ?? '')

  switch (block.type) {
    case 'gsl_all':
    case 'gsl_any': {
      const tests = unchain(block.inputs?.TESTS?.block).map(blockToPredicate)
      return block.type === 'gsl_all'
        // An `all` on the canvas is a block someone put there rather than a
        // stack read as an `all`, and comes back as the block it was. An
        // `any` has only the one form, so it says nothing extra.
        // Fields in the order `normalizeTree` writes them: the page above
        // compares the two as text to know whether anything has changed.
        ? { id, kind: 'all', tests, grouped: true }
        : { id, kind: 'any', tests }
    }

    case 'gsl_cond_any_of':
      return {
        id,
        kind: kind as 'spell_name_any' | 'spell_type_any' | 'any_key',
        values: splitList(text(block, 'VALUES')),
      }

    case 'gsl_cond_flag':
      return {
        id,
        kind: kind as 'has_pet' | 'target_self',
        value: block.fields?.VALUE !== 'no',
      }

    case 'gsl_cond_stat':
      return {
        id,
        kind: kind as 'hpp' | 'tp' | 'mpp',
        op: (block.fields?.OP ?? '<') as ComparisonOp,
        value: Number(block.fields?.VALUE ?? 0),
      }

    case 'gsl_cond_mode':
      return { id, kind: 'mode_is', mode: text(block, 'MODE'), value: text(block, 'VALUE') }

    default: {
      // The remaining conditions all ask about one name, and the dropdown on
      // the block says which.
      const named = NAME_CONDITIONS.some(([, value]) => value === kind)
        ? (kind as TextPredicateKind)
        : 'spell_name'
      return { id, kind: named, value: text(block, 'VALUE') }
    }
  }
}

/** Walks a stack from its first block to its last. */
function unchain(block: BlockState | undefined): BlockState[] {
  const stack: BlockState[] = []
  let current = block

  while (current) {
    stack.push(current)
    current = current.next?.block
  }
  return stack
}

function text(block: BlockState, field: string): string {
  const value = block.fields?.[field]
  return typeof value === 'string' ? value : ''
}

function splitList(value: string): string[] {
  return value
    .split(',')
    .map((entry) => entry.trim())
    .filter((entry) => entry !== '')
}
