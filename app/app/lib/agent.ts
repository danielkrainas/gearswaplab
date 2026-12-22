import { generateLua, luaFileName, type CodegenGearset, type CodegenMode, type CodegenProject } from '~/lib/codegen'
import {
  GEAR_SLOTS,
  newId,
  normalizeGear,
  normalizeTree,
  phaseDescriptor,
  describeRegistration,
  trimGear,
  trimTree,
  type CompositionTree,
  type GearExpression,
  type Predicate,
} from '~/lib/tree'

/**
 * What the window does for agents.
 *
 * Agents reach the app through its MCP server, which is Rust; the Lab's
 * reading of flows and its code generator are here, where the editor uses
 * them. So the server hands a project to the window (`mcp://request`, op
 * `prepare`) and gets back exactly what the editor would have made of it: the
 * flow and gear tidied for storage, the Lua it generates, and plain-language
 * warnings about anything that leads nowhere, which the editor shows on the
 * canvas and an agent would otherwise never see.
 */

export interface PrepareInput {
  project: {
    name: string
    description: string | null
    job: string | null
    version: number
    framework: { id: string; version: string }
    lua_file_name: string | null
  }
  tree: unknown
  modes: {
    name: string
    description?: string | null
    kind: 'boolean' | 'cycle'
    values?: string[] | null
    initial_value?: string | null
    shortcut?: string | null
    gearset_mappings?: Record<string, string> | null
  }[]
  gearsets: { name: string; description?: string | null; gear: unknown }[]
}

export interface Prepared {
  tree: CompositionTree
  /** Each gear set's gear, tidied, in the order the sets were given. */
  gear: GearExpression[]
  lua: string
  file_name: string
  warnings: string[]
}

export function prepare(input: PrepareInput): Prepared {
  const tree = placeNewBlocks(trimTree(normalizeTree(input.tree)))
  const gear = input.gearsets.map(
    (set) => trimGear(normalizeGear(set.gear)) ?? { id: newId(), kind: 'gearset' as const, slots: {} },
  )
  const modes: CodegenMode[] = input.modes.map((mode) => ({
    name: mode.name.trim(),
    description: mode.description?.trim() || undefined,
    kind: mode.kind,
    values: mode.kind === 'cycle' ? (mode.values ?? []) : [],
    initial_value: mode.initial_value?.trim() || undefined,
    shortcut: mode.shortcut?.trim() || undefined,
    gearset_mappings: mode.gearset_mappings ?? {},
  }))
  const gearsets: CodegenGearset[] = input.gearsets.map((set, index) => ({
    name: set.name.trim(),
    description: set.description?.trim() || undefined,
    gear: gear[index],
  }))
  const project: CodegenProject = {
    name: input.project.name,
    description: input.project.description?.trim() || undefined,
    job: input.project.job?.trim() || undefined,
    version: input.project.version,
    framework: input.project.framework,
  }

  return {
    tree,
    gear,
    lua: generateLua({ project, tree, modes, gearsets }),
    file_name: input.project.lua_file_name?.trim() || luaFileName(project),
    warnings: lint(tree, modes, gearsets),
  }
}

/** Where the canvas starts, and how far apart it stacks registrations. */
const ORIGIN_X = 40
const ROW_HEIGHT = 320

/**
 * Blocks an agent added come without a place on the canvas. When everything
 * lacks one the canvas lays them out itself; when only the new ones do, they
 * go below what the user arranged rather than on top of it.
 */
function placeNewBlocks(tree: CompositionTree): CompositionTree {
  const placed = tree.registrations.filter((r) => typeof r.x === 'number' && typeof r.y === 'number')
  if (placed.length === 0 || placed.length === tree.registrations.length) {
    return tree
  }
  let y = Math.max(...placed.map((r) => r.y!)) + ROW_HEIGHT
  return {
    ...tree,
    registrations: tree.registrations.map((registration) => {
      if (typeof registration.x === 'number' && typeof registration.y === 'number') {
        return registration
      }
      const at = { ...registration, x: ORIGIN_X, y }
      y += ROW_HEIGHT
      return at
    }),
  }
}

/** GearSwap's own names for slots, besides the Lab's. */
const SLOT_ALIASES = ['ranged', 'ear1', 'ear2', 'lear', 'rear', 'ring1', 'ring2', 'lring', 'rring']
const SLOTS = new Set<string>([...GEAR_SLOTS, ...SLOT_ALIASES])

/**
 * What would generate something other than what was meant: a set named that
 * does not exist, a mode that is not there, a branch for a value the mode
 * never takes. None of it stops a save — the editor allows all of it, since
 * a half-built flow is how flows get built — but an agent should hear of it.
 */
