import type { components } from '~/api/schema.gen'

/**
 * The composition tree, as the editor works on it.
 *
 * The API stores the tree as an opaque JSON document — its shape belongs to
 * the framework target rather than to the backend — so this module is where
 * that shape is actually written down for the client. Gear itself is not
 * redefined here: it is the same `SlotMap` the gearset endpoints take, so an
 * inline set and a named one cannot drift apart.
 *
 * Everything read out of a project goes through `normalizeTree`, because
 * "opaque document" means a tree can be empty, half-written by an older
 * version of this code, or not a tree at all.
 */

export type GearItem = components['schemas']['GearItem']
export type SlotMap = components['schemas']['SlotMap']

/** Bumped when a stored tree needs migrating rather than merely reading. */
export const TREE_VERSION = 1

export interface CompositionTree {
  version: number
  registrations: Registration[]
}

/**
 * A registration is a hat block: the event the gear is for. Phases that take a
 * key are the ones that can be written per spell, weapon skill, or name; the
 * same phase without a key is the default for that event.
 */
export type RegistrationPhase =
  | 'idle'
  | 'engaged'
  | 'fast_cast'
  | 'precast'
  | 'midcast'
  | 'pre_midcast'
  | 'weapon_skill'
  | 'weapon_set'
  | 'util'

export interface PhaseDescriptor {
  value: RegistrationPhase
  label: string
  /** Whether this phase can be narrowed to one spell, skill, or name. */
  takesKey: boolean
  keyLabel: string
}

export const REGISTRATION_PHASES: PhaseDescriptor[] = [
  { value: 'idle', label: 'Idle', takesKey: false, keyLabel: '' },
  { value: 'engaged', label: 'Engaged', takesKey: false, keyLabel: '' },
  { value: 'fast_cast', label: 'Fast Cast', takesKey: false, keyLabel: '' },
  { value: 'precast', label: 'Precast', takesKey: true, keyLabel: 'Spell or ability' },
  { value: 'midcast', label: 'Midcast', takesKey: true, keyLabel: 'Spell or ability' },
  { value: 'pre_midcast', label: 'Pre-Midcast', takesKey: true, keyLabel: 'Spell or ability' },
  { value: 'weapon_skill', label: 'Weapon Skill', takesKey: true, keyLabel: 'Weapon skill' },
  { value: 'weapon_set', label: 'Weapon Set', takesKey: true, keyLabel: 'Set name' },
  { value: 'util', label: 'Util', takesKey: true, keyLabel: 'Name' },
]

export interface Registration {
  id: string
  phase: RegistrationPhase
  key?: string
  description?: string
  gear: GearExpression
}

export type GearExpressionKind =
  | 'gearset'
  | 'named_gearset'
  | 'mode_switch'
  | 'when'
  | 'combine'
  | 'empty'

export interface GearSetNode {
  id: string
  kind: 'gearset'
  description?: string
  slots: SlotMap
}

export interface NamedGearsetNode {
  id: string
  kind: 'named_gearset'
  description?: string
  name: string
  /** Where the name is looked up: this project, or the account library. */
  scope: 'project' | 'library'
}

export interface ModeBranch {
  id: string
  value: string
  gear: GearExpression
}

export interface ModeSwitchNode {
  id: string
  kind: 'mode_switch'
  description?: string
  mode: string
  branches: ModeBranch[]
}

export interface WhenNode {
  id: string
  kind: 'when'
  description?: string
  predicate: Predicate
  then: GearExpression
  otherwise?: GearExpression
}

export interface CombineNode {
  id: string
  kind: 'combine'
  description?: string
  items: GearExpression[]
}

export interface EmptyNode {
  id: string
  kind: 'empty'
  description?: string
}

export type GearExpression =
  | GearSetNode
  | NamedGearsetNode
  | ModeSwitchNode
  | WhenNode
  | CombineNode
  | EmptyNode

/**
 * Predicates are the leaves the `when` block branches on. The design also
 * calls for `and` / `or` / `not` over these; the first canvas keeps to the
 * leaves, and a tree written by a later version keeps its own shape here
 * because normalization only replaces what it cannot read.
 */
export type Predicate =
  | { kind: 'mode_is'; mode: string; value: string }
  | { kind: 'buff_active'; buff: string }
  | { kind: 'status_is'; status: string }

export type PredicateKind = Predicate['kind']

export const PREDICATE_KINDS: { value: PredicateKind; label: string }[] = [
  { value: 'mode_is', label: 'Mode is' },
  { value: 'buff_active', label: 'Buff is active' },
  { value: 'status_is', label: 'Status is' },
]

