/**
 * The composition tree, as the editor works on it.
 *
 * The database stores the tree as an opaque JSON document — its shape belongs
 * to the framework target rather than to the storage layer — so this module is
 * where that shape is actually written down. Gear is one `SlotMap` type, used
 * by inline sets and named ones alike, so the two cannot drift apart.
 *
 * Everything read out of a project goes through `normalizeTree`, because
 * "opaque document" means a tree can be empty, half-written by an older
 * version of this code, or not a tree at all.
 */

export interface GearItem {
  name: string
  augments?: string[]
  bag?: string
  priority?: number
}

export type SlotMap = Record<string, GearItem>

/** Bumped when a stored tree needs migrating rather than merely reading. */
export const TREE_VERSION = 1

export interface CompositionTree {
  version: number
  registrations: Registration[]
  /**
   * Lua of the author's own, placed in the file around everything generated.
   * Absent means a project that has none, which is most of them.
   */
  code?: CodePlacement[]
  /**
   * Blocks left on the canvas outside any registration, as the canvas saved
   * them. They do nothing in the file; they are kept so that setting something
   * aside mid-edit doesn't lose it on the next save.
   */
  loose?: unknown[]
}

/** Which end of the generated file a run of Lua belongs at. */
export type CodePosition = 'top' | 'bottom'

/**
 * A run of Lua written by hand.
 *
 * The Lab generates a file, and there is always something the generator has no
 * word for — a helper function, a `windower.register_event`, a table someone
 * keeps their own way. Rather than pretend otherwise, the tree carries the
 * text as it was typed and the generator writes it out untouched. Nothing here
 * is parsed or checked: it is the author's Lua, and it is their mistake to
 * make.
 */
export interface CodeBlock {
  id: string
  source: string
}

/** Lua of one's own, and where in the file it goes. */
export interface CodePlacement {
  id: string
  position: CodePosition
  /** In the order they were stacked, which is the order they are written. */
  blocks: CodeBlock[]
  x?: number
  y?: number
}

/**
 * A registration is a hat block: the event the gear is for.
 *
 * How many keys a phase takes is the framework's business, not a preference.
 * Idle and engaged have one set each. A status set is written per status. The
 * casting phases and weapon skills have an `_all` form that registers one set
 * against a list of keys, so those take as many as you like. Weapon sets and
 * utility sets are named one at a time, because that name is how they are
 * asked for in game.
 */
export type RegistrationPhase =
  | 'idle'
  | 'engaged'
  | 'status'
  | 'fast_cast'
  | 'precast'
  | 'midcast'
  | 'pre_midcast'
  | 'weapon_skill'
  | 'weapon_set'
  | 'util'

export type PhaseKeys = 'none' | 'one' | 'many'

export interface PhaseDescriptor {
  value: RegistrationPhase
  label: string
  keys: PhaseKeys
  keyLabel: string
  /** Suggestions for the key, where the set of them is known. */
  suggestions?: readonly string[]
  /** What the phase is for, in a sentence, for the block's tooltip. */
  help: string
}

/** Utility sets the framework has its own commands for. */
export const UTILITY_SETS = ['warp', 'nexus', 'speed'] as const

