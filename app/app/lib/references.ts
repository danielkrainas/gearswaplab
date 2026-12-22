import { phaseDescriptor, type CompositionTree, type GearExpression, type Predicate, type Registration } from '~/lib/tree'

/**
 * Names that point at nothing.
 *
 * A block that wears "idel" instead of "idle", or switches on a mode that was
 * renamed, still makes a file that loads: it just does nothing in game, and
 * nobody finds out until the gear doesn't change. So the editor reads every
 * name a block uses against the sets and modes the project has, and says so
 * on the block itself and on the tab.
 *
 * Only names the project owns are checked. A set from the shared library or a
 * custom path is somewhere this editor can't see.
 */

export interface KnownMode {
  name: string
  /** The values it can take: its choices, or true and false. */
  values: string[]
}

export interface BrokenReference {
  /** The block (tree node) the name is on. */
  id: string
  message: string
}

export function findBrokenReferences(
  gear: (GearExpression | undefined)[],
  gearsets: string[],
  modes: KnownMode[],
): BrokenReference[] {
  const sets = new Set(gearsets.map((name) => name.trim()).filter(Boolean))
  const byName = new Map(modes.map((mode) => [mode.name.trim(), mode]))
  const found: BrokenReference[] = []

  /** What to say about a mode name, or nothing if it is one. */
  function checkMode(id: string, name: string): KnownMode | undefined {
    const mode = byName.get(name.trim())
    if (!name.trim()) {
      found.push({ id, message: 'Pick which mode this follows.' })
    } else if (!mode) {
      found.push({ id, message: `There is no mode called ${name.trim()}${suggest(name, [...byName.keys()])}.` })
    }
    return mode
  }

  function checkValue(id: string, mode: KnownMode | undefined, value: string) {
    if (!mode || mode.values.includes(value.trim())) {
      return
    }
    found.push({
      id,
      message: value.trim()
        ? `${mode.name} has no choice called ${value.trim()}${suggest(value, mode.values)}. Its choices are ${mode.values.join(', ')}.`
        : `Pick which choice of ${mode.name} this is.`,
    })
  }

  function predicate(test: Predicate | undefined) {
    if (!test) return
    if (test.kind === 'all' || test.kind === 'any') {
      test.tests.forEach(predicate)
    } else if (test.kind === 'mode_is') {
      checkValue(test.id, checkMode(test.id, test.mode), test.value)
    }
  }

  function walk(node: GearExpression | undefined) {
    if (!node) return
    switch (node.kind) {
      case 'named_gearset':
        if (node.scope === 'project') {
          if (!node.name.trim()) {
            found.push({ id: node.id, message: 'Pick which of your gear sets to wear.' })
          } else if (!sets.has(node.name.trim())) {
            found.push({
              id: node.id,
              message: `You have no gear set called ${node.name.trim()}${suggest(node.name, [...sets])}.`,
            })
          }
        }
        break
      case 'mode_switch': {
        const mode = checkMode(node.id, node.mode)
        for (const branch of node.branches) {
          checkValue(branch.id, mode, branch.value)
          walk(branch.gear)
        }
        break
      }
      case 'when':
        predicate(node.predicate)
        walk(node.then)
        walk(node.otherwise)
        break
      case 'combine':
        node.items.forEach(walk)
        break
      case 'choose_first':
      case 'choose_all':
        for (const option of node.options) {
          predicate(option.when)
          walk(option.gear)
        }
        break
    }
  }

  gear.forEach(walk)
  return found
}

/** Every piece of gear a flow wears, for findBrokenReferences. */
export function flowGear(tree: CompositionTree): (GearExpression | undefined)[] {
  return tree.registrations.map((registration) => registration.gear)
}

/** ", did you mean X?" when one of the names is close, else nothing. */
function suggest(typed: string, names: string[]): string {
  const want = typed.trim().toLowerCase()
  let best = ''
  let bestDistance = Infinity
  for (const name of names) {
    const distance = editDistance(want, name.toLowerCase())
    if (distance < bestDistance) {
      best = name
      bestDistance = distance
    }
  }
  return best && bestDistance <= Math.max(2, Math.floor(want.length / 3)) ? ` (did you mean ${best}?)` : ''
}

function editDistance(a: string, b: string): number {
  let previous = Array.from({ length: b.length + 1 }, (_, i) => i)
  for (let i = 1; i <= a.length; i++) {
    const current = [i]
    for (let j = 1; j <= b.length; j++) {
      current[j] = Math.min(
        previous[j]! + 1,
        current[j - 1]! + 1,
        previous[j - 1]! + (a[i - 1] === b[j - 1] ? 0 : 1),
      )
    }
    previous = current
  }
  return previous[b.length]!
}