export const EXPRESSION_KINDS: { value: GearExpressionKind; label: string; hint: string }[] = [
  { value: 'gearset', label: 'Gear Set', hint: 'Equipment written out slot by slot' },
  { value: 'named_gearset', label: 'Named Gear Set', hint: 'A set defined elsewhere, by name' },
  { value: 'mode_switch', label: 'Mode Switch', hint: 'One branch per value of a mode' },
  { value: 'when', label: 'When', hint: 'Gear that applies only if a condition holds' },
  { value: 'combine', label: 'And Combine', hint: 'Layer sets, later ones winning' },
  { value: 'empty', label: 'Empty Gear', hint: 'Deliberately no gear' },
]

/** Equipment slots, in the order GearSwap conventionally writes them. */
export const GEAR_SLOTS = [
  'main',
  'sub',
  'range',
  'ammo',
  'head',
  'neck',
  'left_ear',
  'right_ear',
  'body',
  'hands',
  'left_ring',
  'right_ring',
  'back',
  'waist',
  'legs',
  'feet',
] as const

export function newId(): string {
  return crypto.randomUUID()
}

export function emptyTree(): CompositionTree {
  return { version: TREE_VERSION, registrations: [] }
}

export function newExpression(kind: GearExpressionKind): GearExpression {
  const id = newId()
  switch (kind) {
    case 'gearset':
      return { id, kind, slots: {} }
    case 'named_gearset':
      return { id, kind, name: '', scope: 'project' }
    case 'mode_switch':
      return { id, kind, mode: '', branches: [newBranch()] }
    case 'when':
      return { id, kind, predicate: newPredicate('mode_is'), then: newExpression('gearset') }
    case 'combine':
      return { id, kind, items: [newExpression('gearset')] }
    case 'empty':
      return { id, kind }
  }
}

export function newBranch(value = ''): ModeBranch {
  return { id: newId(), value, gear: newExpression('gearset') }
}

export function newPredicate(kind: PredicateKind): Predicate {
  switch (kind) {
    case 'mode_is':
      return { kind, mode: '', value: '' }
    case 'buff_active':
      return { kind, buff: '' }
    case 'status_is':
      return { kind, status: '' }
  }
}

export function newRegistration(phase: RegistrationPhase = 'idle', key?: string): Registration {
  const registration: Registration = { id: newId(), phase, gear: newExpression('gearset') }
  if (key) {
    registration.key = key
  }
  return registration
}

/** How a registration reads as a block heading. */
export function describeRegistration(registration: Registration): string {
  const phase = REGISTRATION_PHASES.find((entry) => entry.value === registration.phase)
  const label = phase?.label ?? registration.phase
  if (registration.key) {
    return `${label} · ${registration.key}`
  }
  return phase?.takesKey ? `Default ${label}` : label
}

export function describeExpression(kind: GearExpressionKind): string {
  return EXPRESSION_KINDS.find((entry) => entry.value === kind)?.label ?? kind
}

/**
 * Reads whatever the API returned into a tree this editor can edit.
 *
 * A tree is an opaque document: it can be `{}` for a new project, or carry
 * fields this version does not know about. Anything unreadable is replaced
 * with an empty equivalent rather than throwing, because refusing to open a
 * project is a worse answer than opening it with one block reset.
 */
export function normalizeTree(raw: unknown): CompositionTree {
  const source = isRecord(raw) ? raw : {}
  const registrations = Array.isArray(source.registrations) ? source.registrations : []

  return {
    version: typeof source.version === 'number' ? source.version : TREE_VERSION,
    registrations: registrations.map(normalizeRegistration),
  }
}

function normalizeRegistration(raw: unknown): Registration {
  const source = isRecord(raw) ? raw : {}
  const phase = REGISTRATION_PHASES.some((entry) => entry.value === source.phase)
    ? (source.phase as RegistrationPhase)
    : 'idle'

  const registration: Registration = {
    id: typeof source.id === 'string' ? source.id : newId(),
    phase,
    gear: normalizeExpression(source.gear),
  }
  if (typeof source.key === 'string' && source.key !== '') {
    registration.key = source.key
  }
  if (typeof source.description === 'string' && source.description !== '') {
    registration.description = source.description
  }
  return registration
}