export const REGISTRATION_PHASES: PhaseDescriptor[] = [
  {
    value: 'idle',
    label: 'Idle',
    keys: 'none',
    keyLabel: '',
    help: 'What you wear standing around, weapon away.',
  },
  {
    value: 'engaged',
    label: 'Engaged',
    keys: 'none',
    keyLabel: '',
    help: 'What you wear while fighting.',
  },
  {
    value: 'status',
    label: 'Status',
    keys: 'one',
    keyLabel: 'Status',
    suggestions: ['Idle', 'Engaged', 'Resting', 'Dead'],
    help: 'What you wear in one status, such as Resting. Type the status in the box.',
  },
  {
    value: 'fast_cast',
    label: 'Fast Cast',
    keys: 'many',
    keyLabel: 'Spells or abilities',
    help: 'Worn the moment you start casting magic, to cut casting time. Name spells in the box (e.g. Cure IV, AllCure, WhiteMagic), or leave it blank for every magic spell: white, black, blue magic and the like. Ninjutsu, songs and geomancy never reach fast cast; give them a Precast event of their own.',
  },
  {
    value: 'precast',
    label: 'Precast',
    keys: 'many',
    keyLabel: 'Spells or abilities',
    help: 'Worn as an action starts: job abilities, ranged attacks, and spells before they are cast. Name actions in the box, or leave it blank for all of them.',
  },
  {
    value: 'midcast',
    label: 'Midcast',
    keys: 'many',
    keyLabel: 'Spells or abilities',
    help: 'Worn while a spell takes effect: potency, accuracy, duration. Name spells in the box (e.g. Cure IV, AllCure, Healing Magic), or leave it blank for every spell.',
  },
  {
    value: 'pre_midcast',
    label: 'Pre-Midcast',
    keys: 'many',
    keyLabel: 'Spells or abilities',
    help: 'The same gear for both precast and midcast, for actions that need one set throughout. Name the actions in the box.',
  },
  {
    value: 'weapon_skill',
    label: 'Weapon Skill',
    keys: 'many',
    keyLabel: 'Weapon skills',
    help: 'Worn when you use a weapon skill. Name weapon skills in the box, or leave it blank for all of them.',
  },
  {
    value: 'weapon_set',
    label: 'Weapon Set',
    keys: 'one',
    keyLabel: 'Set name',
    help: 'Weapons you can switch to in game. Give the set a name in the box; leave it blank for the weapons you start with.',
  },
  {
    value: 'util',
    label: 'Util',
    keys: 'one',
    keyLabel: 'Name',
    suggestions: UTILITY_SETS,
    help: 'Gear you put on by command, such as warp or speed: //gs c util NAME. Type its name in the box.',
  },
]

export interface Registration {
  id: string
  phase: RegistrationPhase
  /**
   * What this applies to: spells, weapon skills, or a name. Empty is the
   * default set for the phase, and more than one generates the framework's
   * `_all` form.
   */
  keys: string[]
  description?: string
  /**
   * What to wear. Absent means the socket was left empty, which is not the
   * same as the `empty` node: that one is gear someone chose to write down —
   * "no gear, deliberately" — and it stays on the canvas as a block.
   */
  gear?: GearExpression
  /**
   * Lua written immediately before and after this registration's own line,
   * inside `get_sets`. A block attached above the registration is `before`
   * and one attached below is `after`, which is how it reads on the canvas.
   */
  before?: CodeBlock[]
  after?: CodeBlock[]
  /**
   * Where this sits on the canvas. Layout is part of the document: a tree
   * that comes back rearranged is a tree someone has to read again.
   */
  x?: number
  y?: number
}

export type GearExpressionKind =
  | 'gearset'
  | 'named_gearset'
  | 'mode_switch'
  | 'when'
  | 'combine'
  | 'choose_first'
  | 'choose_all'
  | 'empty'

export interface GearSetNode {
  id: string
  kind: 'gearset'
  description?: string
  slots: SlotMap
}

/**
 * Where a referenced set is looked up. `path` is the framework's own form: a
 * dotted path into the sets table, such as `weapons.th` or `util.warp`, which
 * reaches anything registered anywhere rather than only the named sets.
 */
export type GearsetScope = 'project' | 'library' | 'path'

export interface NamedGearsetNode {
  id: string
  kind: 'named_gearset'
  description?: string
  name: string
  scope: GearsetScope
}

export interface ModeBranch {
  id: string
  value: string
  /** Absent means the branch's socket is empty; see Registration.gear. */
  gear?: GearExpression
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
  /**
   * What has to hold. Absent means the "only when" socket is empty, the same
   * way an empty gear socket is absent rather than a node of its own.
   */
  predicate?: Predicate
  /** Absent means the socket is empty; see Registration.gear. */
  then?: GearExpression
  otherwise?: GearExpression
}

export interface CombineNode {
  id: string
  kind: 'combine'
  description?: string
  items: GearExpression[]
}

/**
 * One option of a choosing block: gear, when it applies, and how early it is
 * considered. The framework sorts options by priority and then takes the
 * first that produces gear, or combines every one that does.
 */
export interface SelectorOption {
  id: string
  /** Absent means the option always applies. */
  when?: Predicate
  priority: number
  /** Absent means the option's socket is empty; see Registration.gear. */
  gear?: GearExpression
}

