import {
  codeLines,
  comment,
  codeSection,
  header,
  indentBlock,
  inlineComment,
  INDENT,
  quote,
  slotTable,
  type CodegenGearset,
  type CodegenInput,
  type CodegenMode,
  type CodegenProject,
} from '~/lib/codegen-common'
import { generateMoteLua } from '~/lib/codegen-mote'
import { type CompositionTree, type GearExpression, type Predicate, type PredicateGroup, type Registration } from '~/lib/tree'

export type { CodegenGearset, CodegenInput, CodegenMode, CodegenProject }

/**
 * The project as SnugSwap Lua.
 *
 * This is the point of the whole editor: the tree is a way of writing a
 * GearSwap file, and here is the file. It is generated in the browser, so the
 * preview costs a keystroke rather than a round trip, and what comes out is
 * self-contained — the account library and the Lab itself are nowhere in it.
 *
 * Everything the tree can say has a name in the framework, because the tree
 * was drawn around what the framework can do: a `when` node is
 * `gearset(...):when()`, a mode switch is `gearset_from_mode`, a stack is
 * `and_combine`, and every predicate is a call of the same name. What is not
 * generated here is anything someone has to fill in themselves, which is
 * marked with a comment rather than guessed at.
 */

/** The project as Lua for the framework it targets. */
export function generateLua(input: CodegenInput): string {
  return input.project.framework.id === 'mote' ? generateMoteLua(input) : generateSnugswapLua(input)
}

function generateSnugswapLua(input: CodegenInput): string {
  const names = new LocalNames(input.gearsets.map((gearset) => gearset.name))
  const lines: string[] = []

  lines.push(...header(input.project))
  lines.push('')
  lines.push("include('snugswap')")
  lines.push('')

  // The author's own Lua, at the top: after the include, so it can use the
  // library, and before everything generated, so what it defines is there by
  // the time anything below names it.
  const top = codeSection(input.tree, 'top')
  if (top.length > 0) {
    lines.push(...top)
    lines.push('')
  }

  lines.push('function get_sets()')

  // Gear sets first: Lua reads a file top to bottom, so a local that a mode
  // mapping or a registration names has to already exist by the time it does.
  const body: string[] = []
  body.push(...gearsetSection(input.gearsets, names))
  body.push(...modeSection(input.modes, names))
  body.push(...registrationSection(input.tree, names))

  if (body.length === 0) {
    body.push('-- Nothing here yet: add a registration in the editor to dress for.')
  }

  lines.push(...body.map((line) => (line === '' ? '' : INDENT + line)))
  lines.push('end')
  lines.push('')
  lines.push('snugs:wire_all()')

  const bottom = codeSection(input.tree, 'bottom')
  if (bottom.length > 0) {
    lines.push('')
    lines.push(...bottom)
  }

  return lines.join('\n') + '\n'
}

/** A file name for the project, for whoever saves what they exported. */
export function luaFileName(project: CodegenProject): string {
  // GearSwap loads JOB.lua (or Name_JOB.lua) by itself, so a project for a
  // job is named for it; anything else would sit in the folder doing nothing.
  const job = project.job?.trim().toUpperCase()
  if (job) {
    return `${job}.lua`
  }
  const slug = project.name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
  return `${slug || 'gearswap'}.lua`
}

/* ------------------------------------------------------------------ modes -- */

