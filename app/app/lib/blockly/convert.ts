import { GROUP_SOCKETS, NAME_CONDITIONS } from '~/lib/blockly/blocks'
import {
  emptyTree,
  newId,
  REGISTRATION_PHASES,
  TREE_VERSION,
  type CodeBlock,
  type CodePlacement,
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
 * One shape differs between the two: a stack of gear blocks is a `combine`,
 * since stacking is what those blocks mean on a canvas, so that node has no
 * block of its own. A condition group does have one — conditions plug into
 * holes rather than stack, so an `all` is the block someone put down.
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
/**
 * How far to the right the Lua placements start, so a project opened for the
 * first time has its file-level code beside the flow rather than on top of it.
 */
const CODE_COLUMN = 560

/* ------------------------------------------------------------- to blocks -- */

export function treeToWorkspace(tree: CompositionTree): WorkspaceState {
  const registrations = tree.registrations.map((registration, index) => ({
    ...registrationStack(registration),
    // The position belongs to whatever is at the top of the stack, which is a
    // code block when the registration has Lua above it.
    x: registration.x ?? ORIGIN.x,
    y: registration.y ?? ORIGIN.y + index * ROW_HEIGHT,
  }))

  const placements = (tree.code ?? []).map((placement, index) => {
    const chain = codeChain(placement.blocks)
    return {
      type: 'gsl_code_placement',
      id: placement.id,
      x: placement.x ?? ORIGIN.x + CODE_COLUMN,
      y: placement.y ?? ORIGIN.y + index * ROW_HEIGHT,
      fields: { POSITION: placement.position },
      ...(chain ? { inputs: { CODE: { block: chain } } } : {}),
    }
  })

  return {
    blocks: {
      languageVersion: 0,
      blocks: [...registrations, ...placements, ...((tree.loose ?? []) as BlockState[])],
    },
  }
}

/**
 * A registration and the Lua around it, as one stack: what is written before
 * it sits above it, and what is written after sits below, which is the order
 * they are generated in.
 */
function registrationStack(registration: Registration): BlockState {
  const block: BlockState = {
    type: 'gsl_registration',
    id: registration.id,
    fields: {
      PHASE: registration.phase,
      KEYS: registration.keys.join(', '),
    },
    ...comment(registration.description),
    inputs: gearInput(registration.gear),
  }

  const after = codeChain(registration.after)
  if (after) {
    block.next = { block: after }
  }
  return codeChain(registration.before, block) ?? block
}

/** A run of Lua as a stack of blocks, ending with whatever comes after it. */
function codeChain(blocks: CodeBlock[] | undefined, tail?: BlockState): BlockState | undefined {
  let chain = tail
  for (const code of [...(blocks ?? [])].reverse()) {
    const block: BlockState = {
      type: 'gsl_code',
      id: code.id,
      extraState: { source: code.source },
    }
    if (chain) {
      block.next = { block: chain }
    }
    chain = block
  }
  // With nothing to chain this is whatever it was handed, which is what makes
  // it safe to wrap a registration in the Lua that may not be there.
  return chain
}

/**
 * One gear expression as a workspace, for editing a gear set rather than a
 * flow.
 *
 * A gear set is the same thing a registration wears, so it is the same blocks
 * — only without the registration above them. What is on the canvas is the
 * whole set: a stack at the top level is a set laid over another, the way it
 * is anywhere else.
 */
export function gearToWorkspace(gear: GearExpression | undefined): WorkspaceState {
  const stack = gearToStack(gear)
  return {
    blocks: {
      languageVersion: 0,
      blocks: stack ? [{ ...stack, x: ORIGIN.x, y: ORIGIN.y }] : [],
    },
  }
}

/** Reads a gear set's canvas back. Nothing on it is a set that wears nothing. */
export function workspaceToGear(state: WorkspaceState): GearExpression | undefined {
  const blocks = state.blocks?.blocks ?? []
  // Only the first stack is the set; anything else is a block someone left
  // lying about, which the canvas says out loud rather than folding in.
  const first = blocks[0]
  return first ? stackToGear(first) : undefined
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
    return chain(layers(gear).map(gearToBlock))
  }
  return gearToBlock(gear)
}

/**
 * A combine's layers, with any combine among them spread in place. Layering
 * is the same either way, and a stack can only be drawn flat: chaining a
 * nested stack as one block would cut it off after its first.
 */
function layers(gear: GearExpression): GearExpression[] {
  return gear.kind === 'combine' ? gear.items.flatMap(layers) : [gear]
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
          ...predicateInput('COND', gear.predicate),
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
      // Never reached from a stack, which spreads combines (see layers). A
      // combine on its own is drawn as the stack it is.
      return gearToStack(gear) as BlockState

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
      ...predicateInput('WHEN', option.when),
      ...inputOf('GEAR', gearToStack(option.gear)),
    },
  }
}

/** Wraps a condition as the contents of the hole named `name`. */
function predicateInput(name: string, predicate: Predicate | undefined): BlockState['inputs'] {
  return predicate ? { [name]: { block: predicateToBlock(predicate) } } : {}
}

