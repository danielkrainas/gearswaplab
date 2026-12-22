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
} from '~/lib/codegen-common'
import type { CompositionTree, GearExpression, Predicate, Registration } from '~/lib/tree'

/**
 * The project as a job file for Mote's include (Mote-Include.lua, which comes
 * with GearSwap).
 *
 * Mote picks gear from tables of sets by name (sets.precast.FC["Cure"],
 * sets.engaged[OffenseMode]) and offers hooks for anything else. The flow
 * says more than tables can: conditions, choices and layers that are only
 * known as an action happens. So the file defines the hooks Mote calls, and
 * they work out what the flow says at that moment, with a small runtime
 * written into the file itself (`lab`). It behaves the way the SnugSwap file
 * does: an event's keys are tried most specific first (the spell, its family
 * such as AllCure, its type, its skill), the first registration of a key
 * wins, and stacked gear is layered.
 *
 * Modes are Mote's own (`state.X = M{...}`), so its commands work on them:
 * `gs c cycle X`, `gs c set X value`, `gs c toggle X`.
 */
export function generateMoteLua(input: CodegenInput): string {
  const names = new SetNames(input.gearsets.map((gearset) => gearset.name))
  const weaponSets = weaponSetNames(input.tree)
  const weaponState = input.modes.some((mode) => mode.name.trim() === 'WeaponSet') ? 'LabWeaponSet' : 'WeaponSet'
  const lines: string[] = []

  lines.push(...header(input.project))
  lines.push('')

  const top = codeSection(input.tree, 'top')
  if (top.length > 0) {
    lines.push(...top, '')
  }

  lines.push(...RUNTIME.trim().split('\n'))
  lines.push(`lab.weapon_state = ${quote(weaponState)}`)
  lines.push('')

  lines.push(
    'function get_sets()',
    `${INDENT}mote_include_version = 2`,
    `${INDENT}include('Mote-Include.lua')`,
    'end',
    '',
  )

  lines.push(...userSetup(input.modes, weaponSets, weaponState), '')
  lines.push(...userUnload(input.modes), '')

  const body = [
    ...gearsetSection(input.gearsets, names),
    ...mappingSection(input.modes, names),
    ...registrationSection(input.tree, names),
  ]
  lines.push('function init_gear_sets()')
  lines.push(
    ...(body.length ? body : ['-- Nothing here yet: add an event in the editor to dress for.']).map((line) =>
      line === '' ? '' : INDENT + line,
    ),
  )
  lines.push('end', '')

  lines.push(...HOOKS.trim().split('\n'))

  const bottom = codeSection(input.tree, 'bottom')
  if (bottom.length > 0) {
    lines.push('', ...bottom)
  }

  return lines.join('\n') + '\n'
}

/* ------------------------------------------------------------------ modes -- */

/** `state.Foo`, or `state["Odd name"]` for a name Lua can't spell as a field. */
function stateRef(name: string): string {
  return `state${field(name)}`
}

function userSetup(modes: CodegenMode[], weaponSets: string[], weaponState: string): string[] {
  const lines = ['function user_setup()']
  const body: string[] = []

  for (const mode of modes) {
    const name = mode.name.trim()
    if (!name) continue
    const description = quote(mode.description?.trim() || name)
    if (mode.description?.trim()) body.push(...comment(mode.description))

    if (mode.kind === 'boolean') {
      const start = mode.initial_value === 'true' ? 'true' : 'false'
      body.push(`${stateRef(name)} = M(${start}, ${description})`)
    } else {
      const values = mode.values?.length ? mode.values : ['Normal']
      body.push(`${stateRef(name)} = M{['description'] = ${description}, ${values.map(quote).join(', ')}}`)
      const start = mode.initial_value?.trim()
      if (start && start !== values[0] && values.includes(start)) {
        body.push(`${stateRef(name)}:set(${quote(start)})`)
      }
    }

    if (mode.shortcut?.trim()) {
      const command = mode.kind === 'boolean' ? 'toggle' : 'cycle'
      body.push(`send_command(${quote(`bind ${mode.shortcut.trim()} gs c ${command} ${name}`)})`)
    }
  }

  if (weaponSets.length > 0) {
    body.push(
      `-- The weapons to carry: gs c cycle ${weaponState}, or gs c set ${weaponState} <name>.`,
      `${stateRef(weaponState)} = M{['description'] = 'Weapon set', 'Default', ${weaponSets.map(quote).join(', ')}}`,
    )
  }

  if (body.length === 0) body.push('-- No modes in this project.')
  lines.push(...body.map((line) => INDENT + line), 'end')
  return lines
}