export interface ChooseNode {
  id: string
  kind: 'choose_first' | 'choose_all'
  description?: string
  options: SelectorOption[]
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
  | ChooseNode
  | EmptyNode

/**
 * Predicates are what a `when` block branches on.
 *
 * The names and shapes are the framework's, so a condition here is the
 * condition that gets generated rather than a translation of one: `buff`, not
 * "buff is active". Two of them — `all` and `any` — hold other predicates, so
 * a condition is a tree rather than a single test, matching the framework's
 * default-all logic with `any()` and its and/or grouping.
 *
 * There is no `not`. The framework has none either: negation is a predicate
 * that asks the opposite question (`has_pet` false), or the `otherwise` side
 * of the block.
 */
export type Predicate =
  | PredicateGroup
  | TextPredicate
  | ListPredicate
  | FlagPredicate
  | StatPredicate
  | ModePredicate

export interface PredicateGroup {
  id: string
  /** `all` is every test passing; `any` is one of them. */
  kind: 'all' | 'any'
  tests: Predicate[]
}

/** Predicates that ask about one name: a spell, a buff, an element. */
export type TextPredicateKind =
  | 'phase'
  | 'spell_name'
  | 'spell_type'
  | 'action_type'
  | 'key'
  | 'status'
  | 'subjob'
  | 'buff'
  | 'weather'
  | 'day'

export interface TextPredicate {
  id: string
  kind: TextPredicateKind
  value: string
}

/** Predicates that ask about a list of names, matching any of them. */
export type ListPredicateKind = 'spell_name_any' | 'spell_type_any' | 'any_key'

export interface ListPredicate {
  id: string
  kind: ListPredicateKind
  values: string[]
}

/** Predicates that are true or false about the world. */
export interface FlagPredicate {
  id: string
  kind: 'has_pet' | 'target_self'
  value: boolean
}

/** The comparisons the framework accepts, in its own spelling. */
export type ComparisonOp = '==' | '~=' | '>' | '<' | '>=' | '<='

export const COMPARISON_OPS: { value: ComparisonOp; label: string }[] = [
  { value: '<', label: 'is under' },
  { value: '<=', label: 'is at most' },
  { value: '==', label: 'is exactly' },
  { value: '~=', label: 'is not' },
  { value: '>=', label: 'is at least' },
  { value: '>', label: 'is over' },
]

/** Percentages of the player: hit points, tactical points, magic points. */
export interface StatPredicate {
  id: string
  kind: 'hpp' | 'tp' | 'mpp'
  op: ComparisonOp
  value: number
}

/**
 * Mode equality. The framework also has a comparing form, `mode(name, op,
 * value)`, which only means anything for numbers; a mode here holds strings
 * or a boolean, so equality is the whole of it.
 */
export interface ModePredicate {
  id: string
  kind: 'mode_is'
  mode: string
  value: string
}

export type PredicateKind = Predicate['kind']

export interface PredicateDescriptor {
  value: PredicateKind
  label: string
  /** How the editor groups them in the picker. */
  section: 'Structure' | 'Spell' | 'Player' | 'World' | 'Modes'
  /** Placeholder for the value field, where there is one. */
  hint?: string
  /** Suggestions offered for the value, where the set is known. */
  suggestions?: readonly string[]
}

/** The phases the framework runs, which `phase` matches against. */
export const CONTEXT_PHASES = [
  'precast',
  'midcast',
  'aftercast',
  'pet_midcast',
  'pet_aftercast',
  'pet_change',
  'status_change',
  'self_command',
] as const

/** Player statuses, as GearSwap reports them. */
export const PLAYER_STATUSES = ['Idle', 'Engaged', 'Resting', 'Dead'] as const

/** Elements, for weather and day. */
export const ELEMENTS = [
  'Fire',
  'Ice',
  'Wind',
  'Earth',
  'Lightning',
  'Water',
  'Light',
  'Dark',
] as const

/** The spell types a registration or condition is likely to name. */
export const SPELL_TYPES = [
  'WhiteMagic',
  'BlackMagic',
  'Ninjutsu',
  'BlueMagic',
  'BardSong',
  'SummonerPact',
  'Geomancy',
  'Trust',
  'JobAbility',
  'WeaponSkill',
  'Item',
] as const

export const PREDICATE_KINDS: PredicateDescriptor[] = [
  { value: 'all', label: 'All of…', section: 'Structure' },
  { value: 'any', label: 'Any of…', section: 'Structure' },

  { value: 'spell_name', label: 'Spell is', section: 'Spell', hint: 'e.g. Cure IV' },
  { value: 'spell_name_any', label: 'Spell is one of', section: 'Spell', hint: 'e.g. Cure IV' },
  {
    value: 'spell_type',
    label: 'Spell type is',
    section: 'Spell',
    hint: 'e.g. WhiteMagic',
    suggestions: SPELL_TYPES,
  },
  {
    value: 'spell_type_any',
    label: 'Spell type is one of',
    section: 'Spell',
    hint: 'e.g. WhiteMagic',
    suggestions: SPELL_TYPES,
  },
  { value: 'action_type', label: 'Action type is', section: 'Spell', hint: 'e.g. Magic' },
  // A key is anything the framework looked the action up by: the spell name,
  // a family such as AllCure, a category such as ElementalNinjutsu, the spell
  // type, or its skill.
  { value: 'key', label: 'Key matched', section: 'Spell', hint: 'e.g. AllCure' },
  { value: 'any_key', label: 'Any key matched', section: 'Spell', hint: 'e.g. AllCure' },
  {
    value: 'phase',
    label: 'Phase is',
    section: 'Spell',
    hint: 'e.g. midcast',
    suggestions: CONTEXT_PHASES,
  },

  {
    value: 'status',
    label: 'Status is',
    section: 'Player',
    hint: 'e.g. Engaged',
    suggestions: PLAYER_STATUSES,
  },
  { value: 'buff', label: 'Buff is active', section: 'Player', hint: 'e.g. Aftermath' },
  { value: 'subjob', label: 'Subjob is', section: 'Player', hint: 'e.g. NIN' },
  { value: 'has_pet', label: 'Has a pet', section: 'Player' },
  { value: 'target_self', label: 'Targets self', section: 'Player' },
  { value: 'hpp', label: 'HP %', section: 'Player' },
  { value: 'tp', label: 'TP', section: 'Player' },
  { value: 'mpp', label: 'MP %', section: 'Player' },

  { value: 'weather', label: 'Weather is', section: 'World', suggestions: ELEMENTS },
  { value: 'day', label: 'Day is', section: 'World', suggestions: ELEMENTS },

  { value: 'mode_is', label: 'Mode is', section: 'Modes' },
]

/** The sections, in the order the picker offers them. */
export const PREDICATE_SECTIONS = ['Structure', 'Spell', 'Player', 'World', 'Modes'] as const

export function describePredicate(kind: PredicateKind): string {
  return PREDICATE_KINDS.find((entry) => entry.value === kind)?.label ?? kind
}

export function predicateDescriptor(kind: PredicateKind): PredicateDescriptor | undefined {
  return PREDICATE_KINDS.find((entry) => entry.value === kind)
}

export function isPredicateGroup(predicate: Predicate): predicate is PredicateGroup {
  return predicate.kind === 'all' || predicate.kind === 'any'
}

const TEXT_PREDICATE_KINDS: TextPredicateKind[] = [
  'phase',
  'spell_name',
  'spell_type',
  'action_type',
  'key',
  'status',
  'subjob',
  'buff',
  'weather',
  'day',
]

const LIST_PREDICATE_KINDS: ListPredicateKind[] = ['spell_name_any', 'spell_type_any', 'any_key']
const FLAG_PREDICATE_KINDS = ['has_pet', 'target_self'] as const
const STAT_PREDICATE_KINDS = ['hpp', 'tp', 'mpp'] as const

export const EXPRESSION_KINDS: { value: GearExpressionKind; label: string; hint: string }[] = [
  { value: 'gearset', label: 'Gear Set', hint: 'Equipment written out slot by slot' },
  { value: 'named_gearset', label: 'Named Gear Set', hint: 'A set defined elsewhere, by name' },
  { value: 'mode_switch', label: 'Mode Switch', hint: 'One branch per value of a mode' },
  { value: 'when', label: 'When', hint: 'Gear that applies only if a condition holds' },
  { value: 'combine', label: 'And Combine', hint: 'Layer sets, later ones winning' },
  { value: 'choose_first', label: 'Choose First', hint: 'The first option that applies' },
  { value: 'choose_all', label: 'Choose All', hint: 'Every option that applies, layered' },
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
    case 'choose_first':
    case 'choose_all':
      return { id, kind, options: [newOption()] }
    case 'empty':
      return { id, kind }
  }
}

