import type { FrameworkRef, GearsetInput, ModeInput, Recipe } from '~/lib/backend'
import {
  emptyTree,
  newId,
  normalizeGear,
  normalizeTree,
  trimGear,
  trimTree,
  describeRegistration,
  type CompositionTree,
  type GearExpression,
  type Predicate,
  type Registration,
} from '~/lib/tree'

/**
 * Recipes: a piece of a flow, taken out of one project to be dropped into
 * another.
 *
 * A piece of flow is rarely self-contained. A registration wears `idle` by
 * name, switches on `IdleMode`, and `IdleMode` maps its values to sets of its
 * own — so a recipe carries the gear sets and modes its blocks reach, chased
 * all the way down, and adding one brings along whatever the project does not
 * have yet. What the project already has, it keeps: a recipe is a formula, and
 * the gear in someone's `idle` set is theirs.
 */

/** A project's gear sets and modes, in the form a recipe carries them. */
export interface RecipeContext {
  gearsets: { name: string; description?: string; gear?: GearExpression }[]
  modes: ModeInput[]
}

export type RecipePiece = { kind: 'flow'; tree: CompositionTree } | { kind: 'gear'; gear: GearExpression }

interface Names {
  gearsets: Set<string>
  modes: Set<string>
}

const key = (name: string) => name.trim().toLowerCase()

function predicateNames(predicate: Predicate | undefined, names: Names) {
  if (!predicate) return
  if (predicate.kind === 'all' || predicate.kind === 'any') {
    predicate.tests.forEach((test) => predicateNames(test, names))
  } else if (predicate.kind === 'mode_is' && predicate.mode.trim()) {
    names.modes.add(key(predicate.mode))
  }
}

function gearNames(node: GearExpression | undefined, names: Names) {
  if (!node) return
  switch (node.kind) {
    case 'named_gearset':
      // Library and path references reach sets the framework or the player
      // defines, not this project's, so there is nothing to carry for them.
      if (node.scope === 'project' && node.name.trim()) names.gearsets.add(key(node.name))
      break
    case 'mode_switch':
      if (node.mode.trim()) names.modes.add(key(node.mode))
      node.branches.forEach((branch) => gearNames(branch.gear, names))
      break
    case 'when':
      predicateNames(node.predicate, names)
      gearNames(node.then, names)
      gearNames(node.otherwise, names)
      break
    case 'combine':
      node.items.forEach((item) => gearNames(item, names))
      break
    case 'choose_first':
    case 'choose_all':
      node.options.forEach((option) => {
        predicateNames(option.when, names)
        gearNames(option.gear, names)
      })
      break
    case 'gearset':
    case 'empty':
      break
  }
}

function pieceNames(piece: RecipePiece): Names {
  const names: Names = { gearsets: new Set(), modes: new Set() }
  if (piece.kind === 'gear') {
    gearNames(piece.gear, names)
  } else {
    piece.tree.registrations.forEach((registration) => gearNames(registration.gear, names))
  }
  return names
}

/**
 * The project's gear sets and modes a piece of flow reaches: the ones its
 * blocks name, the ones those sets name in turn, and the sets those modes map
 * their values to. Names the project has nothing for are left out; the piece
 * refers to them the same way the project did.
 */
export function dependencies(piece: RecipePiece, context: RecipeContext) {
  const names = pieceNames(piece)
  const sets = new Map(context.gearsets.map((set) => [key(set.name), set]))
  const modes = new Map(context.modes.map((mode) => [key(mode.name), mode]))
  const takenSets = new Set<string>()
  const takenModes = new Set<string>()

  // Chase until nothing new turns up: a set can name a set, and a mode can
  // map to a set that switches on another mode.
  let grew = true
  while (grew) {
    grew = false
    for (const name of [...names.gearsets]) {
      const set = sets.get(name)
      if (set && !takenSets.has(name)) {
        takenSets.add(name)
        gearNames(set.gear, names)
        grew = true
      }
    }
    for (const name of [...names.modes]) {
      const mode = modes.get(name)
      if (mode && !takenModes.has(name)) {
        takenModes.add(name)
        Object.values(mode.gearset_mappings ?? {}).forEach((set) => set.trim() && names.gearsets.add(key(set)))
        grew = true
      }
    }
  }

  return {
    // In the project's own order, which is the order its author keeps them in.
    gearsets: context.gearsets.filter((set) => takenSets.has(key(set.name))),
    modes: context.modes.filter((mode) => takenModes.has(key(mode.name))),
  }
}