function modeSection(modes: CodegenMode[], names: LocalNames): string[] {
  if (modes.length === 0) {
    return []
  }

  const lines = ['-- Modes: what the player cycles in game.']
  for (const mode of modes) {
    const options: string[] = []
    if (mode.initial_value) {
      // A boolean mode starts at a Lua boolean rather than at the word for it.
      // The framework reads a false one as nothing given and starts the mode
      // on, which is worth saying in the file rather than leaving whoever
      // reads it to wonder why the mode came up the other way.
      if (mode.kind === 'boolean' && initialValue(mode) === 'false') {
        options.push('-- The framework starts a boolean mode on whatever this says.')
      }
      options.push(`initial_value = ${initialValue(mode)},`)
    }
    if (mode.description) {
      options.push(`description = ${quote(mode.description)},`)
    }
    if (mode.shortcut) {
      options.push(`shortcut = ${quote(mode.shortcut)},`)
    }
    if (mode.kind === 'cycle' && mode.values?.length) {
      options.push(`cycle_values = { ${mode.values.map(quote).join(', ')} },`)
    }

    const mappings = Object.entries(mode.gearset_mappings ?? {})
    if (mappings.length > 0) {
      options.push('gearset_mappings = {')
      for (const [value, reference] of mappings) {
        options.push(`${INDENT}[${quote(value)}] = ${names.reference(reference)},`)
      }
      options.push('},')
    }

    if (options.length === 0) {
      lines.push(`snugs:add_mode(${quote(mode.name)}, {})`)
      continue
    }

    lines.push(`snugs:add_mode(${quote(mode.name)}, {`)
    lines.push(...options.map((option) => INDENT + option))
    lines.push('})')
  }

  lines.push('')
  return lines
}

function initialValue(mode: CodegenMode): string {
  const value = mode.initial_value ?? ''
  if (mode.kind === 'boolean') {
    return value === 'true' ? 'true' : 'false'
  }
  return quote(value)
}

/* --------------------------------------------------------------- gearsets -- */

function gearsetSection(gearsets: CodegenGearset[], names: LocalNames): string[] {
  if (gearsets.length === 0) {
    return []
  }

  const lines = ['-- Gear sets the flow refers to by name.']
  for (const gearset of gearsets) {
    if (gearset.description) {
      lines.push(...comment(gearset.description))
    }
    // A plain set is a table; one with logic is the expression that says when
    // and what it lays over — the same expression the flow would have held,
    // written once here instead.
    const gear = gearset.gear ? expression(gearset.gear, names) : slotTable({})
    lines.push(`local ${names.local(gearset.name)} = ${indentBlock(gear)}`)
  }

  lines.push('')
  return lines
}

/* ---------------------------------------------------------- registrations -- */

function registrationSection(tree: CompositionTree, names: LocalNames): string[] {
  if (tree.registrations.length === 0) {
    return []
  }

  const lines = ['-- What to wear, and when.']
  for (const registration of tree.registrations) {
    // Lua attached above the registration is written above it, and Lua below
    // it below: on the canvas that is what attaching one there looks like.
    lines.push(...codeLines(registration.before))
    if (registration.description) {
      lines.push(...comment(registration.description))
    }
    lines.push(...registrationLines(registration, names))
    lines.push(...codeLines(registration.after))
  }
  return lines
}

function registrationLines(registration: Registration, names: LocalNames): string[] {
  const gear = registration.gear
    ? indentBlock(expression(registration.gear, names))
    : // A registration with an empty socket dresses in nothing, which is worth
      // saying out loud rather than emitting as an empty set someone has to
      // work out the meaning of.
      '{}'

  const keys = registration.keys.map((key) => key.trim()).filter((key) => key !== '')

  switch (registration.phase) {
    case 'idle':
      return [`snugs:default_idle(${gear})`]
    case 'engaged':
      return [`snugs:default_engaged(${gear})`]
    case 'status':
      // The framework reads sets.status itself and offers no helper for it.
      return keys.length > 0
        ? keys.map((key) => `snugs:add(sets.status, ${quote(key)}, ${gear})`)
        : [`-- A status registration needs a status to dress for; this one has none.`]
    case 'fast_cast':
      return phaseLines('fastcast', 'default_fastcast', keys, gear)
    case 'precast':
      return phaseLines('precast', 'default_precast', keys, gear)
    case 'midcast':
      return phaseLines('midcast', 'default_midcast', keys, gear)
    case 'pre_midcast':
      return phaseLines('premidcast', '', keys, gear)
    case 'weapon_skill':
      return phaseLines('weaponskill', 'default_weaponskill', keys, gear)
    case 'weapon_set':
      return keys.length > 0
        ? keys.map((key) => `snugs:weaponset(${quote(key)}, ${gear})`)
        : [`snugs:default_weaponset(${gear})`]
    case 'util':
      return keys.length > 0
        ? keys.map((key) => `snugs:util(${quote(key)}, ${gear})`)
        : ['-- A util set needs a name to be called by; this one has none.']
  }
}