function normalizeExpression(raw: unknown): GearExpression {
  const source = isRecord(raw) ? raw : {}
  const id = typeof source.id === 'string' ? source.id : newId()
  const description = typeof source.description === 'string' ? source.description : undefined

  switch (source.kind) {
    case 'gearset':
      return { id, kind: 'gearset', description, slots: normalizeSlots(source.slots) }

    case 'named_gearset':
      return {
        id,
        kind: 'named_gearset',
        description,
        name: typeof source.name === 'string' ? source.name : '',
        scope: source.scope === 'library' ? 'library' : 'project',
      }

    case 'mode_switch': {
      const branches = Array.isArray(source.branches) ? source.branches : []
      return {
        id,
        kind: 'mode_switch',
        description,
        mode: typeof source.mode === 'string' ? source.mode : '',
        branches: branches.length ? branches.map(normalizeBranch) : [newBranch()],
      }
    }

    case 'when':
      return {
        id,
        kind: 'when',
        description,
        predicate: normalizePredicate(source.predicate),
        then: normalizeExpression(source.then),
        otherwise: source.otherwise === undefined ? undefined : normalizeExpression(source.otherwise),
      }

    case 'combine': {
      const items = Array.isArray(source.items) ? source.items : []
      return {
        id,
        kind: 'combine',
        description,
        items: items.length ? items.map(normalizeExpression) : [newExpression('gearset')],
      }
    }

    case 'empty':
      return { id, kind: 'empty', description }

    default:
      // Including the case where a registration has no gear at all.
      return { id, kind: 'empty', description }
  }
}

function normalizeBranch(raw: unknown): ModeBranch {
  const source = isRecord(raw) ? raw : {}
  return {
    id: typeof source.id === 'string' ? source.id : newId(),
    value: typeof source.value === 'string' ? source.value : '',
    gear: normalizeExpression(source.gear),
  }
}

function normalizePredicate(raw: unknown): Predicate {
  const source = isRecord(raw) ? raw : {}
  switch (source.kind) {
    case 'buff_active':
      return { kind: 'buff_active', buff: typeof source.buff === 'string' ? source.buff : '' }
    case 'status_is':
      return { kind: 'status_is', status: typeof source.status === 'string' ? source.status : '' }
    case 'mode_is':
      return {
        kind: 'mode_is',
        mode: typeof source.mode === 'string' ? source.mode : '',
        value: typeof source.value === 'string' ? source.value : '',
      }
    default:
      return newPredicate('mode_is')
  }
}

/**
 * Tidies a tree for storage: whitespace off every field, and the fields that
 * mean nothing when blank left out entirely.
 *
 * Editors commit as you type, so trimming has to happen here rather than per
 * keystroke — trimming a field while it is being typed into eats the space
 * between "Volte" and "Cap".
 */
export function trimTree(tree: CompositionTree): CompositionTree {
  return {
    version: tree.version,
    registrations: tree.registrations.map((registration) => ({
      ...registration,
      key: blankToUndefined(registration.key),
      description: blankToUndefined(registration.description),
      gear: trimExpression(registration.gear),
    })),
  }
}

function trimExpression(node: GearExpression): GearExpression {
  const description = blankToUndefined(node.description)

  switch (node.kind) {
    case 'gearset':
      return { ...node, description, slots: trimSlots(node.slots) }
    case 'named_gearset':
      return { ...node, description, name: node.name.trim() }
    case 'mode_switch':
      return {
        ...node,
        description,
        mode: node.mode.trim(),
        branches: node.branches.map((branch) => ({
          ...branch,
          value: branch.value.trim(),
          gear: trimExpression(branch.gear),
        })),
      }
    case 'when':
      return {
        ...node,
        description,
        predicate: trimPredicate(node.predicate),
        then: trimExpression(node.then),
        otherwise: node.otherwise ? trimExpression(node.otherwise) : undefined,
      }
    case 'combine':
      return { ...node, description, items: node.items.map(trimExpression) }
    case 'empty':
      return { ...node, description }
  }
}

function trimPredicate(predicate: Predicate): Predicate {
  switch (predicate.kind) {
    case 'mode_is':
      return { ...predicate, mode: predicate.mode.trim(), value: predicate.value.trim() }
    case 'buff_active':
      return { ...predicate, buff: predicate.buff.trim() }
    case 'status_is':
      return { ...predicate, status: predicate.status.trim() }
  }
}

/** Drops slots whose item name is only whitespace; they equip nothing. */
function trimSlots(slots: SlotMap): SlotMap {
  const trimmed: SlotMap = {}
  for (const [slot, item] of Object.entries(slots)) {
    const name = item.name.trim()
    if (name !== '') {
      trimmed[slot] = { ...item, name }
    }
  }
  return trimmed
}

function blankToUndefined(value: string | undefined): string | undefined {
  const trimmed = value?.trim()
  return trimmed === '' ? undefined : trimmed
}

/** Keeps whole gear items, including augments this editor does not surface. */
export function normalizeSlots(raw: unknown): SlotMap {
  if (!isRecord(raw)) {
    return {}
  }

  const slots: SlotMap = {}
  for (const [slot, value] of Object.entries(raw)) {
    if (typeof value === 'string') {
      slots[slot] = { name: value }
      continue
    }
    if (isRecord(value) && typeof value.name === 'string') {
      slots[slot] = value as GearItem
    }
  }
  return slots
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}