/* ------------------------------------------------------------ positions -- */

/** Where the canvas lays out stacks that have no place of their own. */
const ORIGIN = { x: 40, y: 40 }
const ROW_HEIGHT = 320
const CODE_COLUMN = 560

interface Placed {
  x?: number
  y?: number
}

/** Each stack's place, as the canvas would draw it. */
function positions(tree: CompositionTree) {
  const at = (item: Placed, x: number, y: number) => ({ x: item.x ?? x, y: item.y ?? y })
  return [
    ...tree.registrations.map((r, i) => at(r, ORIGIN.x, ORIGIN.y + i * ROW_HEIGHT)),
    ...(tree.code ?? []).map((c, i) => at(c, ORIGIN.x + CODE_COLUMN, ORIGIN.y + i * ROW_HEIGHT)),
  ]
}

/** The same stacks, moved so the top-left one starts at `x`, `y`. */
function moveTo(tree: CompositionTree, x: number, y: number): CompositionTree {
  const all = positions(tree)
  if (all.length === 0) return tree
  const dx = x - Math.min(...all.map((p) => p.x))
  const dy = y - Math.min(...all.map((p) => p.y))
  const placed = positions(tree)
  const registrations = tree.registrations.map((r, i) => ({ ...r, x: placed[i]!.x + dx, y: placed[i]!.y + dy }))
  const offset = tree.registrations.length
  const code = (tree.code ?? []).map((c, i) => ({ ...c, x: placed[offset + i]!.x + dx, y: placed[offset + i]!.y + dy }))
  return { ...tree, registrations, ...(code.length ? { code } : {}) }
}

/* -------------------------------------------------------------- export -- */

export interface RecipeDetails {
  name: string
  description: string
  author: string
  job: string
  tags: string[]
}

/** A recipe from a piece of the project being edited. */
export function buildRecipe(args: {
  details: RecipeDetails
  framework: FrameworkRef
  piece: RecipePiece
  context: RecipeContext
  /** Carry the sets and modes the piece reaches; off for blocks alone. */
  withDependencies: boolean
}): Recipe {
  const { details, piece } = args
  const deps = args.withDependencies ? dependencies(piece, args.context) : { gearsets: [], modes: [] }
  return {
    name: details.name.trim(),
    description: details.description.trim() || null,
    author: details.author.trim() || null,
    job: details.job.trim().toUpperCase() || null,
    tags: details.tags,
    framework: args.framework,
    kind: piece.kind,
    ...(piece.kind === 'flow'
      ? { tree: moveTo(trimTree(piece.tree), 0, 0) }
      : { gear: trimGear(piece.gear) ?? { id: newId(), kind: 'empty' } }),
    gearsets: deps.gearsets.map((set) => ({
      name: set.name,
      description: set.description,
      gear: trimGear(set.gear) ?? { id: newId(), kind: 'gearset', slots: {} },
    })),
    modes: deps.modes,
  }
}

/** Gives a recipe a name worth starting from, given what it holds. */
export function suggestName(piece: RecipePiece): string {
  if (piece.kind === 'gear') {
    return piece.gear.description?.trim() || 'Gear'
  }
  const [first, ...rest] = piece.tree.registrations
  if (!first) return 'Lua'
  const label = first.description?.trim() || [first.phase.replace('_', ' '), first.keys.join(', ')].filter(Boolean).join(' ')
  const name = label.charAt(0).toUpperCase() + label.slice(1)
  return rest.length ? `${name} and ${rest.length} more` : name
}

/* --------------------------------------------------------------- import -- */

/**
 * A deep copy with every node given a new id. Blocks on one canvas need ids of
 * their own, and a recipe added twice would otherwise bring the same ones.
 */
export function freshIds<T>(value: T): T {
  if (Array.isArray(value)) {
    return value.map((item) => freshIds(item)) as T
  }
  if (value && typeof value === 'object') {
    const out: Record<string, unknown> = {}
    for (const [k, v] of Object.entries(value)) {
      out[k] = k === 'id' && typeof v === 'string' ? newId() : freshIds(v)
    }
    return out as T
  }
  return value
}

/** Where a gear recipe goes: loose on the canvas, or into a new gear set. */
export type GearTarget = { as: 'canvas'; replace?: boolean } | { as: 'gearset'; name: string }