export function newBranch(value = ''): ModeBranch {
  return { id: newId(), value, gear: newExpression('gearset') }
}

export function newOption(priority = 0): SelectorOption {
  return { id: newId(), priority, gear: newExpression('gearset') }
}

export function newPredicate(kind: PredicateKind): Predicate {
  const id = newId()

  if (kind === 'all' || kind === 'any') {
    return { id, kind, tests: [newPredicate('spell_name')] }
  }
  if (TEXT_PREDICATE_KINDS.includes(kind as TextPredicateKind)) {
    return { id, kind: kind as TextPredicateKind, value: '' }
  }
  if (LIST_PREDICATE_KINDS.includes(kind as ListPredicateKind)) {
    return { id, kind: kind as ListPredicateKind, values: [] }
  }
  if (kind === 'has_pet' || kind === 'target_self') {
    return { id, kind, value: true }
  }
  if (kind === 'hpp' || kind === 'tp' || kind === 'mpp') {
    return { id, kind, op: '<', value: kind === 'tp' ? 1000 : 50 }
  }
  return { id, kind: 'mode_is', mode: '', value: '' }
}

export function newRegistration(phase: RegistrationPhase = 'idle', keys: string[] = []): Registration {
  return { id: newId(), phase, keys, gear: newExpression('gearset') }
}