/** Mote calls this when the file is unloaded: the shortcuts go with it. */
function userUnload(modes: CodegenMode[]): string[] {
  const keys = modes.map((mode) => mode.shortcut?.trim()).filter((key): key is string => !!key)
  return [
    'function user_unload()',
    ...(keys.length ? keys.map((key) => `${INDENT}send_command(${quote(`unbind ${key}`)})`) : [`${INDENT}-- No shortcuts to undo.`]),
    'end',
  ]
}

/* --------------------------------------------------------------- gearsets -- */

function gearsetSection(gearsets: CodegenGearset[], names: SetNames): string[] {
  if (gearsets.length === 0) return []
  const lines = ['-- Gear sets the flow refers to by name.']
  for (const gearset of gearsets) {
    if (!gearset.name.trim()) continue
    if (gearset.description) lines.push(...comment(gearset.description))
    // A plain set is a table, as in any Mote file; one with logic is worked
    // out each time it is worn.
    const gear = gearset.gear ? expression(gearset.gear, names) : slotTable({})
    const value = !gearset.gear || gearset.gear.kind === 'gearset' ? gear : fn(gear)
    lines.push(...`lab.sets${field(gearset.name.trim())} = ${value}`.split('\n'))
  }
  lines.push('')
  return lines
}

/**
 * The gear a mode's choices bring, for a "depending on mode" block that
 * leaves the choosing to the mode.
 */
function mappingSection(modes: CodegenMode[], names: SetNames): string[] {
  const lines: string[] = []
  for (const mode of modes) {
    const entries = Object.entries(mode.gearset_mappings ?? {}).filter(([, set]) => set.trim())
    if (!mode.name.trim() || entries.length === 0) continue
    lines.push(`lab.mappings${field(mode.name.trim())} = {`)
    for (const [value, set] of entries) {
      lines.push(`${INDENT}[${quote(value)}] = ${indentBlock(fn(names.byNameOrPath(set)))},`)
    }
    lines.push('}')
  }
  if (lines.length) lines.unshift("-- What each mode's choices wear, for blocks that leave it to the mode.")
  if (lines.length) lines.push('')
  return lines
}

/* ---------------------------------------------------------- registrations -- */

function registrationSection(tree: CompositionTree, names: SetNames): string[] {
  if (tree.registrations.length === 0) return []
  const lines = ['-- What to wear, and when.']
  for (const registration of tree.registrations) {
    lines.push(...codeLines(registration.before))
    if (registration.description) lines.push(...comment(registration.description))
    lines.push(...registrationLines(registration, names))
    lines.push(...codeLines(registration.after))
  }
  return lines
}

/** The phase names the runtime files registrations under. */
const PHASES: Record<Registration['phase'], string> = {
  idle: 'idle',
  engaged: 'engaged',
  status: 'status',
  fast_cast: 'fastcast',
  precast: 'precast',
  midcast: 'midcast',
  pre_midcast: 'premidcast',
  weapon_skill: 'weaponskill',
  weapon_set: 'weapons',
  util: 'util',
}

/** Phases whose registrations mean nothing without a key. */
const NEEDS_KEY: Partial<Record<Registration['phase'], string>> = {
  status: 'A status registration needs a status to dress for; this one has none.',
  pre_midcast: 'A premidcast registration needs something to match; this one has none.',
  util: 'A util set needs a name to be called by; this one has none.',
}