/**
 * The three shapes a keyed phase comes in: no keys is the default set, one key
 * is the singular call, and several is the `_all` form, which the framework
 * offers so a list of spells does not become a list of registrations.
 */
function phaseLines(call: string, fallback: string, keys: string[], gear: string): string[] {
  if (keys.length === 0) {
    return fallback
      ? [`snugs:${fallback}(${gear})`]
      : [`-- A ${call} registration needs something to match; this one has none.`]
  }
  if (keys.length === 1) {
    return [`snugs:${call}(${quote(keys[0]!)}, ${gear})`]
  }
  return [`snugs:${call}_all({ ${keys.map(quote).join(', ')} }, ${gear})`]
}

/* ------------------------------------------------------------ expressions -- */

function expression(gear: GearExpression, names: LocalNames): string {
  switch (gear.kind) {
    case 'gearset':
      return slotTable(gear.slots)

    case 'named_gearset':
      return gear.scope === 'path'
        ? `sets.${gear.name.trim()}`
        : names.reference(gear.name, gear.scope)

    case 'empty':
      return '{}'

    case 'combine': {
      // Stacking is layering: the first is the base and the rest go over it.
      const [first, ...rest] = gear.items
      if (!first) {
        return '{}'
      }
      if (rest.length === 0) {
        return expression(first, names)
      }
      const overlays = rest.map((item) => `:and_combine(${expression(item, names)})`)
      return `gearset(${expression(first, names)})${overlays.join('')}`
    }

    case 'mode_switch': {
      const branches = gear.branches.map(
        (branch) =>
          `${INDENT}[${quote(branch.value)}] = ${indentBlock(
            branch.gear ? expression(branch.gear, names) : '{}',
          )},`,
      )
      if (branches.length === 0) {
        // No branches: the mode's own gear mappings decide. An empty table here
        // would count as mappings of its own, and none of them would match.
        return `gearset_from_mode(${quote(gear.mode)})`
      }
      return `gearset_from_mode(${quote(gear.mode)}, {\n${branches.join('\n')}\n})`
    }

    case 'when': {
      // A condition is asked of a gear set, and a stack is already one: hang
      // the question off the stack rather than wrapping it in another.
      const worn =
        gear.then && gear.then.kind === 'combine' && gear.then.items.length > 1
          ? expression(gear.then, names)
          : `gearset(${gear.then ? expression(gear.then, names) : '{}'})`

      const condition = gear.predicate ? predicateChain(gear.predicate, names) : ''
      const otherwise = gear.otherwise ? `:otherwise(${expression(gear.otherwise, names)})` : ''
      return `${worn}:when()${condition}${otherwise}`
    }

    case 'choose_first':
    case 'choose_all': {
      const call = gear.kind === 'choose_first' ? 'choose_from' : 'choose_all'
      const options = gear.options.map((option) => {
        const worn = indentBlock(option.gear ? expression(option.gear, names) : '{}')
        // An option with nothing to satisfy always applies, which the
        // framework reads as a selector with no condition at all.
        const when = option.when ? `, when()${predicateChain(option.when, names)}` : ''
        const priority = option.priority ? `:priority(${option.priority})` : ''
        return `${INDENT}use(${worn}${when})${priority}`
      })
      if (options.length === 0) {
        return `${call}()`
      }
      // Arguments, not table entries: Lua takes a trailing comma inside braces
      // and refuses one inside a call.
      return `${call}(\n${options.join(',\n')}\n)`
    }
  }
}

/* ------------------------------------------------------------- predicates -- */

/**
 * A condition as a chain hung off `when()`.
 *
 * The framework's predicates are chained by name — `:status("Engaged")` — and
 * a chain of them is an `all`. An `any` is what `or_instead` is for, and a
 * group nested inside another becomes its own `when()` handed to `and_also`
 * or `or_instead`, which is how the framework nests them too.
 */