export function phaseDescriptor(phase: RegistrationPhase): PhaseDescriptor | undefined {
  return REGISTRATION_PHASES.find((entry) => entry.value === phase)
}

/** How a registration reads as a block heading. */
export function describeRegistration(registration: Registration): string {
  const phase = phaseDescriptor(registration.phase)
  const label = phase?.label ?? registration.phase
  const keys = registration.keys.filter((key) => key.trim() !== '')

  if (keys.length === 0) {
    return phase?.keys === 'none' ? label : `Default ${label}`
  }
  if (keys.length <= 3) {
    return `${label} · ${keys.join(', ')}`
  }
  return `${label} · ${keys.slice(0, 3).join(', ')} and ${keys.length - 3} more`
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
  const code = Array.isArray(source.code) ? source.code.map(normalizeCodePlacement) : []

  const tree: CompositionTree = {
    version: typeof source.version === 'number' ? source.version : TREE_VERSION,
    registrations: registrations.map(normalizeRegistration),
  }
  // A project with no Lua of its own says nothing rather than saying "none":
  // the field arrived later than the tree did, and a tree that grows an empty
  // list on every read is a tree that looks edited every time it is opened.
  if (code.length > 0) {
    tree.code = code
  }
  return tree
}

function normalizeCodePlacement(raw: unknown): CodePlacement {
  const source = isRecord(raw) ? raw : {}
  const blocks = Array.isArray(source.blocks) ? source.blocks : []

  const placement: CodePlacement = {
    id: typeof source.id === 'string' ? source.id : newId(),
    position: source.position === 'bottom' ? 'bottom' : 'top',
    blocks: blocks.map(normalizeCodeBlock),
  }
  if (typeof source.x === 'number' && typeof source.y === 'number') {
    placement.x = source.x
    placement.y = source.y
  }
  return placement
}

function normalizeCodeBlock(raw: unknown): CodeBlock {
  const source = isRecord(raw) ? raw : {}
  return {
    id: typeof source.id === 'string' ? source.id : newId(),
    // Whatever was typed, as it was typed. Lua cares about none of it, but
    // whoever wrote it laid it out on purpose.
    source: typeof source.source === 'string' ? source.source : '',
  }
}

/** Lua attached to a registration, which is a list or it is nothing. */
function normalizeCodeBlocks(raw: unknown): CodeBlock[] | undefined {
  if (!Array.isArray(raw) || raw.length === 0) {
    return undefined
  }
  return raw.map(normalizeCodeBlock)
}

function normalizeRegistration(raw: unknown): Registration {
  const source = isRecord(raw) ? raw : {}
  const phase = REGISTRATION_PHASES.some((entry) => entry.value === source.phase)
    ? (source.phase as RegistrationPhase)
    : 'idle'

  // A registration used to carry a single `key`; a list says the same thing
  // about one key and more besides.
  const keys = Array.isArray(source.keys)
    ? source.keys.filter((key): key is string => typeof key === 'string')
    : typeof source.key === 'string' && source.key !== ''
      ? [source.key]
      : []

  const registration: Registration = {
    id: typeof source.id === 'string' ? source.id : newId(),
    phase,
    keys,
    gear: normalizeOptionalExpression(source.gear),
  }
  if (typeof source.description === 'string' && source.description !== '') {
    registration.description = source.description
  }
  const before = normalizeCodeBlocks(source.before)
  if (before) {
    registration.before = before
  }
  const after = normalizeCodeBlocks(source.after)
  if (after) {
    registration.after = after
  }
  if (typeof source.x === 'number' && typeof source.y === 'number') {
    registration.x = source.x
    registration.y = source.y
  }
  return registration
}