function registrationLines(registration: Registration, names: SetNames): string[] {
  const keys = registration.keys.map((key) => key.trim()).filter(Boolean)
  const phase = registration.phase
  if (keys.length === 0 && NEEDS_KEY[phase]) {
    return [`-- ${NEEDS_KEY[phase]}`]
  }
  // Idle and engaged take no keys; whatever is typed there means nothing.
  const keyList = keys.length && phase !== 'idle' && phase !== 'engaged' ? `{ ${keys.map(quote).join(', ')} }` : 'nil'
  const gear = registration.gear ? expression(registration.gear, names) : '{}'
  return `lab.add(${quote(PHASES[phase])}, ${keyList}, ${fn(gear)})`.split('\n')
}

/** Names of the weapon sets the flow registers, for the WeaponSet mode. */
function weaponSetNames(tree: CompositionTree): string[] {
  const found: string[] = []
  for (const registration of tree.registrations) {
    if (registration.phase !== 'weapon_set') continue
    for (const key of registration.keys.map((k) => k.trim()).filter(Boolean)) {
      if (!found.includes(key) && key !== 'Default') found.push(key)
    }
  }
  return found
}

/* ------------------------------------------------------------ expressions -- */

/** Gear worked out when it's needed: the flow's conditions are about the moment. */
function fn(expr: string): string {
  return expr.includes('\n')
    ? `function()\n${INDENT}return ${indentBlock(expr)}\nend`
    : `function() return ${expr} end`
}

/** A call whose arguments go one to a line once any of them is long. */
function call(name: string, args: string[]): string {
  const flat = `${name}(${args.join(', ')})`
  if (!args.some((arg) => arg.includes('\n')) && flat.length <= 80) return flat
  return `${name}(\n${args.map((arg) => INDENT + indentBlock(arg)).join(',\n')}\n)`
}

function list(items: string[]): string {
  if (items.length === 0) return '{}'
  return `{\n${items.map((item) => `${INDENT}${indentBlock(item)},`).join('\n')}\n}`
}

function expression(gear: GearExpression, names: SetNames): string {
  switch (gear.kind) {
    case 'gearset':
      return slotTable(gear.slots)

    case 'named_gearset':
      return gear.scope === 'project' ? names.call(gear.name) : names.path(gear.name)

    case 'empty':
      return '{}'

    case 'combine': {
      // Stacking is layering: the first is the base and each after goes over it.
      const items = gear.items.map((item) => expression(item, names))
      if (items.length === 0) return '{}'
      if (items.length === 1) return items[0]!
      return call('set_combine', items)
    }

    case 'mode_switch': {
      // No branches: the mode's own gear mappings decide.
      if (gear.branches.length === 0) return call('lab.by_mode', [quote(gear.mode)])
      const branches = gear.branches.map(
        (branch) => `[${quote(branch.value)}] = ${branch.gear ? expression(branch.gear, names) : '{}'}`,
      )
      return call('lab.by_mode', [quote(gear.mode), list(branches)])
    }

    case 'when':
      return call('lab.when', [
        gear.predicate ? condition(gear.predicate) : 'true',
        gear.then ? expression(gear.then, names) : '{}',
        gear.otherwise ? expression(gear.otherwise, names) : '{}',
      ])

    case 'choose_first':
    case 'choose_all': {
      // Highest priority first, as SnugSwap sorts them; ties keep their order.
      const options = gear.options
        .map((option, index) => ({ option, index }))
        .sort((a, b) => b.option.priority - a.option.priority || a.index - b.index)
        .map(({ option }) =>
          call('lab.use', [
            option.when ? condition(option.when) : 'true',
            option.gear ? expression(option.gear, names) : '{}',
          ]),
        )
      return call(gear.kind === 'choose_first' ? 'lab.first' : 'lab.all', [list(options)])
    }
  }
}

/* ------------------------------------------------------------- conditions -- */

