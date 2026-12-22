# Gearswap Lab: the project format

A project generates one GearSwap Lua file, for the SnugSwap library or for
Mote's include (its `framework`: `snugswap` or `mote`); the flow means the same
for both. It has three parts: the **flow** (`tree`), the **gear sets**, and the **modes**.
`get_project` returns all three; `get_lua` shows the file they produce.

`id` fields can be left out of anything you write: the app fills them in. Keep
the ids you were given when you change an existing flow, so the user's canvas
keeps its layout. `x`/`y` place a block on the user's canvas; leave them out
on new blocks and the app places them.

## The flow (`tree`)

```json
{ "version": 1, "registrations": [ Registration, … ], "code": [ CodePlacement, … ] }
```

### Registration: a moment the player dresses for

```json
{ "phase": "midcast", "keys": ["Cure III", "Cure IV"], "gear": GearExpression,
  "description": "optional", "before": [CodeBlock], "after": [CodeBlock] }
```

| phase | keys | Generates |
| --- | --- | --- |
| `idle` | none | `snugs:default_idle(gear)` |
| `engaged` | none | `snugs:default_engaged(gear)` |
| `status` | one or more statuses: `Idle`, `Engaged`, `Resting`, `Dead` | `snugs:add(sets.status, key, gear)` |
| `fast_cast` | spell or ability names, or none for the default | `snugs:fastcast(key, gear)` / `fastcast_all({...})` / `default_fastcast` |
| `precast` | as above | `snugs:precast…` |
| `midcast` | as above | `snugs:midcast…` |
| `pre_midcast` | one or more (no default) | `snugs:premidcast…` |
| `weapon_skill` | weapon skill names, or none for the default | `snugs:weaponskill…` |
| `weapon_set` | a set name, or none for the default | `snugs:weaponset(name, gear)` |
| `util` | a name: `warp`, `nexus`, `speed`, or your own | `snugs:util(name, gear)` |

Keys can also be what SnugSwap matches actions by: a family such as `AllCure`,
a category such as `ElementalNinjutsu`, a spell type such as `WhiteMagic`, or
a skill. Several keys on one registration is one `_all` call.

`gear` absent means the socket is empty (the registration wears nothing).

### GearExpression: what to wear

Every expression has a `kind`, and may have a `description`.

- `{"kind": "gearset", "slots": SlotMap}`: gear written out slot by slot.
- `{"kind": "named_gearset", "name": "idle_dt", "scope": "project"}`: a named
  set. `scope` is `project` (one of this project's gear sets, matched by name
  ignoring case), `library`, or `path` (a dotted path into SnugSwap's `sets`
  table, such as `weapons.th`, written as `sets.weapons.th`).
- `{"kind": "mode_switch", "mode": "IdleMode", "branches": [{"value": "Normal", "gear": GearExpression}, …]}`:
  one branch per value of a mode (`gearset_from_mode`). For a boolean mode the
  values are `"true"` and `"false"`.
- `{"kind": "when", "predicate": Predicate, "then": GearExpression, "otherwise": GearExpression}`:
  gear that applies only while the condition holds. `otherwise` is optional.
- `{"kind": "combine", "items": [GearExpression, …]}`: layers; each later item
  overrides the slots it fills (`and_combine`).
- `{"kind": "choose_first", "options": [Option, …]}`: the first option, by
  priority, whose condition holds. `choose_all` layers every option that holds.
  An option is `{"when": Predicate, "priority": 0, "gear": GearExpression}`;
  without `when` it always applies.
- `{"kind": "empty"}`: deliberately no gear.

### SlotMap

```json
{ "main": "Daybreak", "head": "Bunzi's Hat",
  "left_ring": { "name": "Stikini Ring +1", "bag": "wardrobe2" },
  "back": { "name": "Alaunus's Cape", "augments": ["MND+20", "Eva.+20 /Mag. Eva.+20"] } }
```

Slots: `main`, `sub`, `range`, `ammo`, `head`, `neck`, `left_ear`,
`right_ear`, `body`, `hands`, `left_ring`, `right_ring`, `back`, `waist`,
`legs`, `feet`. GearSwap's aliases (`ear1`, `ring2`, `ranged`…) also work.
An item is a name, or `{name, augments?, bag?, priority?}`. Use the item's
exact in-game name.