/**
 * Reads gear that may not be there. A socket someone left empty is stored as
 * nothing at all, so nothing is what it reads back as — turning it into an
 * `empty` node here is what used to put a block on the canvas that nobody
 * asked for and deleting could not remove, since the next read put it back.
 */
function normalizeOptionalExpression(raw: unknown): GearExpression | undefined {
  return raw === undefined || raw === null ? undefined : normalizeExpression(raw)
}

/**
 * Reads a gear set's own document, which is one gear expression rather than a
 * whole tree: a set holds what a registration wears, so it is read the same
 * way, and a set with nothing in it reads as nothing.
 */
export function normalizeGear(raw: unknown): GearExpression | undefined {
  if (!isRecord(raw) || raw.kind === undefined) {
    return undefined
  }
  return normalizeExpression(raw)
}

/** Tidies a gear set's document on the way to the server; see trimTree. */
export function trimGear(gear: GearExpression | undefined): GearExpression | undefined {
  return gear && trimExpression(gear)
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
        scope:
          source.scope === 'library' || source.scope === 'path'
            ? (source.scope as GearsetScope)
            : 'project',
      }

    case 'mode_switch': {
      const branches = Array.isArray(source.branches) ? source.branches : []
      return {
        id,
        kind: 'mode_switch',
        description,
        mode: typeof source.mode === 'string' ? source.mode : '',
        // No branches is a mode switch nobody has filled in yet, which the
        // canvas draws as an empty socket. Inventing one here would put a
        // branch back every time the project was read.
        branches: branches.map(normalizeBranch),
      }
    }

    case 'when':
      return {
        id,
        kind: 'when',
        description,
        predicate: source.predicate === undefined || source.predicate === null
          ? undefined
          : normalizePredicate(source.predicate),
        then: normalizeOptionalExpression(source.then),
        otherwise: normalizeOptionalExpression(source.otherwise),
      }

    case 'combine': {
      const items = Array.isArray(source.items) ? source.items : []
      return {
        id,
        kind: 'combine',
        description,
        items: items.map(normalizeExpression),
      }
    }

    case 'choose_first':
    case 'choose_all': {
      const options = Array.isArray(source.options) ? source.options : []
      return {
        id,
        kind: source.kind,
        description,
        options: options.map(normalizeOption),
      }
    }

    case 'empty':
      return { id, kind: 'empty', description }

    default:
      // Gear this editor cannot read becomes a visible empty node rather than
      // disappearing. Gear that is not there at all never reaches here.
      return { id, kind: 'empty', description }
  }
}

function normalizeOption(raw: unknown): SelectorOption {
  const source = isRecord(raw) ? raw : {}
  const option: SelectorOption = {
    id: typeof source.id === 'string' ? source.id : newId(),
    priority: typeof source.priority === 'number' ? source.priority : 0,
    gear: normalizeOptionalExpression(source.gear),
  }
  if (source.when !== undefined) {
    option.when = normalizePredicate(source.when)
  }
  return option
}

function normalizeBranch(raw: unknown): ModeBranch {
  const source = isRecord(raw) ? raw : {}
  return {
    id: typeof source.id === 'string' ? source.id : newId(),
    value: typeof source.value === 'string' ? source.value : '',
    gear: normalizeOptionalExpression(source.gear),
  }
}

/**
 * Reads a stored condition.
 *
 * The first cut of the editor spelled three of these its own way; those are
 * translated rather than thrown away, since a tree written last week is still
 * a tree. Anything else unreadable becomes an empty spell-name test, which is
 * visible and harmless, rather than silently dropping the branch.
 */