/** A condition as a Lua expression, read at the moment gear is chosen. */
function condition(predicate: Predicate): string {
  switch (predicate.kind) {
    case 'all':
    case 'any': {
      const tests = predicate.tests.map(condition)
      if (tests.length === 0) return 'true'
      if (tests.length === 1) return tests[0]!
      return `(${tests.join(predicate.kind === 'all' ? ' and ' : ' or ')})`
    }
    case 'spell_name':
      return `lab.spell(${quote(predicate.value)})`
    case 'spell_type':
      return `lab.spell_type(${quote(predicate.value)})`
    case 'action_type':
      return `lab.action_type(${quote(predicate.value)})`
    case 'key':
      return `lab.key(${quote(predicate.value)})`
    case 'phase':
      return `lab.phase(${quote(predicate.value)})`
    case 'status':
      return `(player.status == ${quote(predicate.value)})`
    case 'subjob':
      return `(player.sub_job == ${quote(predicate.value)})`
    case 'buff':
      return `(buffactive[${quote(predicate.value)}] ~= nil)`
    case 'weather':
      return `(world.weather_element == ${quote(predicate.value)})`
    case 'day':
      return `(world.day_element == ${quote(predicate.value)})`
    case 'spell_name_any':
      return `lab.spell_any({ ${predicate.values.map(quote).join(', ')} })`
    case 'spell_type_any':
      return `lab.spell_type_any({ ${predicate.values.map(quote).join(', ')} })`
    case 'any_key':
      return `lab.any_key({ ${predicate.values.map(quote).join(', ')} })`
    case 'has_pet':
      return `lab.has_pet(${predicate.value ? 'true' : 'false'})`
    case 'target_self':
      return `lab.target_self(${predicate.value ? 'true' : 'false'})`
    case 'hpp':
    case 'tp':
    case 'mpp':
      return `(player.${predicate.kind} ${predicate.op} ${predicate.value})`
    case 'mode_is':
      return `lab.mode_is(${quote(predicate.mode)}, ${quote(predicate.value)})`
  }
}

/* ------------------------------------------------------------------ names -- */

const LUA_KEYWORDS = new Set(
  'and break do else elseif end false for function goto if in local nil not or repeat return then true until while'.split(' '),
)

/** `.name` where Lua allows it, `["name"]` where it doesn't. */
function field(name: string): string {
  return /^[A-Za-z_][A-Za-z0-9_]*$/.test(name) && !LUA_KEYWORDS.has(name) ? `.${name}` : `[${quote(name)}]`
}

/** The project's sets, under the names they have in the editor. */
class SetNames {
  private readonly names = new Map<string, string>()

  constructor(names: string[]) {
    for (const name of names) {
      if (name.trim()) this.names.set(name.trim().toLowerCase(), name.trim())
    }
  }

  /** Wearing one of the project's sets; one it doesn't have is said out loud. */
  call(name: string): string {
    const known = this.names.get(name.trim().toLowerCase())
    if (!name.trim()) return '{}'
    return known ? `lab.set(${quote(known)})` : `${inlineComment(`missing: ${name.trim()}`)} {}`
  }

  /** A set reached by a dotted path under Mote's `sets`, such as weapons.th. */
  path(name: string): string {
    return name.trim() ? `lab.path(${quote(name.trim())})` : '{}'
  }

  /** A mode mapping names a set of the project's, or else a path. */
  byNameOrPath(name: string): string {
    return this.names.has(name.trim().toLowerCase()) ? this.call(name) : this.path(name)
  }
}

/* ---------------------------------------------------------------- runtime -- */

/**
 * The runtime written into every Mote file: where the project's gear is kept,
 * and what the conditions ask. Lua 5.1, as GearSwap runs.
 */