function predicateToBlock(predicate: Predicate): BlockState {
  const base = { id: predicate.id }

  switch (predicate.kind) {
    case 'all':
    case 'any': {
      // A group has a hole per condition, and never fewer than it is drawn
      // with, so a group that holds one still has somewhere to put the next.
      const holes: NonNullable<BlockState['inputs']> = {}
      predicate.tests.forEach((test, index) => {
        holes[`COND${index}`] = { block: predicateToBlock(test) }
      })

      return {
        ...base,
        type: predicate.kind === 'all' ? 'gsl_all' : 'gsl_any',
        extraState: { sockets: Math.max(GROUP_SOCKETS, predicate.tests.length) },
        inputs: holes,
      }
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
  const registrations: Registration[] = []
  const code: CodePlacement[] = []
  const loose: BlockState[] = []

  for (const block of state.blocks?.blocks ?? []) {
    if (block.type === 'gsl_code_placement') {
      code.push(blockToPlacement(block))
      continue
    }

    // Anything else on the canvas is a registration, or a stack with one in
    // it, or a stray. A stray does nothing in the file, but it is kept as it
    // was drawn, so putting something aside for a moment doesn't lose it.
    const registration = stackToRegistration(block)
    if (registration) {
      registrations.push(registration)
    } else {
      loose.push(block)
    }
  }

  if (registrations.length === 0 && code.length === 0 && loose.length === 0) {
    return emptyTree()
  }

  const tree: CompositionTree = { version: TREE_VERSION, registrations }
  if (code.length > 0) {
    tree.code = code
  }
  if (loose.length > 0) {
    tree.loose = loose
  }
  return tree
}

/**
 * Blocks on the canvas that are part of nothing.
 *
 * A top-level stack counts when it holds a registration — the Lua above and
 * below one comes with it — or when it is a placement, which is Lua the file
 * carries on its own. Everything else would go quietly on the next reload.
 */
export function flowStrays(state: WorkspaceState): string[] {
  return (state.blocks?.blocks ?? [])
    .filter((block) => block.type !== 'gsl_code_placement' && !findRegistration(block))
    .map((block) => block.id ?? '')
}

/** The registration in a stack, if the stack has one. */
function findRegistration(top: BlockState | undefined): BlockState | undefined {
  for (let block = top; block; block = block.next?.block) {
    if (block.type === 'gsl_registration') {
      return block
    }
  }
  return undefined
}

/**
 * A stack as one registration: the Lua above it, the registration, and the Lua
 * below it. A stack with no registration in it is nothing — the code in it
 * belongs to nowhere in the file, and saying so is the stray warning's job.
 */
function stackToRegistration(top: BlockState): Registration | undefined {
  const before: CodeBlock[] = []
  const after: CodeBlock[] = []

  let block: BlockState | undefined = top
  let found: BlockState | undefined
  for (; block; block = block.next?.block) {
    if (block.type === 'gsl_registration') {
      found = block
      continue
    }
    if (block.type !== 'gsl_code') {
      continue
    }
    ;(found ? after : before).push(blockToCode(block))
  }

  if (!found) {
    return undefined
  }

  const registration = blockToRegistration(found)
  if (before.length > 0) {
    registration.before = before
  }
  if (after.length > 0) {
    registration.after = after
  }
  // The stack's position is the top block's, and the registration is what the
  // tree stores it on: the Lua above it moves with it either way.
  if (typeof top.x === 'number' && typeof top.y === 'number') {
    registration.x = Math.round(top.x)
    registration.y = Math.round(top.y)
  }
  return registration
}

function blockToPlacement(block: BlockState): CodePlacement {
  const blocks: CodeBlock[] = []
  for (let inner = block.inputs?.CODE?.block; inner; inner = inner.next?.block) {
    if (inner.type === 'gsl_code') {
      blocks.push(blockToCode(inner))
    }
  }

  const placement: CodePlacement = {
    id: block.id ?? newId(),
    position: block.fields?.POSITION === 'bottom' ? 'bottom' : 'top',
    blocks,
  }
  if (typeof block.x === 'number' && typeof block.y === 'number') {
    placement.x = Math.round(block.x)
    placement.y = Math.round(block.y)
  }
  return placement
}

/** The Lua a code block is carrying, which is state rather than a field. */
function blockToCode(block: BlockState): CodeBlock {
  const source = block.extraState?.source
  return {
    id: block.id ?? newId(),
    source: typeof source === 'string' ? source : '',
  }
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
        predicate: plugged(block.inputs?.COND?.block),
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

  const when = plugged(block.inputs?.WHEN?.block)
  if (when) {
    option.when = when
  }
  return option
}

/** The condition in a hole, or nothing when the hole is empty. */
function plugged(block: BlockState | undefined): Predicate | undefined {
  return block ? blockToPredicate(block) : undefined
}

function blockToPredicate(block: BlockState): Predicate {
  const id = block.id ?? newId()
  const kind = String(block.fields?.KIND ?? '')

  switch (block.type) {
    case 'gsl_all':
    case 'gsl_any': {
      // Holes are numbered, and an empty one holds nothing rather than a gap
      // in the list, so a group's conditions are what is plugged into it, in
      // the order the holes are drawn.
      const tests = Object.entries(block.inputs ?? {})
        .filter(([name]) => /^COND\d+$/.test(name))
        .sort(([left], [right]) => Number(left.slice(4)) - Number(right.slice(4)))
        .map(([, hole]) => hole.block)
        .filter((held): held is BlockState => held !== undefined)
        .map(blockToPredicate)

      return { id, kind: block.type === 'gsl_all' ? 'all' : 'any', tests }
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