export type NameKind = 'gearset' | 'mode'

/**
 * Visits every object in a document (a tree, a set's gear, or the canvas
 * state kept for loose blocks) and lets `visit` change it in place. The
 * documents are plain JSON, so one walk covers all three shapes.
 */
function eachObject(value: unknown, visit: (node: Record<string, unknown>) => void) {
  if (Array.isArray(value)) {
    value.forEach((item) => eachObject(item, visit))
  } else if (value && typeof value === 'object') {
    const node = value as Record<string, unknown>
    visit(node)
    Object.values(node).forEach((child) => eachObject(child, visit))
  }
}

/** Calls `hit` for each place that names `name`, with a setter to rename it. */
function eachUse(document: unknown, kind: NameKind, name: string, hit: (rename: (to: string) => void) => void) {
  eachObject(document, (node) => {
    const fields = node.fields as Record<string, unknown> | undefined
    if (kind === 'gearset') {
      if (node.kind === 'named_gearset' && node.scope === 'project' && node.name === name) {
        hit((to) => (node.name = to))
      } else if (node.type === 'gsl_named_gearset' && fields?.SCOPE === 'project' && fields.NAME === name) {
        hit((to) => {
          fields.NAME = to
          if ('SET' in fields) fields.SET = to
        })
      }
    } else if ((node.kind === 'mode_switch' || node.kind === 'mode_is') && node.mode === name) {
      hit((to) => (node.mode = to))
    } else if ((node.type === 'gsl_mode_switch' || node.type === 'gsl_cond_mode') && fields?.MODE === name) {
      hit((to) => (fields.MODE = to))
    }
  })
}

/** How many blocks name this set or mode. */
export function countUses(documents: unknown[], kind: NameKind, name: string): number {
  let count = 0
  if (name.trim()) {
    documents.forEach((document) => eachUse(document, kind, name.trim(), () => count++))
  }
  return count
}

/** A copy of the document with every use of `from` naming `to` instead, and how many there were. */
export function renameUses<T>(document: T, kind: NameKind, from: string, to: string): { document: T; count: number } {
  // A JSON copy, not structuredClone: what comes in is usually a Vue reactive
  // proxy, which structuredClone refuses.
  if (document === undefined) return { document, count: 0 }
  const copy = JSON.parse(JSON.stringify(document)) as T
  let count = 0
  eachUse(copy, kind, from.trim(), (rename) => {
    rename(to.trim())
    count++
  })
  return { document: copy, count }
}

/** Where each phase files its gear, as both frameworks keep it. */
const PHASE_TABLES: Partial<Record<Registration['phase'], string[]>> = {
  // Pre-midcast is precast and midcast both, so it collides with either.
  pre_midcast: ['precast', 'midcast'],
}

/** What a phase calls an event with nothing in its box. */
function keyLabel(phase: Registration['phase'], key: string): string {
  const label = phaseDescriptor(phase)?.label ?? phase
  return key === '' ? label : `${label} for ${key}`
}

/**
 * Events that dress for something an earlier event already does: the same
 * phase and the same name in its box (or both left blank). Both frameworks
 * keep the first gear given for a key and pass over the rest, so the later
 * one does nothing for that key — usually a recipe added twice, or an event
 * copied and not changed. Said on the block, the same way a missing name is.
 */
export function findDuplicateEvents(tree: CompositionTree): BrokenReference[] {
  const claimed = new Map<string, Registration['phase']>()
  const found: BrokenReference[] = []
  for (const registration of tree.registrations) {
    const keys = registration.keys.map((key) => key.trim()).filter((key) => key !== '')
    const tables = PHASE_TABLES[registration.phase] ?? [registration.phase]
    const repeated: string[] = []
    for (const key of keys.length ? keys : ['']) {
      let taken = false
      for (const table of tables) {
        const slot = `${table}\u0000${key}`
        if (claimed.has(slot)) taken = true
        else claimed.set(slot, registration.phase)
      }
      if (taken) repeated.push(key)
    }
    if (repeated.length > 0) {
      const what = repeated.map((key) => keyLabel(registration.phase, key)).join(', ')
      found.push({
        id: registration.id,
        message: `An earlier event already dresses ${what}, and only the first one counts, so this one does nothing there. Remove one, or give them different names.`,
      })
    }
  }
  return found
}