const RUNTIME = `
-- Gearswap Lab: the flow, worked out as actions happen. Mote calls the hooks
-- at the bottom of this file; they ask \`lab\` what the flow says to wear.
local lab = {
    sets = {},      -- the project's gear sets, by name
    mappings = {},  -- the gear each mode's choices bring
    rules = {},     -- what each event wears, by phase and key
    ctx = { phase = nil, spell = nil, keys = {}, seen = {} },
}

local DEFAULT = '__default'
local SPELL_TIERS = { I = true, II = true, III = true, IV = true, V = true, VI = true }
local NINJUTSU_TIERS = { Ichi = true, Ni = true, San = true }

-- Files what an event wears under each of its keys (no keys: the default).
-- The first registration of a key wins.
function lab.add(phase, keys, gear)
    if phase == 'premidcast' then
        lab.add('precast', keys, gear)
        lab.add('midcast', keys, gear)
        return
    end
    local rules = lab.rules[phase] or {}
    lab.rules[phase] = rules
    if not keys or #keys == 0 then keys = { DEFAULT } end
    for _, key in ipairs(keys) do
        if rules[key] == nil then rules[key] = gear end
    end
end

-- "Cure IV" -> "Cure", "Katon: Ni" -> "Katon", for the All<family> key.
local function family(spell)
    local name = spell.english
    local base, tier
    if spell.type == 'Ninjutsu' then
        base, tier = name:match('^(.-):%s*(%a+)$')
        if base and base ~= '' and NINJUTSU_TIERS[tier] then return base end
    else
        base, tier = name:match('^(.-)%s+(%u+)$')
        if base and base ~= '' and SPELL_TIERS[tier] then return base end
    end
    return name
end

-- Starts an event: the keys it is looked up by, most specific first.
function lab.begin(phase, spell)
    local keys, seen = {}, {}
    local function add(key)
        if key and not seen[key] then
            seen[key] = true
            keys[#keys + 1] = key
        end
    end
    if spell and spell.english then
        add(spell.english)
        add('All' .. family(spell))
        add(spell.type)
        add(spell.skill)
    end
    lab.ctx = { phase = phase, spell = spell, keys = keys, seen = seen }
end

-- The gear registered for the event's most specific key, if any.
function lab.find(phase)
    local rules = lab.rules[phase]
    if not rules then return nil end
    for _, key in ipairs(lab.ctx.keys) do
        if rules[key] then return rules[key]() end
    end
    return nil
end

-- The phase's default gear, if any.
function lab.default(phase)
    local rule = lab.rules[phase] and lab.rules[phase][DEFAULT]
    return rule and rule() or nil
end

function lab.equip(set)
    if set and next(set) ~= nil then equip(set) end
end

local function empty(set)
    return set == nil or next(set) == nil
end

-- Gear blocks.
function lab.when(test, gear, otherwise)
    if test then return gear end
    return otherwise or {}
end

function lab.use(test, gear)
    if test then return gear end
    return {}
end

function lab.first(options)
    for _, set in ipairs(options) do
        if not empty(set) then return set end
    end
    return {}
end

function lab.all(options)
    local out = {}
    for _, set in ipairs(options) do
        if not empty(set) then out = set_combine(out, set) end
    end
    return out
end

function lab.by_mode(name, branches)
    local mode = state[name]
    if not mode then return {} end
    local value = tostring(mode.value)
    if branches then return branches[value] or {} end
    local mapped = lab.mappings[name] and lab.mappings[name][value]
    return mapped and mapped() or {}
end

-- One of the project's sets: a table, or gear worked out when it is worn.
function lab.set(name)
    local set = lab.sets[name]
    if type(set) == 'function' then return set() end
    return set or {}
end

-- A set under Mote's \`sets\` by dotted path, such as "weapons.th".
function lab.path(path)
    local node = sets
    for part in path:gmatch('[^%.]+') do
        if type(node) ~= 'table' then return {} end
        node = node[part]
    end
    if type(node) == 'table' then return node end
    return {}
end

-- Conditions.
function lab.phase(name) return lab.ctx.phase == name end
function lab.key(key) return lab.ctx.seen[key] == true end

function lab.any_key(keys)
    for _, key in ipairs(keys) do
        if lab.ctx.seen[key] then return true end
    end
    return false
end

function lab.spell(name)
    local spell = lab.ctx.spell
    return spell ~= nil and spell.english == name
end

function lab.spell_any(names)
    for _, name in ipairs(names) do
        if lab.spell(name) then return true end
    end
    return false
end

function lab.spell_type(name)
    local spell = lab.ctx.spell
    return spell ~= nil and spell.type == name
end

function lab.spell_type_any(names)
    for _, name in ipairs(names) do
        if lab.spell_type(name) then return true end
    end
    return false
end

function lab.action_type(name)
    local spell = lab.ctx.spell
    return spell ~= nil and spell.action_type == name
end

function lab.target_self(wanted)
    local spell = lab.ctx.spell
    if not spell then return false end
    local is_self = spell.target ~= nil and spell.target.id == player.id
    return is_self == wanted
end

function lab.has_pet(wanted)
    return pet ~= nil and pet.isvalid == wanted
end

function lab.mode_is(name, value)
    local mode = state[name]
    return mode ~= nil and tostring(mode.value) == value
end

-- What to wear standing still or fighting: the status's own set, or the
-- default idle or engaged set, with the weapons on top.
function lab.weapons()
    local rules = lab.rules.weapons
    if not rules then return {} end
    local chosen = state[lab.weapon_state] and state[lab.weapon_state].value
    local rule = (chosen and rules[chosen]) or rules[DEFAULT]
    return rule and rule() or {}
end

function lab.status(status)
    local rule = lab.rules.status and lab.rules.status[status]
    local set
    if rule then
        set = rule()
    elseif status == 'Idle' then
        set = lab.default('idle')
    elseif status == 'Engaged' then
        set = lab.default('engaged')
    end
    return set_combine(set or {}, lab.weapons())
end
`