function normalizePredicate(raw: unknown): Predicate {
  const source = isRecord(raw) ? raw : {}
  const id = typeof source.id === 'string' ? source.id : newId()
  const text = (key: string) => (typeof source[key] === 'string' ? (source[key] as string) : '')

  // Renamed in the move to the framework's own vocabulary.
  const kind = source.kind === 'buff_active'
    ? 'buff'
    : source.kind === 'status_is'
      ? 'status'
      : source.kind

  if (kind === 'all' || kind === 'any') {
    const tests = Array.isArray(source.tests) ? source.tests : []
    return {
      id,
      kind,
      // As with branches and options: an empty group is drawn as empty holes,
      // and filling one in here would put a condition back every read.
      tests: tests.map(normalizePredicate),
    }
  }

  if (TEXT_PREDICATE_KINDS.includes(kind as TextPredicateKind)) {
    // `buff_active` carried its name in `buff`, `status_is` in `status`.
    const value = text('value') || text('buff') || text('status')
    return { id, kind: kind as TextPredicateKind, value }
  }

  if (LIST_PREDICATE_KINDS.includes(kind as ListPredicateKind)) {
    const values = Array.isArray(source.values) ? source.values : []
    return {
      id,
      kind: kind as ListPredicateKind,
      values: values.filter((value): value is string => typeof value === 'string'),
    }
  }

  if (FLAG_PREDICATE_KINDS.includes(kind as (typeof FLAG_PREDICATE_KINDS)[number])) {
    return {
      id,
      kind: kind as (typeof FLAG_PREDICATE_KINDS)[number],
      value: source.value !== false,
    }
  }

  if (STAT_PREDICATE_KINDS.includes(kind as (typeof STAT_PREDICATE_KINDS)[number])) {
    const op = COMPARISON_OPS.some((entry) => entry.value === source.op)
      ? (source.op as ComparisonOp)
      : '<'
    return {
      id,
      kind: kind as (typeof STAT_PREDICATE_KINDS)[number],
      op,
      value: typeof source.value === 'number' ? source.value : 0,
    }
  }

  if (kind === 'mode_is') {
    return { id, kind: 'mode_is', mode: text('mode'), value: text('value') }
  }

  return { ...newPredicate('spell_name'), id }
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
  const trimmed: CompositionTree = {
    version: tree.version,
    registrations: tree.registrations.map((registration) => ({
      ...registration,
      keys: registration.keys.map((key) => key.trim()).filter((key) => key !== ''),
      description: blankToUndefined(registration.description),
      gear: registration.gear && trimExpression(registration.gear),
    })),
  }
  // Lua is left exactly as it was written — trimming someone's indentation is
  // editing their file — so the only tidying here is dropping placements that
  // hold nothing.
  const code = (tree.code ?? []).filter((placement) => placement.blocks.length > 0)
  if (code.length > 0) {
    trimmed.code = code
  }
  if (tree.loose?.length) {
    trimmed.loose = tree.loose
  }
  return trimmed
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
          gear: branch.gear && trimExpression(branch.gear),
        })),
      }
    case 'when':
      return {
        ...node,
        description,
        predicate: node.predicate && trimPredicate(node.predicate),
        then: node.then && trimExpression(node.then),
        otherwise: node.otherwise && trimExpression(node.otherwise),
      }
    case 'combine':
      return { ...node, description, items: node.items.map(trimExpression) }
    case 'choose_first':
    case 'choose_all':
      return {
        ...node,
        description,
        options: node.options.map((option) => ({
          ...option,
          when: option.when ? trimPredicate(option.when) : undefined,
          gear: option.gear && trimExpression(option.gear),
        })),
      }
    case 'empty':
      return { ...node, description }
  }
}

function trimPredicate(predicate: Predicate): Predicate {
  if (isPredicateGroup(predicate)) {
    return { ...predicate, tests: predicate.tests.map(trimPredicate) }
  }
  if (predicate.kind === 'mode_is') {
    return { ...predicate, mode: predicate.mode.trim(), value: predicate.value.trim() }
  }
  if (LIST_PREDICATE_KINDS.includes(predicate.kind as ListPredicateKind)) {
    const list = predicate as ListPredicate
    return {
      ...list,
      values: list.values.map((value) => value.trim()).filter((value) => value !== ''),
    }
  }
  if (TEXT_PREDICATE_KINDS.includes(predicate.kind as TextPredicateKind)) {
    const text = predicate as TextPredicate
    return { ...text, value: text.value.trim() }
  }
  return predicate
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
      slots[slot] = value as unknown as GearItem
    }
  }
  return slots
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

/** A set with nothing in it yet: what every set in a template starts as. */
export function isEmptyGear(gear: GearExpression | undefined): boolean {
  return !gear || (gear.kind === 'gearset' && Object.keys(gear.slots ?? {}).length === 0)
}