function lint(tree: CompositionTree, modes: CodegenMode[], gearsets: CodegenGearset[]): string[] {
  const warnings = new Set<string>()
  const sets = new Set(gearsets.map((set) => set.name.toLowerCase()))
  const modesByName = new Map(modes.map((mode) => [mode.name.toLowerCase(), mode]))

  const valuesOf = (name: string): string[] | undefined => {
    const mode = modesByName.get(name.trim().toLowerCase())
    if (!mode) return undefined
    return mode.kind === 'boolean' ? ['true', 'false'] : (mode.values ?? [])
  }

  const checkMode = (where: string, name: string, value?: string) => {
    if (name.trim() === '') {
      warnings.add(`${where}: a block names no mode.`)
      return
    }
    const values = valuesOf(name)
    if (!values) {
      warnings.add(`${where}: there is no mode called ${name}.`)
    } else if (value !== undefined && !values.includes(value)) {
      warnings.add(`${where}: ${name} never takes the value "${value}" (it takes ${values.join(', ') || 'nothing'}).`)
    }
  }

  const predicate = (where: string, test: Predicate) => {
    if (test.kind === 'all' || test.kind === 'any') {
      if (test.tests.length === 0) warnings.add(`${where}: an "${test.kind}" condition holds no tests.`)
      test.tests.forEach((inner) => predicate(where, inner))
    } else if (test.kind === 'mode_is') {
      checkMode(where, test.mode, test.value)
    } else if ('value' in test && typeof test.value === 'string' && test.value.trim() === '') {
      warnings.add(`${where}: a "${test.kind}" condition has no value.`)
    } else if ('values' in test && test.values.length === 0) {
      warnings.add(`${where}: a "${test.kind}" condition lists nothing.`)
    }
  }

  const gear = (where: string, node: GearExpression | undefined) => {
    if (!node) return
    switch (node.kind) {
      case 'gearset':
        for (const slot of Object.keys(node.slots)) {
          if (!SLOTS.has(slot)) warnings.add(`${where}: "${slot}" is not a gear slot.`)
        }
        break
      case 'named_gearset':
        if (node.scope !== 'project') break
        if (node.name.trim() === '') warnings.add(`${where}: a named gear set block names no set.`)
        else if (!sets.has(node.name.trim().toLowerCase()))
          warnings.add(`${where}: there is no gear set called ${node.name.trim()}; the Lua marks it missing.`)
        break
      case 'mode_switch':
        if (node.branches.length === 0) warnings.add(`${where}: a mode switch has no branches.`)
        node.branches.forEach((branch) => {
          checkMode(where, node.mode, branch.value)
          gear(where, branch.gear)
        })
        if (node.branches.length === 0) checkMode(where, node.mode)
        break
      case 'when':
        if (!node.predicate) warnings.add(`${where}: a "when" block has no condition.`)
        else predicate(where, node.predicate)
        if (!node.then) warnings.add(`${where}: a "when" block wears nothing when its condition holds.`)
        gear(where, node.then)
        gear(where, node.otherwise)
        break
      case 'combine':
        node.items.forEach((item) => gear(where, item))
        break
      case 'choose_first':
      case 'choose_all':
        if (node.options.length === 0) warnings.add(`${where}: a "${node.kind}" block has no options.`)
        node.options.forEach((option) => {
          if (option.when) predicate(where, option.when)
          gear(where, option.gear)
        })
        break
      case 'empty':
        break
    }
  }

  for (const registration of tree.registrations) {
    const where = describeRegistration(registration)
    const keys = phaseDescriptor(registration.phase)?.keys
    const required = ['status', 'util', 'pre_midcast'].includes(registration.phase)
    if (required && registration.keys.length === 0) {
      warnings.add(`${where}: this kind of registration needs at least one key; it generates nothing without one.`)
    }
    if (keys === 'none' && registration.keys.length > 0) {
      warnings.add(`${where}: takes no keys, so ${registration.keys.join(', ')} is ignored.`)
    }
    if (!registration.gear) {
      warnings.add(`${where}: wears nothing (its gear socket is empty).`)
    }
    gear(where, registration.gear)
  }

  for (const set of gearsets) {
    gear(`Gear set ${set.name}`, set.gear)
  }

  for (const mode of modes) {
    for (const [value, set] of Object.entries(mode.gearset_mappings ?? {})) {
      if (!sets.has(set.trim().toLowerCase())) {
        warnings.add(`Mode ${mode.name}: "${value}" maps to ${set}, which is not a gear set.`)
      }
    }
  }

  return [...warnings]
}