/** What adding a recipe to a project will do. */
export interface RecipePlan {
  recipe: Recipe
  /** Flow recipes: the stacks, with new ids, starting at the top left. */
  tree?: CompositionTree
  /** Gear recipes: the fragment, with new ids. */
  gear?: GearExpression
  /** Gear sets and modes the project gains. */
  newGearsets: GearsetInput[]
  newModes: ModeInput[]
  /** Names the project has already: kept as they are. */
  keptGearsets: string[]
  keptModes: string[]
  /** Modes whose shortcut is taken in the project, so they come without it. */
  droppedShortcuts: string[]
  /**
   * Events the recipe registers that the project already does (same phase,
   * same keys). The framework only takes the first registration of each, so
   * two of them means one does nothing: the picker asks which to keep.
   */
  clashes: { label: string; existing: string[] }[]
}

/** What makes two registrations the same event: the phase and its keys. */
function eventKey(registration: Registration): string {
  const keys = registration.keys.map((k) => k.trim().toLowerCase()).filter(Boolean).sort()
  return `${registration.phase}|${keys.join(',')}`
}

/** The project's registrations for the same events as the recipe's, by event. */
function findClashes(incoming: Registration[], existing: Registration[]): RecipePlan['clashes'] {
  const clashes: RecipePlan['clashes'] = []
  for (const registration of incoming) {
    const same = existing.filter((other) => eventKey(other) === eventKey(registration))
    if (same.length) {
      clashes.push({ label: describeRegistration(registration), existing: same.map((other) => other.id) })
    }
  }
  return clashes
}

export function planRecipe(
  recipe: Recipe,
  project: { gearsets: string[]; modes: { name: string; shortcut: string }[]; registrations?: Registration[] },
): RecipePlan {
  const haveSets = new Set(project.gearsets.map(key))
  const haveModes = new Set(project.modes.map((mode) => key(mode.name)))
  const takenKeys = new Set(project.modes.map((mode) => key(mode.shortcut)).filter(Boolean))

  const plan: RecipePlan = {
    recipe,
    newGearsets: [],
    newModes: [],
    keptGearsets: [],
    keptModes: [],
    droppedShortcuts: [],
    clashes: [],
  }

  if (recipe.kind === 'flow') {
    plan.tree = moveTo(freshIds(normalizeTree(recipe.tree)), 0, 0)
    plan.clashes = findClashes(plan.tree.registrations, project.registrations ?? [])
  } else {
    plan.gear = freshIds(normalizeGear(recipe.gear)) ?? { id: newId(), kind: 'empty' }
  }

  for (const set of recipe.gearsets) {
    if (haveSets.has(key(set.name))) {
      plan.keptGearsets.push(set.name)
    } else {
      haveSets.add(key(set.name))
      plan.newGearsets.push({ ...set, gear: freshIds(normalizeGear(set.gear)) })
    }
  }

  for (const mode of recipe.modes) {
    if (haveModes.has(key(mode.name))) {
      plan.keptModes.push(mode.name)
      continue
    }
    haveModes.add(key(mode.name))
    const shortcut = mode.shortcut?.trim() ?? ''
    if (shortcut && takenKeys.has(key(shortcut))) {
      plan.droppedShortcuts.push(mode.name)
      plan.newModes.push({ ...mode, shortcut: undefined })
    } else {
      if (shortcut) takenKeys.add(key(shortcut))
      plan.newModes.push(mode)
    }
  }

  return plan
}

/**
 * The project's tree with the recipe's stacks added below everything already
 * on it, keeping their layout among themselves. The canvas does this better,
 * since it knows how tall each stack is drawn; this is for when there is no
 * canvas to ask.
 */
export function addBelow(existing: CompositionTree, incoming: CompositionTree): CompositionTree {
  const taken = positions(existing)
  const top = taken.length ? Math.max(...taken.map((p) => p.y)) + ROW_HEIGHT : ORIGIN.y
  const placed = moveTo(incoming, ORIGIN.x, top)
  // Existing stacks with no place of their own keep the one the canvas gives
  // them by their order, which appending leaves alone.
  const code = [...(existing.code ?? []), ...(placed.code ?? [])]
  return {
    ...(existing.registrations.length || code.length ? existing : emptyTree()),
    registrations: [...existing.registrations, ...placed.registrations],
    ...(code.length ? { code } : {}),
  }
}