/**
 * Mote's hooks, answered from the flow. Mote equips its own sets first (this
 * file defines none, so that is nothing) and then calls these, so what they
 * equip is what is worn. Lua of your own at the bottom of the file comes after
 * these, so a hook defined there replaces the one here.
 */
const HOOKS = `
-- Mote's hooks, answered from the flow.
function job_post_precast(spell, action, spellMap, eventArgs)
    lab.begin('precast', spell)
    lab.equip(lab.default('precast'))
    local found = lab.find('precast')
    if found then
        lab.equip(found)
    elseif spell.type and spell.type:find('Magic') then
        lab.equip(lab.default('fastcast'))
        lab.equip(lab.find('fastcast'))
    end
    -- Weapon skill gear goes on at precast, which is when it counts.
    if spell.type == 'WeaponSkill' then
        lab.equip(lab.find('weaponskill') or lab.default('weaponskill'))
    end
end

function job_post_midcast(spell, action, spellMap, eventArgs)
    if spell.type == 'WeaponSkill' then return end
    lab.begin('midcast', spell)
    lab.equip(lab.default('midcast'))
    lab.equip(lab.find('midcast'))
end

function job_post_pet_midcast(spell, action, spellMap, eventArgs)
    lab.begin('pet_midcast', spell)
    lab.equip(lab.default('midcast'))
    lab.equip(lab.find('midcast'))
end

function job_aftercast(spell, action, spellMap, eventArgs)
    lab.begin('aftercast', spell)
end

function job_pet_aftercast(spell, action, spellMap, eventArgs)
    lab.begin('pet_aftercast', spell)
end

function job_status_change(newStatus, oldStatus, eventArgs)
    lab.begin('status_change')
end

function job_pet_change(pet, gain, eventArgs)
    lab.begin('pet_change')
end

function job_state_change(field, newValue, oldValue)
    lab.begin('self_command')
end

function job_update(cmdParams, eventArgs)
    lab.begin('self_command')
end

function customize_idle_set(idleSet)
    return set_combine(idleSet, lab.status('Idle'))
end

function customize_melee_set(meleeSet)
    return set_combine(meleeSet, lab.status('Engaged'))
end

-- Resting, dead, or any other status the flow dresses for.
function job_handle_equipping_gear(playerStatus, eventArgs)
    if playerStatus ~= 'Idle' and playerStatus ~= 'Engaged' and lab.rules.status and lab.rules.status[playerStatus] then
        equip(lab.status(playerStatus))
        eventArgs.handled = true
    end
end

-- gs c util <name>, or gs c <name>, puts on a util set.
function job_self_command(cmdParams, eventArgs)
    local util = lab.rules.util
    if not util or not cmdParams[1] then return end
    local name = cmdParams[1]
    if name:lower() == 'util' then name = cmdParams[2] end
    local rule = name and util[name]
    if rule then
        lab.begin('self_command')
        equip(rule())
        eventArgs.handled = true
    end
end
`