### Predicate: a condition

- Groups: `{"kind": "all", "tests": [Predicate, …]}`, `{"kind": "any", "tests": […]}`.
- One name, `{"kind": K, "value": "…"}`, where K is:
  `spell_name` (`Cure IV`), `spell_type` (`WhiteMagic`, `BlackMagic`,
  `Ninjutsu`, `BlueMagic`, `BardSong`, `SummonerPact`, `Geomancy`, `Trust`,
  `JobAbility`, `WeaponSkill`, `Item`), `action_type` (`Magic`), `key`
  (anything SnugSwap matched by, such as `AllCure`), `phase` (`precast`,
  `midcast`, `aftercast`, `pet_midcast`, `pet_aftercast`, `pet_change`,
  `status_change`, `self_command`), `status` (`Idle`, `Engaged`, `Resting`,
  `Dead`), `subjob` (`NIN`), `buff` (`Aftermath`), `weather` and `day` (`Fire`,
  `Ice`, `Wind`, `Earth`, `Lightning`, `Water`, `Light`, `Dark`).
- A list, matching any: `{"kind": "spell_name_any" | "spell_type_any" | "any_key", "values": ["…", …]}`.
- True or false: `{"kind": "has_pet" | "target_self", "value": true}`.
- A number: `{"kind": "hpp" | "tp" | "mpp", "op": "<", "value": 50}`; `op` is
  one of `==`, `~=`, `>`, `<`, `>=`, `<=`.
- A mode: `{"kind": "mode_is", "mode": "IdleMode", "value": "DT"}`.

There is no `not`: ask the opposite question (`has_pet` false) or use
`otherwise`.

### Lua of the user's own

`code` holds hand-written Lua placed at the `top` (after the include) or the
`bottom` (after `wire_all`) of the file:
`{"position": "top", "blocks": [{"source": "-- any Lua"}]}`. A registration's
`before`/`after` hold Lua written just before or after its own line. It is
written out untouched; leave the user's alone unless asked.

## Gear sets

A named set: `name`, optional `description` and `tags`, and `gear`, a
GearExpression (usually `{"kind": "gearset", "slots": {…}}`). Names are
unique in a project, ignoring case. The flow and mode mappings refer to sets
by name.

## Modes

```json
{ "name": "IdleMode", "kind": "cycle", "values": ["Normal", "DT"],
  "initial_value": "Normal", "shortcut": "^f1", "description": "optional",
  "gearset_mappings": { "DT": "idle_dt" } }
```

- `kind` is `cycle` (steps through `values`) or `boolean` (true/false, no
  `values`; `initial_value` is `"true"` or `"false"`).
- `shortcut` is one key in GearSwap's bind syntax: `^` Ctrl, `!` Alt,
  `@` Win, then the key, such as `^f1` or `!d`.
- `gearset_mappings` maps a value to a gear set name.
- Names and shortcuts are unique in a project. At most 64 modes of up to 32
  values each.

## Example

A white mage whose idle switches on a mode, and who has a Cure set:

```json
{
  "version": 1,
  "registrations": [
    { "phase": "idle", "keys": [], "gear": {
        "kind": "mode_switch", "mode": "IdleMode", "branches": [
          { "value": "Normal", "gear": { "kind": "named_gearset", "name": "idle", "scope": "project" } },
          { "value": "DT", "gear": { "kind": "named_gearset", "name": "idle_dt", "scope": "project" } }
        ] } },
    { "phase": "midcast", "keys": ["AllCure"], "gear": {
        "kind": "when", "predicate": { "kind": "weather", "value": "Light" },
        "then": { "kind": "combine", "items": [
          { "kind": "named_gearset", "name": "cure", "scope": "project" },
          { "kind": "gearset", "slots": { "waist": "Hachirin-no-Obi" } } ] },
        "otherwise": { "kind": "named_gearset", "name": "cure", "scope": "project" } } }
  ]
}
```