function predicateChain(predicate: Predicate, names: LocalNames): string {
  if (predicate.kind === 'all' || predicate.kind === 'any') {
    const [first, ...rest] = predicate.tests
    if (!first) {
      return ''
    }

    const joiner = predicate.kind === 'all' ? 'and_also' : 'or_instead'
    const tail = rest.map((test) => `:${joiner}(when()${predicateChain(test, names)})`)
    return `${predicateChain(first, names)}${tail.join('')}`
  }

  return `:${predicateCall(predicate as Exclude<Predicate, PredicateGroup>)}`
}

function predicateCall(predicate: Exclude<Predicate, PredicateGroup>): string {
  switch (predicate.kind) {
    case 'spell_name_any':
    case 'spell_type_any':
    case 'any_key':
      return `${predicate.kind}({ ${predicate.values.map(quote).join(', ')} })`

    case 'has_pet':
    case 'target_self':
      return `${predicate.kind}(${predicate.value ? 'true' : 'false'})`

    case 'hpp':
    case 'tp':
    case 'mpp':
      return `${predicate.kind}(${quote(predicate.op)}, ${predicate.value})`

    case 'mode_is':
      return `mode_is(${quote(predicate.mode)}, ${quote(predicate.value)})`

    default:
      return `${predicate.kind}(${quote(predicate.value)})`
  }
}

/* ------------------------------------------------------------------ names -- */

/**
 * Names a set's local can't take. Lua's own words can't be variable names at
 * all, and the rest are names the generated file (or the Lua an author attaches
 * to an event) calls inside `get_sets`: a set declared as `gearset` or
 * `snugs` would hide the real one from every line after it. A set with one of
 * these names is declared with `_set` on the end instead. Locals are always
 * lower case, so only lower-case names need listing.
 */
const UNUSABLE_LOCALS = new Set([
  ...'and break do else elseif end false for function goto if in local nil not or repeat return then true until while'.split(' '),
  // What the generated file itself calls.
  ...'snugs gearset gearset_from_mode when where include get_sets set_combine sets'.split(' '),
  // SnugSwap's other globals, and what GearSwap and Lua give every file.
  ...'get_set_from_path compare_with_op is_predicate is_gearset is_virtualset'.split(' '),
  ...'player world pet buffactive state windower send_command add_to_chat equip cancel_spell'.split(' '),
  ...'string table math os pairs ipairs type tostring tonumber print select next unpack require error assert setmetatable getmetatable rawget rawset'.split(' '),
])

/**
 * Gear set names as Lua locals.
 *
 * A set is named for people — "cure fast", "Idle (DT)" — and a local is named
 * for Lua, so the two are kept side by side: every reference to a set resolves
 * through here, and a name that would collide after tidying gets a number
 * rather than quietly becoming the same variable as another set.
 */
class LocalNames {
  private readonly locals = new Map<string, string>()
  private readonly taken = new Set<string>()

  constructor(names: string[]) {
    for (const name of names) {
      this.local(name)
    }
  }

  /** The local a set is declared as, minting one the first time it is asked for. */
  local(name: string): string {
    const key = name.trim().toLowerCase()
    const existing = this.locals.get(key)
    if (existing) {
      return existing
    }

    const base =
      name
        .trim()
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, '_')
        .replace(/^_+|_+$/g, '')
        .replace(/^(\d)/, 'set_$1') || 'set'

    let candidate = UNUSABLE_LOCALS.has(base) ? `${base}_set` : base
    for (let i = 2; this.taken.has(candidate); i++) {
      candidate = `${base}_${i}`
    }

    this.taken.add(candidate)
    this.locals.set(key, candidate)
    return candidate
  }

  /**
   * A reference to a set by name. One this file declares is the local; one
   * from the account library is not in this file at all, so it is named and
   * left for its owner to paste in — the output stays self-contained by
   * saying what is missing rather than by reaching for it.
   */
  reference(name: string, scope: 'project' | 'library' | 'path' = 'project'): string {
    const trimmed = name.trim()
    if (trimmed === '') {
      return '{}'
    }
    if (scope === 'path') {
      return `sets.${trimmed}`
    }

    const key = trimmed.toLowerCase()
    const known = this.locals.get(key)
    return known ?? `${inlineComment(`missing: ${trimmed}`)} {}`
  }
}

