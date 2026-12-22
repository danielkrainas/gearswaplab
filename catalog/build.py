#!/usr/bin/env python3
"""Builds the starter catalog: a project template per job, some recipes, and
catalog.json listing them.

The templates follow SnugSwap's own job templates. Every gear set is left
empty for the player to fill in; the flow around them (modes, conditions,
which set goes where) is the part worth starting from.

    python3 catalog/build.py

Ids are derived from each file's name, so building twice writes the same
files and a change shows up as a small diff.
"""

from __future__ import annotations

import json
import uuid
from pathlib import Path

HERE = Path(__file__).resolve().parent
FRAMEWORK = {"id": "snugswap", "version": "1.0.0"}
AUTHOR = "Gearswap Lab"
APP_VERSION = "0.1.0"
EXPORTED_AT = 1798243200  # 2026-12-26: fixed, so rebuilding changes nothing
NAMESPACE = uuid.UUID("6f1d3c52-9a43-4f0e-8a77-1b0c5e2d9a10")


# --------------------------------------------------------------------- ids --

class Ids:
    """Stable ids for one file."""

    def __init__(self, scope: str) -> None:
        self.scope = scope
        self.count = 0

    def __call__(self) -> str:
        self.count += 1
        return str(uuid.uuid5(NAMESPACE, f"{self.scope}:{self.count}"))


ID = Ids("unset")


# ------------------------------------------------------------- predicates --

def text(kind: str, value: str) -> dict:
    return {"id": ID(), "kind": kind, "value": value}


def buff(name): return text("buff", name)
def status(name): return text("status", name)
def weather(element): return text("weather", element)
def day(element): return text("day", element)
def spell_type(name): return text("spell_type", name)
def spell_name(name): return text("spell_name", name)
def action_type(name): return text("action_type", name)


def spell_type_any(*names): return {"id": ID(), "kind": "spell_type_any", "values": list(names)}
def has_pet(value=True): return {"id": ID(), "kind": "has_pet", "value": value}
def target_self(value=True): return {"id": ID(), "kind": "target_self", "value": value}
def mpp(op, value): return {"id": ID(), "kind": "mpp", "op": op, "value": value}
def hpp(op, value): return {"id": ID(), "kind": "hpp", "op": op, "value": value}
def mode_is(mode, value): return {"id": ID(), "kind": "mode_is", "mode": mode, "value": value}
def any_of(*tests): return {"id": ID(), "kind": "any", "tests": list(tests)}


# ------------------------------------------------------------------- gear --

def S(name: str) -> dict:
    """One of the project's own gear sets, by name."""
    return {"id": ID(), "kind": "named_gearset", "name": name, "scope": "project"}


def combine(*items) -> dict:
    """Layers, later over earlier. A layer that is itself layers is spread
    in place: the result is the same, and the canvas draws one stack."""
    flat = []
    for item in items:
        if isinstance(item, dict) and item["kind"] == "combine":
            flat.extend(item["items"])
        else:
            flat.append(S(item) if isinstance(item, str) else item)
    return {"id": ID(), "kind": "combine", "items": flat}


def when(predicate, then, otherwise=None) -> dict:
    node = {"id": ID(), "kind": "when", "predicate": predicate, "then": S(then) if isinstance(then, str) else then}
    if otherwise is not None:
        node["otherwise"] = S(otherwise) if isinstance(otherwise, str) else otherwise
    return node


def by_mode(mode: str, branches: dict) -> dict:
    return {
        "id": ID(),
        "kind": "mode_switch",
        "mode": mode,
        "branches": [
            {"id": ID(), "value": value, "gear": S(gear) if isinstance(gear, str) else gear}
            for value, gear in branches.items()
        ],
    }


def choose_first(*options) -> dict:
    """Options are (gear, predicate or None, priority)."""
    out = []
    for gear, test, priority in options:
        option = {"id": ID(), "priority": priority, "gear": S(gear) if isinstance(gear, str) else gear}
        if test is not None:
            option["when"] = test
        out.append(option)
    return {"id": ID(), "kind": "choose_first", "options": out}


def obi_for(element: str, storm: str, obi: str = "obi") -> dict:
    """The element's obi, on its day, in its weather, or under its storm."""
    return when(any_of(weather(element), day(element), buff(storm)), obi)


ELEMENTS = [
    ("Fire", "Firestorm"), ("Ice", "Hailstorm"), ("Wind", "Windstorm"), ("Earth", "Sandstorm"),
    ("Lightning", "Thunderstorm"), ("Water", "Rainstorm"), ("Light", "Aurorastorm"), ("Dark", "Voidstorm"),
]


# ---------------------------------------------------------------- the flow --

def reg(phase: str, keys=(), gear=None, description=None, after=None) -> dict:
    r = {"id": ID(), "phase": phase, "keys": list(keys)}
    if description:
        r["description"] = description
    if gear is not None:
        r["gear"] = S(gear) if isinstance(gear, str) else gear
    if after:
        r["after"] = [{"id": ID(), "source": after}]
    return r


# Rough heights of blocks as the canvas draws them, in workspace units. They
# only need to err on the tall side: too tall leaves a gap, too short overlaps.
BLOCK, ROW, GAP, COLUMN = 48, 52, 64, 640


def test_height(test: dict) -> int:
    if test["kind"] in ("all", "any"):
        return ROW + sum(test_height(t) for t in test["tests"])
    return BLOCK


def gear_height(gear) -> int:
    if gear is None:
        return BLOCK
    kind = gear["kind"]
    if kind == "combine":
        return sum(gear_height(g) for g in gear["items"])
    if kind == "when":
        return ROW + test_height(gear["predicate"]) + gear_height(gear["then"]) + ROW + (
            gear_height(gear["otherwise"]) if "otherwise" in gear else 0)
    if kind == "mode_switch":
        return ROW + sum(ROW + gear_height(b.get("gear")) for b in gear["branches"])
    if kind in ("choose_first", "choose_all"):
        return ROW + sum(ROW + (test_height(o["when"]) if "when" in o else 0) + gear_height(o.get("gear"))
                         for o in gear["options"])
    return BLOCK


def stack_height(r: dict) -> int:
    code = sum(ROW + 20 * c["source"].count("\n") for c in r.get("after", []) + r.get("before", []))
    return 2 * ROW + gear_height(r.get("gear")) + code


def layout(registrations: list) -> list:
    """Stacks in two columns, each going below whichever column is shorter,
    so stacks of any height never overlap."""
    bottoms = [40, 40]
    for r in registrations:
        column = bottoms.index(min(bottoms))
        r["x"] = 40 + column * COLUMN
        r["y"] = bottoms[column]
        bottoms[column] += stack_height(r) + GAP
    return registrations


def tree(*registrations) -> dict:
    return {"version": 1, "registrations": layout(list(registrations))}


# ------------------------------------------------------------------ modes --

def cycle(name, values, initial, description, mappings=None) -> dict:
    return {
        "name": name,
        "description": description,
        "kind": "cycle",
        "values": list(values),
        "initial_value": initial,
        "shortcut": None,
        "gearset_mappings": mappings or {},
    }


def switch(name, description) -> dict:
    """An off/on mode, the way SnugSwap's own templates write them."""
    return cycle(name, ["off", "on"], "off", description)


LOCK_WEAPONS = lambda: switch("lockweapons", "Lock weapons")  # noqa: E731
BURST = lambda: switch("burst", "Magic burst")  # noqa: E731

# Turns burst back off after one spell, so burst gear is never left on.
# Written for both frameworks, so the project can switch between them.
BURST_RESET = (
    "-- Magic burst lasts one spell: turn it back off once that spell is done.\n"
    "if snugs then\n"
    '  snugs:register_middleware("aftercast",\n'
    '    create_once_mode_transition("burst", "off", when():mode_is("burst", "on")))\n'
    "else\n"
    "  -- Mote: the same, once Mote's aftercast hook has run.\n"
    "  local aftercast = job_aftercast\n"
    "  function job_aftercast(...)\n"
    "    if aftercast then aftercast(...) end\n"
    '    if state.burst and state.burst.value == "on" then state.burst:set("off") end\n'
    "  end\n"
    "end"
)


# ---------------------------------------------------------------- pieces --
# Shapes several jobs share.

def gearsets(*specs) -> list:
    """Empty gear sets: (name, description)."""
    return [{"name": n, "description": d, "tags": [], "gear": {"id": ID(), "kind": "gearset", "slots": {}}}
            for n, d in specs]


UTIL_SETS = [("warp", "Warp ring and nothing else. gs c util warp"),
             ("nexus", "Nexus cape. gs c util nexus"),
             ("speed", "Movement speed. gs c util speed")]


def utility():
    return [reg("util", ["warp"], "warp"), reg("util", ["nexus"], "nexus"), reg("util", ["speed"], "speed")]


def melee_styles(values=("dd", "acc", "dt"), idle="dt"):
    """The style mode and the idle and engaged stacks that follow it."""
    return (
        cycle("style", values, values[0], "Playstyle"),
        reg("idle", gear=idle),
        reg("engaged", gear=by_mode("style", {v: v for v in values})),
    )


STYLE_SETS = {
    "dd": "Damage: the set you fight in most.",
    "acc": "Accuracy, for things that are hard to hit.",
    "dt": "Damage taken down. Also worn while idle.",
    "tank": "Maximum survivability.",
    "hybrid": "Some damage, still safe.",
}


def style_sets(values):
    return [(v, STYLE_SETS.get(v, "")) for v in values]


# -------------------------------------------------------------- the jobs --
# Each returns (name, description, tree, gear set specs, modes).

def war():
    style, idle, engaged = melee_styles()
    return ("Warrior", "Straightforward melee: a fighting set per playstyle, weapon skills, and your weapons put back after every action.",
            tree(reg("weapon_set", gear="weapons"), idle, engaged,
                 reg("weapon_skill", gear="weapon_skill"), reg("fast_cast", gear="fast_cast"), *utility()),
            [("weapons", "Your weapons, kept apart from armour so casting never strands you barehanded.")]
            + style_sets(["dd", "acc", "dt"])
            + [("weapon_skill", "Any weapon skill without a set of its own."), ("fast_cast", "")] + UTIL_SETS,
            [style])


def mnk():
    style, _, _ = melee_styles()
    return ("Monk", "Hand-to-hand damage. Impetus makes one body piece worth wearing only while it is up, so it layers onto fighting.",
            tree(reg("weapon_set", gear="weapons"),
                 reg("idle", gear=combine("dt", when(hpp("<", 90), "idle_regen"))),
                 reg("engaged", gear=combine(by_mode("style", {"dd": "dd", "acc": "acc", "dt": "dt"}), when(buff("Impetus"), "impetus"))),
                 reg("weapon_skill", gear="weapon_skill"),
                 reg("weapon_skill", ["Victory Smite"], combine("weapon_skill", when(buff("Impetus"), "impetus")),
                     description="Victory Smite hits harder with the Impetus body on."),
                 reg("fast_cast", gear="fast_cast"), *utility()),
            [("weapons", "")] + style_sets(["dd", "acc", "dt"])
            + [("idle_regen", "Extra regen while hurt and not fighting."),
               ("impetus", "Worn only while Impetus is up."),
               ("weapon_skill", "Any weapon skill without a set of its own."), ("fast_cast", "")] + UTIL_SETS,
            [style])


def whm():
    cure_layers = lambda base: combine(base, when(any_of(weather("Light"), day("Light"), buff("Aurorastorm")), "obi"),  # noqa: E731
                                       when(status("Engaged"), "sird"))
    return ("White Mage", "Healing: cures fast and for as much as they can, with a light obi and spell interruption gear layered on when they help.",
            tree(reg("weapon_set", gear="weapons"),
                 reg("idle", gear=combine("idle", when(mpp("<", 80), "idle_refresh"))),
                 reg("engaged", gear="engaged"),
                 reg("fast_cast", gear=combine("fast_cast", when(text("key", "AllCuraga"), "fast_cast_curaga")),
                     description="AllCuraga covers every tier of Curaga."),
                 reg("midcast", ["AllCure"], cure_layers("cure")),
                 reg("midcast", ["AllCuraga"], cure_layers(combine("cure", "curaga"))),
                 reg("midcast", ["Healing Magic"], "healing"),
                 reg("midcast", ["Enhancing Magic"], "enhancing"),
                 reg("midcast", ["Enfeebling Magic"], "enfeebling"),
                 reg("midcast", ["Divine Magic"], "divine"),
                 reg("midcast", ["Cursna"], "cursna"),
                 reg("midcast", ["Stoneskin"], "stoneskin"),
                 reg("midcast", ["Devotion"], "devotion"),
                 reg("midcast", ["Barfira", "Barblizzara", "Baraera", "Barstonra", "Barthundera", "Barwatera"], "barspell"),
                 reg("weapon_skill", gear="weapon_skill"), *utility()),
            [("weapons", ""), ("idle", ""), ("idle_refresh", "Extra refresh once MP is under 80%."), ("engaged", ""),
             ("fast_cast", ""), ("fast_cast_curaga", "Laid over fast cast for Curaga."),
             ("cure", "Cure potency."), ("curaga", "Laid over the cure set for Curaga."),
             ("obi", "Light obi: worn on Lightsday, in Light weather, or under Aurorastorm."),
             ("sird", "Spell interruption down, only while engaged."),
             ("healing", ""), ("enhancing", ""), ("enfeebling", ""), ("divine", ""),
             ("cursna", ""), ("stoneskin", ""), ("devotion", ""), ("barspell", "One set for every barspell."),
             ("weapon_skill", "")] + UTIL_SETS,
            [LOCK_WEAPONS()])


def blm():
    nuke = combine("elemental", *[obi_for(e, s) for e, s in ELEMENTS[:6]], when(mode_is("burst", "on"), "magic_burst"))
    return ("Black Mage", "Nuking: an elemental obi that helps only when the day or weather matches, and a magic burst mode that turns itself off after one spell.",
            tree(reg("weapon_set", gear="weapons"),
                 reg("idle", gear=combine("idle", when(mpp("<", 80), "idle_refresh"))),
                 reg("engaged", gear="engaged"),
                 reg("fast_cast", gear="fast_cast"),
                 reg("midcast", ["Elemental Magic"], nuke, after=BURST_RESET),
                 reg("midcast", ["Enfeebling Magic"], "enfeebling"),
                 reg("midcast", ["Dark Magic"], "dark"),
                 reg("midcast", ["Drain", "Aspir", "Aspir II", "Aspir III"], "drain_aspir"),
                 reg("midcast", ["Enhancing Magic"], "enhancing"),
                 reg("midcast", ["AllCure"], "cure"),
                 reg("weapon_skill", gear="weapon_skill"), *utility()),
            [("weapons", ""), ("idle", ""), ("idle_refresh", "Extra refresh once MP is under 80%."), ("engaged", ""),
             ("fast_cast", ""), ("elemental", "Magic attack and magic accuracy."),
             ("obi", "Hachirin-no-Obi or the element's own obi."),
             ("magic_burst", "Worn only while burst is on."),
             ("enfeebling", ""), ("dark", ""), ("drain_aspir", "Drain and Aspir want different gear from the rest of dark magic."),
             ("enhancing", ""), ("cure", ""), ("weapon_skill", "")] + UTIL_SETS,
            [LOCK_WEAPONS(), BURST()])


def rdm():
    return ("Red Mage", "Enhancing magic is the interesting part: duration gear on yourself, potency gear on everyone else, told apart by target.",
            tree(reg("weapon_set", gear="weapons"),
                 reg("idle", gear=combine("idle", when(mpp("<", 80), "idle_refresh"))),
                 reg("engaged", gear="engaged"),
                 reg("fast_cast", gear="fast_cast"),
                 reg("midcast", ["Enhancing Magic"],
                     combine("enhancing", when(target_self(False), "enhancing_others"), when(target_self(True), "enhancing_self"))),
                 reg("midcast", ["Refresh", "Refresh II", "Refresh III"], "refresh"),
                 reg("midcast", ["Enfeebling Magic"], "enfeebling"),
                 reg("midcast", ["Paralyze", "Paralyze II", "Slow", "Slow II", "Addle", "Addle II"],
                     combine("enfeebling", "enfeebling_mnd"), "These enfeebles scale off MND rather than INT."),
                 reg("midcast", ["Elemental Magic"], combine("elemental", when(mode_is("burst", "on"), "magic_burst")), after=BURST_RESET),
                 reg("midcast", ["AllCure"], "cure"),
                 reg("midcast", ["Dark Magic"], "dark"),
                 reg("weapon_skill", gear="weapon_skill"), *utility()),
            [("weapons", ""), ("idle", ""), ("idle_refresh", "Extra refresh once MP is under 80%."), ("engaged", ""),
             ("fast_cast", ""), ("enhancing", "What every enhancing spell shares."),
             ("enhancing_others", "Buffs on other people: potency."), ("enhancing_self", "Buffs on yourself: duration."),
             ("refresh", ""), ("enfeebling", ""), ("enfeebling_mnd", "MND pieces, laid over the enfeebling set."),
             ("elemental", ""), ("magic_burst", "Worn only while burst is on."),
             ("cure", ""), ("dark", ""), ("weapon_skill", "")] + UTIL_SETS,
            [LOCK_WEAPONS(), BURST()])


def thf():
    style, idle, engaged = melee_styles()
    return ("Thief", "Melee with one extra concern: Treasure Hunter, on its own weapon set you swap to on purpose. gs c set weapon th to tag, then back.",
            tree(reg("weapon_set", gear="weapons"), reg("weapon_set", ["th"], "weapons_th"), idle, engaged,
                 reg("weapon_skill", gear="weapon_skill"),
                 reg("weapon_skill", ["Aeolian Edge"], combine("weapon_skill", "magic_ws"),
                     description="Aeolian Edge is magic damage, so it wants magic attack."),
                 reg("fast_cast", gear="fast_cast"), *utility()),
            [("weapons", ""), ("weapons_th", "Treasure Hunter weapons.")] + style_sets(["dd", "acc", "dt"])
            + [("weapon_skill", ""), ("magic_ws", "Magic attack, for Aeolian Edge."), ("fast_cast", "")] + UTIL_SETS,
            [style])


def pld():
    values = ["tank", "hybrid", "dd", "magic"]
    sird = lambda: when(status("Engaged"), "sird")  # noqa: E731
    return ("Paladin", "Tank: enmity gear on everything that grabs attention, and spell interruption gear while you are being hit.",
            tree(reg("weapon_set", gear=by_mode("style", {v: f"weapons_{v}" for v in values})),
                 reg("idle", gear=by_mode("style", {"tank": "tank", "hybrid": "tank", "dd": "tank", "magic": "magic"})),
                 reg("engaged", gear=by_mode("style", {v: v for v in values})),
                 reg("fast_cast", gear="fast_cast"),
                 reg("midcast", ["Provoke", "Flash", "Sentinel", "Rampart", "Cover", "Palisade", "Fealty",
                                 "Holy Circle", "Intervene", "Defender", "Shield Bash"], "enmity",
                     description="Everything that generates hate shares the enmity set."),
                 reg("midcast", ["AllCure"], combine("cure", "enmity", sird())),
                 reg("midcast", ["Divine Magic"], combine("divine", sird())),
                 reg("midcast", ["Enhancing Magic"], combine("enhancing", sird())),
                 reg("midcast", ["Phalanx"], combine("phalanx", sird())),
                 reg("weapon_skill", gear="weapon_skill"),
                 reg("weapon_skill", ["Atonement"], "enmity", "Atonement scales with hate."),
                 *utility()),
            [(f"weapons_{v}", "") for v in values] + style_sets(values[:3])
            + [("magic", "Magic defence, for casters."), ("fast_cast", ""), ("enmity", "Enmity+."),
               ("sird", "Spell interruption down, only while engaged."),
               ("cure", ""), ("divine", ""), ("enhancing", ""), ("phalanx", ""), ("weapon_skill", "")] + UTIL_SETS,
            [cycle("style", values, "hybrid", "Playstyle")])


def drk():
    style, idle, engaged = melee_styles()
    return ("Dark Knight", "Heavy damage that also casts: Drain, Aspir and Absorbs want dark magic gear rather than melee gear.",
            tree(reg("weapon_set", gear="weapons"), idle, engaged, reg("fast_cast", gear="fast_cast"),
                 reg("midcast", ["Dark Magic"], "dark"),
                 reg("midcast", ["Drain", "Drain II", "Drain III", "Aspir", "Aspir II", "Aspir III"], combine("dark", "drain_aspir")),
                 reg("midcast", ["Absorb-STR", "Absorb-DEX", "Absorb-VIT", "Absorb-AGI", "Absorb-INT", "Absorb-MND",
                                 "Absorb-CHR", "Absorb-ACC", "Absorb-TP", "Absorb-Attri"], combine("dark", "absorb")),
                 reg("midcast", ["Stun"], combine("dark", "stun"), "Stun wants fast cast and magic accuracy above all else."),
                 reg("weapon_skill", gear="weapon_skill"), *utility()),
            [("weapons", "")] + style_sets(["dd", "acc", "dt"])
            + [("fast_cast", ""), ("dark", "Magic accuracy and dark magic skill."), ("drain_aspir", ""), ("absorb", ""),
               ("stun", ""), ("weapon_skill", "")] + UTIL_SETS,
            [style])


def bst():
    jugs = ["sheep", "crab", "diremite", "tiger", "chapuli", "leech"]
    styles = ["dd", "petdmg", "petdt"]
    return ("Beastmaster", "Pet job: the jug pet is a mode that picks the broth in your ammo slot, and Ready moves layer their gear onto idle.",
            tree(reg("weapon_set", gear=by_mode("style", {v: f"weapons_{v}" for v in styles})),
                 reg("idle", gear=combine(by_mode("style", {"dd": "dt", "petdmg": when(has_pet(), "pet_dd", "dt"),
                                                            "petdt": when(has_pet(), "pet_dt", "dt")}),
                                          when(spell_type("Monster"), "ready_move"))),
                 reg("engaged", gear=by_mode("style", {"dd": "dd", "petdmg": when(has_pet(), "pet_dd", "dd"),
                                                       "petdt": when(has_pet(), "pet_dt", "dd")})),
                 reg("pre_midcast", ["Call Beast", "Bestial Loyalty"],
                     combine("call_beast", by_mode("jug", {j: f"jug_{j}" for j in jugs})),
                     description="The right broth has to be on before and during the call."),
                 reg("precast", ["Reward"], "reward_precast", "Reward needs pet food in the ammo slot."),
                 reg("midcast", ["Reward"], "reward"),
                 reg("weapon_skill", gear="weapon_skill"), reg("fast_cast", gear="fast_cast"), *utility()),
            [(f"weapons_{v}", "") for v in styles]
            + [("dd", "You are doing the damage."), ("pet_dd", "Your pet is doing the damage."),
               ("pet_dt", "Keeping your pet alive."), ("dt", ""),
               ("ready_move", "Worn for Ready moves, which fire while you stand still."),
               ("call_beast", "")] + [(f"jug_{j}", "The broth in your ammo slot.") for j in jugs]
            + [("reward_precast", "Pet food in the ammo slot."), ("reward", ""), ("weapon_skill", ""), ("fast_cast", "")] + UTIL_SETS,
            [cycle("jug", jugs, "sheep", "Current jug pet", {j: f"jug_{j}" for j in jugs}),
             cycle("style", styles, "dd", "Playstyle")])


def brd():
    instruments = {"relic": "instrument_relic", "aeonic": "instrument_aeonic", "dummy": "instrument_dummy"}
    instrument = lambda: by_mode("instrument", instruments)  # noqa: E731
    weapons = lambda: by_mode("style", {"song": "weapons_song", "dw": "weapons_dw", "dd": "weapons_dd"})  # noqa: E731
    song = lambda extra: combine("song", extra)  # noqa: E731
    families = [
        (["Honor March", "Victory March", "Advancing March"], "march"),
        (["Valor Minuet", "Valor Minuet II", "Valor Minuet III", "Valor Minuet IV", "Valor Minuet V"], "minuet"),
        (["Mage's Ballad", "Mage's Ballad II", "Mage's Ballad III"], "ballad"),
        (["Knight's Minne", "Knight's Minne II", "Knight's Minne III", "Knight's Minne IV", "Knight's Minne V"], "minne"),
        (["Blade Madrigal", "Sword Madrigal"], "madrigal"),
        (["Battlefield Elegy", "Carnage Elegy"], "elegy"),
        (["Sentinel's Scherzo"], "scherzo"),
        (["Sheepfoe Mambo", "Dragonfoe Mambo"], "mambo"),
    ]
    return ("Bard", "Songs by family, each one piece on top of a shared song set. Songs skip fast cast: their cast time gear goes in precast.",
            tree(reg("idle", gear=combine("idle", weapons(), instrument())),
                 reg("engaged", gear=combine("engaged", weapons())),
                 reg("fast_cast", gear="fast_cast", description="Fast cast still applies to actual magic, like cures."),
                 reg("precast", gear=combine("precast", when(spell_type("BardSong"), combine("song", "song_precast", instrument()))),
                     description="Song cast time goes here: songs never reach fast cast."),
                 reg("midcast", gear=combine("midcast", "song_accuracy")),
                 reg("midcast", ["Scop's Operetta", "Goblin's Gavotte"], combine("song", "song_precast", "instrument_dummy"),
                     description="Dummy songs want the extra-slot instrument."),
                 reg("midcast", ["Horde's Lullaby", "Horde's Lullaby II"], combine("song", "song_accuracy", "instrument_dummy")),
                 reg("midcast", ["Foe Lullaby", "Foe Lullaby II"], combine("song", "song_accuracy", "instrument_relic")),
                 *[reg("midcast", keys, song(name)) for keys, name in families],
                 reg("midcast", ["AllCure"], "cure"),
                 reg("weapon_skill", gear="weapon_skill"), *utility()),
            [("weapons_song", ""), ("weapons_dw", "Dual wield."), ("weapons_dd", ""),
             ("instrument_relic", "e.g. Gjallarhorn: potency."), ("instrument_aeonic", "e.g. Marsyas."),
             ("instrument_dummy", "e.g. Daurdabla: extra song slots."),
             ("idle", ""), ("engaged", ""), ("fast_cast", ""), ("precast", ""),
             ("song", "The gear every song shares."), ("song_precast", "Song cast time."),
             ("song_accuracy", "Magic accuracy, for songs that have to land on an enemy."), ("midcast", "")]
            + [(name, f"Laid over the song set for {name}.") for _, name in families]
            + [("cure", ""), ("weapon_skill", "")] + UTIL_SETS,
            [cycle("style", ["song", "dw", "dd"], "song", "Playstyle"),
             cycle("instrument", ["relic", "aeonic", "dummy"], "relic", "Instrument", instruments)])


def ranged(name, description, extra_midcast=(), extra_sets=(), extra_regs=()):
    styles = ["ranged", "melee"]
    return (name, description,
            tree(reg("weapon_set", gear=by_mode("style", {v: f"weapons_{v}" for v in styles})),
                 reg("idle", gear="idle"),
                 reg("engaged", gear=by_mode("style", {v: f"engaged_{v}" for v in styles})),
                 reg("precast", gear=combine("precast", when(action_type("Ranged Attack"), "preshot")),
                     description="Shots never reach fast cast; preshot is worn as the shot begins."),
                 reg("midcast", gear=combine("midcast", when(action_type("Ranged Attack"), "midshot"), *extra_midcast)),
                 *extra_regs,
                 reg("weapon_skill", gear="weapon_skill"), reg("fast_cast", gear="fast_cast"), *utility()),
            [(f"weapons_{v}", "") for v in styles] + [("idle", "")] + [(f"engaged_{v}", "") for v in styles]
            + [("precast", ""), ("preshot", "Snapshot and rapid shot."), ("midcast", ""),
               ("midshot", "Ranged attack and ranged accuracy."), *extra_sets,
               ("weapon_skill", ""), ("fast_cast", "")] + UTIL_SETS,
            [cycle("style", styles, "ranged", "Playstyle")])


def rng():
    return ranged("Ranger", "Shooting in two stages, like casting: preshot for how fast the shot goes off, midshot for how hard it lands.",
                  extra_regs=[reg("weapon_skill", ["Trueflight", "Wildfire"], combine("weapon_skill", "magic_ws"),
                                  "Magic damage: magic attack, not ranged stats.")],
                  extra_sets=[("magic_ws", "")])


def cor():
    name, description, t, sets, modes = ranged(
        "Corsair", "Part gunner, part support. Rolls and Quick Draw are told apart by spell type, not action type.",
        extra_midcast=[when(spell_type("CorsairShot"), "quick_draw"),
                       when(any_of(spell_type("CorsairRoll"), spell_name("Double-Up")), "roll")],
        extra_sets=[("quick_draw", "Magic accuracy and magic attack."), ("roll", "Phantom Roll gear."),
                    ("magic_ws", "Magic attack."), ("obi", "Hachirin-no-Obi.")],
        extra_regs=[reg("weapon_skill", ["Leaden Salute"], combine("weapon_skill", "magic_ws", obi_for("Dark", "Voidstorm")),
                        description="Magic damage: magic attack, and the obi on a Darksday or in Dark weather."),
                    reg("weapon_skill", ["Wildfire"], combine("weapon_skill", "magic_ws", obi_for("Fire", "Firestorm")))])
    return name, description, t, sets, modes


def sam():
    style, idle, engaged = melee_styles()
    return ("Samurai", "Great katana damage: build TP quickly and spend it well, so the fighting and weapon skill sets are where the tuning is.",
            tree(reg("weapon_set", gear="weapons"), idle, engaged,
                 reg("weapon_skill", gear="weapon_skill"), reg("midcast", ["Meditate"], "meditate"),
                 reg("fast_cast", gear="fast_cast"), *utility()),
            [("weapons", "")] + style_sets(["dd", "acc", "dt"])
            + [("weapon_skill", ""), ("meditate", ""), ("fast_cast", "")] + UTIL_SETS,
            [style])


def nin():
    style, idle, engaged = melee_styles(("dd", "acc", "tank"), idle="tank")
    return ("Ninja", "Dual wielder that casts. SnugSwap groups the Ichi, Ni and San tiers, so one registration covers each kind of ninjutsu.",
            tree(reg("weapon_set", gear="weapons"), idle, engaged,
                 reg("fast_cast", gear="fast_cast"),
                 reg("precast", ["Ninjutsu"], "fast_cast_ninjutsu",
                     "Ninjutsu never reaches fast cast, so its casting gear goes on here."),
                 reg("midcast", ["AllUtsusemi"], "utsusemi", "Shadows: every tier."),
                 reg("midcast", ["ElementalNinjutsu"], "ninjutsu_elemental"),
                 reg("midcast", ["DebuffNinjutsu"], "ninjutsu_debuff"),
                 reg("midcast", ["UtilityNinjutsu"], "ninjutsu_utility"),
                 reg("midcast", ["Ninjutsu"], "ninjutsu"),
                 reg("weapon_skill", gear="weapon_skill"),
                 reg("weapon_skill", ["Blade: Yu", "Blade: Chi"], combine("weapon_skill", "magic_ws"), "Magic damage."),
                 *utility()),
            [("weapons", "")] + style_sets(["dd", "acc", "tank"])
            + [("fast_cast", ""), ("fast_cast_ninjutsu", "Shadows are worth recasting quickly."), ("utsusemi", ""),
               ("ninjutsu_elemental", "Magic attack and magic accuracy."), ("ninjutsu_debuff", "Magic accuracy only."),
               ("ninjutsu_utility", ""), ("ninjutsu", "Anything not covered above."),
               ("weapon_skill", ""), ("magic_ws", "")] + UTIL_SETS,
            [style])


def drg():
    style, _, engaged = melee_styles()
    return ("Dragoon", "Polearm damage with a wyvern. Jumps are abilities, so they go through midcast, and some pieces help only while the wyvern is out.",
            tree(reg("weapon_set", gear="weapons"),
                 reg("idle", gear=combine("dt", when(has_pet(), "wyvern"))), engaged,
                 reg("weapon_skill", gear="weapon_skill"),
                 reg("midcast", ["Jump", "High Jump", "Spirit Jump", "Soul Jump"], "jump"),
                 reg("precast", ["Angon"], "angon", "Angon throws its ammo, so the ammo has to be on first."),
                 reg("fast_cast", gear="fast_cast"), *utility()),
            [("weapons", "")] + style_sets(["dd", "acc", "dt"])
            + [("wyvern", "Worn only while the wyvern is out."), ("weapon_skill", ""), ("jump", ""),
               ("angon", "The Angon in your ammo slot."), ("fast_cast", "")] + UTIL_SETS,
            [style])


def smn():
    return ("Summoner", "Blood pacts are your avatar's actions: register BloodPactRage and BloodPactWard and every pact is covered.",
            tree(reg("weapon_set", gear="weapons"),
                 reg("idle", gear=combine(choose_first(("avatar", has_pet(), 30), ("idle_refresh", mpp("<", 75), 20), ("idle", None, 10)),
                                          when(mode_is("speed", "on"), "movement")),
                     description="Avatar out wins, then low MP, then the plain idle set."),
                 reg("engaged", gear="engaged"),
                 reg("fast_cast", gear="fast_cast"),
                 reg("precast", gear=combine("precast", when(spell_type_any("BloodPactRage", "BloodPactWard"), "pact_delay")),
                     description="Blood pact delay down, worn as the pact starts."),
                 reg("midcast", ["BloodPactRage"], "pact_rage", "Every damage pact."),
                 reg("midcast", ["BloodPactWard"], "pact_ward", "Every buff or debuff pact."),
                 reg("midcast", ["Summoning Magic"], "summoning"),
                 reg("midcast", ["AllCure"], "cure"),
                 reg("weapon_skill", gear="weapon_skill"), *utility()),
            [("weapons", ""), ("idle", "No avatar out."), ("avatar", "Avatar out: perpetuation cost down."),
             ("idle_refresh", "MP under 75%."), ("movement", "Movement speed, while the speed mode is on."),
             ("engaged", ""), ("fast_cast", ""), ("precast", ""), ("pact_delay", "Blood pact ability delay down."),
             ("pact_rage", "Pet magic attack, pet accuracy and blood pact damage."), ("pact_ward", "Summoning magic skill."),
             ("summoning", ""), ("cure", ""), ("weapon_skill", "")] + UTIL_SETS,
            [switch("speed", "Keep movement gear on while idle")])


def blu():
    base = lambda: combine("blue_magic", when(buff("Diffusion"), "diffusion"), when(buff("Efflux"), "efflux"),  # noqa: E731
                           when(status("Engaged"), "sird"))
    categories = [
        ("physical", ["Vertical Cleave", "Sinker Drill"], "Physical spells: STR, attack and accuracy."),
        ("magical", ["Subduction", "Leafstorm"], "Nukes: magic attack."),
        ("magical_acc", ["Blank Gaze", "Sheep Song"], "Debuffs: magic accuracy over damage."),
        ("breath", ["Bad Breath"], "Breath spells scale with HP."),
        ("healing", ["Magic Fruit", "Wild Carrot"], "Cure potency."),
        ("buff", ["Cocoon", "Occultation"], "Self buffs: blue magic skill."),
        ("stun", ["Head Butt"], ""),
    ]
    return ("Blue Mage", "Hundreds of spells, a handful of kinds: one set per kind, and adding a spell later is adding its name to a list.",
            tree(reg("weapon_set", gear="weapons"), reg("idle", gear="idle"), reg("engaged", gear="engaged"),
                 reg("fast_cast", gear="fast_cast"), reg("fast_cast", ["Blue Magic"], combine("fast_cast", "fast_cast_blue")),
                 reg("midcast", ["Blue Magic"], base(), "What every blue magic spell shares."),
                 *[reg("midcast", spells, combine(base(), name), f"Add more {name.replace('_', ' ')} spells to this list.")
                   for name, spells, _ in categories],
                 reg("midcast", ["AllCure"], "cure"),
                 reg("weapon_skill", gear="weapon_skill"),
                 reg("util", ["learning"], "learning", "Maximum blue magic skill, for learning spells. gs c util learning"),
                 *utility()),
            [("weapons", ""), ("idle", ""), ("engaged", ""), ("fast_cast", ""), ("fast_cast_blue", ""),
             ("blue_magic", ""), ("diffusion", "Worn only while Diffusion is up."), ("efflux", "Worn only while Efflux is up."),
             ("sird", "Spell interruption down, only while engaged.")]
            + [(name, d) for name, _, d in categories]
            + [("cure", ""), ("weapon_skill", ""), ("learning", "")] + UTIL_SETS,
            [cycle("style", ["dd", "magic", "tank"], "dd", "Playstyle")])


def pup():
    styles = ["masterdd", "autoranged", "autobruiser", "autoturtle"]
    return ("Puppetmaster", "Pet job whose styles are named for what the automaton is doing. Every weapon set needs the animator and oil.",
            tree(reg("weapon_set", gear=by_mode("style", {v: f"weapons_{v}" for v in styles}),
                     description="Every weapon set needs the animator in the ranged slot and oil in ammo."),
                 reg("idle", gear=by_mode("style", {"masterdd": "master_dt", "autoranged": "pet_ranged",
                                                    "autobruiser": "pet_bruiser", "autoturtle": "pet_turtle"})),
                 reg("engaged", gear=by_mode("style", {"masterdd": "master_dd", "autoranged": "pet_ranged",
                                                       "autobruiser": "pet_bruiser", "autoturtle": "pet_turtle"})),
                 reg("midcast", ["Repair"], "repair"),
                 reg("midcast", ["Activate", "Deus Ex Automata"], "activate"),
                 reg("weapon_skill", gear="weapon_skill"), reg("fast_cast", gear="fast_cast"), *utility()),
            [(f"weapons_{v}", "") for v in styles]
            + [("master_dt", "You are the one being hit."), ("master_dd", "You are doing the damage."),
               ("pet_ranged", "The puppet is shooting."), ("pet_bruiser", "The puppet is meleeing."),
               ("pet_turtle", "The puppet is tanking or healing."),
               ("repair", "Automaton repair gear."), ("activate", ""), ("weapon_skill", ""), ("fast_cast", "")] + UTIL_SETS,
            [cycle("style", styles, "masterdd", "Playstyle")])


def dnc():
    style, idle, engaged = melee_styles()
    return ("Dancer", "Melee that heals and debuffs with TP: waltzes want cure potency, steps want accuracy.",
            tree(reg("weapon_set", gear="weapons"), idle, engaged,
                 reg("midcast", ["Curing Waltz", "Curing Waltz II", "Curing Waltz III", "Curing Waltz IV",
                                 "Curing Waltz V", "Divine Waltz", "Divine Waltz II"], "waltz"),
                 reg("midcast", ["Quickstep", "Box Step", "Stutter Step", "Feather Step"], "step", "Steps have to land."),
                 reg("midcast", ["Violent Flourish"], "violent_flourish", "Needs magic accuracy to land."),
                 reg("weapon_skill", gear="weapon_skill"), reg("fast_cast", gear="fast_cast"), *utility()),
            [("weapons", "")] + style_sets(["dd", "acc", "dt"])
            + [("waltz", "Waltz potency and TP cost down."), ("step", "Accuracy."),
               ("violent_flourish", "Magic accuracy."), ("weapon_skill", ""), ("fast_cast", "")] + UTIL_SETS,
            [style])


def sch():
    return ("Scholar", "Gear that depends on which abilities are up: Immanence and Sublimation are buff conditions, magic burst a mode that resets itself.",
            tree(reg("weapon_set", gear="weapons"),
                 reg("idle", gear=combine("idle", when(mpp("<", 80), "idle_refresh"), when(buff("Sublimation: Activated"), "sublimation"))),
                 reg("engaged", gear="engaged"),
                 reg("fast_cast", gear="fast_cast"),
                 reg("midcast", ["Elemental Magic"],
                     combine("elemental", when(buff("Immanence"), "immanence"), when(mode_is("burst", "on"), "magic_burst")),
                     after=BURST_RESET),
                 reg("midcast", ["Enhancing Magic"], "enhancing"),
                 reg("midcast", ["AllRegen"], "regen", "Every tier of Regen."),
                 reg("midcast", ["AllCure"], "cure"),
                 reg("midcast", ["AllCuraga"], "cure"),
                 reg("midcast", ["Enfeebling Magic"], "enfeebling"),
                 reg("midcast", ["Dark Magic"], "dark"),
                 reg("midcast", ["Cursna"], "cursna"),
                 reg("midcast", ["Stoneskin"], "stoneskin"),
                 reg("weapon_skill", gear="weapon_skill"), *utility()),
            [("weapons", ""), ("idle", ""), ("idle_refresh", "Extra refresh once MP is under 80%."),
             ("sublimation", "Worn while Sublimation charges."), ("engaged", ""), ("fast_cast", ""),
             ("elemental", ""), ("immanence", "Skillchain opener: magic accuracy over damage."),
             ("magic_burst", "Worn only while burst is on."), ("enhancing", ""), ("regen", ""), ("cure", ""),
             ("enfeebling", ""), ("dark", ""), ("cursna", ""), ("stoneskin", ""), ("weapon_skill", "")] + UTIL_SETS,
            [BURST()])


def geo():
    styles = ["support", "dd", "hybrid"]
    return ("Geomancer", "Caster with a luopan. Indi- and Geo- spells share the Geomancy skill set; luopan gear helps only while it is out.",
            tree(reg("weapon_set", gear=by_mode("style", {v: f"weapons_{v}" for v in styles})),
                 reg("idle", gear=combine("idle", when(mpp("<", 80), "idle_refresh"), when(has_pet(), "luopan"))),
                 reg("engaged", gear=by_mode("style", {"support": "idle", "dd": "engaged", "hybrid": combine("idle", "engaged")})),
                 reg("fast_cast", gear="fast_cast"),
                 reg("midcast", ["Geomancy"], combine("geomancy", when(buff("Entrust"), "entrust")), "Indi- and Geo- spells."),
                 reg("midcast", ["Elemental Magic"], combine("elemental", when(mode_is("burst", "on"), "magic_burst")), after=BURST_RESET),
                 reg("midcast", ["Enfeebling Magic"], "enfeebling"),
                 reg("midcast", ["Enhancing Magic"], "enhancing"),
                 reg("midcast", ["Dark Magic"], "dark"),
                 reg("midcast", ["AllCure"], "cure"),
                 reg("weapon_skill", gear="weapon_skill"), *utility()),
            [(f"weapons_{v}", "The bell in your ranged slot drives geomancy potency.") for v in styles]
            + [("idle", ""), ("idle_refresh", "Extra refresh once MP is under 80%."),
               ("luopan", "Pet regen and pet damage taken down, while the luopan is out."), ("engaged", ""),
               ("fast_cast", ""), ("geomancy", "Geomancy skill and handbell."),
               ("entrust", "Entrust puts an Indi- spell on someone else and wants its own weapon."),
               ("elemental", ""), ("magic_burst", "Worn only while burst is on."),
               ("enfeebling", ""), ("enhancing", ""), ("dark", ""), ("cure", ""), ("weapon_skill", "")] + UTIL_SETS,
            [LOCK_WEAPONS(), cycle("style", styles, "support", "Playstyle"), BURST()])


def run():
    values = ["tank", "hybrid", "dd"]
    sird = lambda: when(status("Engaged"), "sird")  # noqa: E731
    return ("Rune Fencer", "Tank that leans on magic defence and enhancing magic. Runes and Vallation are abilities, so they go through midcast.",
            tree(reg("weapon_set", gear=by_mode("style", {v: f"weapons_{v}" for v in values})),
                 reg("idle", gear=combine("tank", when(mpp("<", 80), "idle_refresh"))),
                 reg("engaged", gear=by_mode("style", {v: v for v in values})),
                 reg("fast_cast", gear="fast_cast"),
                 reg("midcast", ["Provoke", "Flash", "Foil", "Swipe", "Lunge"], "enmity", "Everything hate-related shares one set."),
                 reg("midcast", ["Vallation", "Valiance", "Pflug"], "runes"),
                 reg("midcast", ["Enhancing Magic"], combine("enhancing", sird())),
                 reg("midcast", ["Phalanx"], combine("phalanx", sird())),
                 reg("midcast", ["AllRegen"], combine("regen", sird())),
                 reg("midcast", ["AllCure"], combine("enmity", sird())),
                 reg("weapon_skill", gear="weapon_skill"), *utility()),
            [(f"weapons_{v}", "") for v in values] + style_sets(values)
            + [("idle_refresh", "Extra refresh once MP is under 80%."), ("fast_cast", ""), ("enmity", "Enmity+."),
               ("sird", "Spell interruption down, only while engaged."),
               ("runes", "Magic defence bonus, worn as you use them."),
               ("enhancing", ""), ("phalanx", ""), ("regen", ""), ("weapon_skill", "")] + UTIL_SETS,
            [cycle("style", values, "tank", "Playstyle")])


JOBS = {
    "WAR": war, "MNK": mnk, "WHM": whm, "BLM": blm, "RDM": rdm, "THF": thf, "PLD": pld, "DRK": drk,
    "BST": bst, "BRD": brd, "RNG": rng, "SAM": sam, "NIN": nin, "DRG": drg, "SMN": smn, "BLU": blu,
    "COR": cor, "PUP": pup, "DNC": dnc, "SCH": sch, "GEO": geo, "RUN": run,
}


# --------------------------------------------------------------- recipes --
# Each returns (name, description, job, tags, kind, piece, gear set specs, modes).

def r_burst():
    return ("Magic burst that turns itself off",
            "Elemental magic with burst gear laid on while a burst mode is on, and a line of Lua that turns the mode back off after one spell.",
            None, ["nuking", "modes"], "flow",
            tree(reg("midcast", ["Elemental Magic"], combine("elemental", when(mode_is("burst", "on"), "magic_burst")), after=BURST_RESET)),
            [("elemental", "Magic attack and magic accuracy."), ("magic_burst", "Worn only while burst is on.")], [BURST()])


def r_obi():
    return ("Elemental obi, all eight elements",
            "Plug into any nuke or cure: the obi goes on when the day, the weather or your own storm matches the element.",
            None, ["nuking", "weather"], "gear",
            combine(*[obi_for(e, s) for e, s in ELEMENTS]),
            [("obi", "Hachirin-no-Obi, or the element's own obi.")], [])


def r_idle_refresh():
    return ("Idle with refresh when MP is low",
            "Your idle set, with refresh gear laid on once MP drops under 80%.",
            None, ["idle", "mages"], "flow",
            tree(reg("idle", gear=combine("idle", when(mpp("<", 80), "idle_refresh")))),
            [("idle", ""), ("idle_refresh", "Extra refresh once MP is under 80%.")], [])


def r_styles():
    return ("Playstyle mode: damage, accuracy, defence",
            "A style mode you cycle with gs c toggle style, choosing the engaged set. Idle wears the defensive one.",
            None, ["melee", "modes"], "flow",
            tree(reg("idle", gear="dt"), reg("engaged", gear=by_mode("style", {"dd": "dd", "acc": "acc", "dt": "dt"}))),
            style_sets(["dd", "acc", "dt"]), [cycle("style", ["dd", "acc", "dt"], "dd", "Playstyle")])


def r_utility():
    return ("Warp, Nexus and speed sets",
            "The three utility sets every job wants, equipped by hand with gs c util warp, nexus or speed.",
            None, ["utility"], "flow", tree(*utility()), UTIL_SETS, [])


def r_enhancing():
    return ("Enhancing: duration on yourself, potency on others",
            "One enhancing stack that tells buffs on you from buffs on someone else by target.",
            None, ["enhancing", "mages"], "flow",
            tree(reg("midcast", ["Enhancing Magic"],
                     combine("enhancing", when(target_self(False), "enhancing_others"), when(target_self(True), "enhancing_self")))),
            [("enhancing", "What every enhancing spell shares."),
             ("enhancing_others", "Buffs on other people: potency."), ("enhancing_self", "Buffs on yourself: duration.")], [])


def r_cure():
    return ("Cures with a light obi and interruption gear",
            "Cure potency, a light obi on Lightsday, in Light weather or under Aurorastorm, and spell interruption down while engaged.",
            None, ["healing"], "flow",
            tree(reg("midcast", ["AllCure"], combine("cure", when(any_of(weather("Light"), day("Light"), buff("Aurorastorm")), "obi"),
                                                     when(status("Engaged"), "sird")))),
            [("cure", "Cure potency."), ("obi", "Light obi or Hachirin-no-Obi."), ("sird", "Spell interruption down.")], [])


def r_sird():
    return ("Spell interruption while engaged",
            "Plug in beside any spell's gear: interruption rate down, only while something is hitting you.",
            None, ["tanking", "casting"], "gear",
            when(status("Engaged"), "sird"),
            [("sird", "Spell interruption down.")], [])


def r_enmity():
    return ("Enmity on every hate tool",
            "Provoke, Flash and the other attention grabbers sharing one enmity set. Trim the list to your job.",
            None, ["tanking"], "flow",
            tree(reg("midcast", ["Provoke", "Flash", "Sentinel", "Rampart", "Foil", "Swipe", "Lunge"], "enmity")),
            [("enmity", "Enmity+.")], [])


def r_shots():
    return ("Ranged attacks: preshot and midshot",
            "Snapshot as a shot begins and ranged damage as it lands, on any job that shoots.",
            None, ["ranged"], "flow",
            tree(reg("precast", gear=combine("precast", when(action_type("Ranged Attack"), "preshot"))),
                 reg("midcast", gear=combine("midcast", when(action_type("Ranged Attack"), "midshot")))),
            [("precast", ""), ("preshot", "Snapshot and rapid shot."), ("midcast", ""), ("midshot", "Ranged attack and accuracy.")], [])


def r_avatar_idle():
    return ("Idle that knows when your pet is out",
            "Pet gear while a pet is out, refresh when MP is low, otherwise plain idle: the first that applies wins.",
            None, ["pets", "idle"], "flow",
            tree(reg("idle", gear=choose_first(("idle_pet", has_pet(), 30), ("idle_refresh", mpp("<", 75), 20), ("idle", None, 10)))),
            [("idle", ""), ("idle_pet", "Pet out."), ("idle_refresh", "MP under 75%.")], [])


def r_th():
    return ("Treasure Hunter weapon set",
            "Your weapons, plus a TH set to swap to on purpose: gs c set weapon th to tag, gs c set weapon $default to go back.",
            "THF", ["treasure hunter"], "flow",
            tree(reg("weapon_set", gear="weapons"), reg("weapon_set", ["th"], "weapons_th")),
            [("weapons", ""), ("weapons_th", "Treasure Hunter weapons.")], [])


RECIPES = {
    "magic-burst": r_burst, "elemental-obi": r_obi, "idle-refresh": r_idle_refresh, "playstyle-mode": r_styles,
    "utility-sets": r_utility, "enhancing-self-and-others": r_enhancing, "cure-light-obi": r_cure,
    "spell-interruption": r_sird, "enmity-tools": r_enmity, "ranged-shots": r_shots,
    "pet-aware-idle": r_avatar_idle, "treasure-hunter": r_th,
}


# ------------------------------------------------------------------ write --

def write(path: Path, data: dict) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n")


def main() -> None:
    global ID
    items = []

    for job, build in JOBS.items():
        ID = Ids(f"project:{job}")
        name, description, flow, sets, modes = build()
        file = f"projects/{job.lower()}.gsl.json"
        write(HERE / file, {
            "format": "gearswaplab.project",
            "format_version": 1,
            "exported_at": EXPORTED_AT,
            "app_version": APP_VERSION,
            "project": {
                "name": f"{name} starter",
                "description": description,
                "job": job,
                "tags": ["starter"],
                "framework": FRAMEWORK,
                "lua_file_name": None,
                "tree": flow,
                "modes": modes,
                "gearsets": gearsets(*sets),
            },
        })
        items.append({"kind": "project", "name": f"{name} starter", "description": description,
                      "job": job, "tags": ["starter"], "url": file})

    for slug, build in RECIPES.items():
        ID = Ids(f"recipe:{slug}")
        name, description, job, tags, kind, piece, sets, modes = build()
        file = f"recipes/{slug}.recipe.json"
        recipe = {"name": name, "description": description, "author": AUTHOR, "job": job, "tags": tags,
                  "framework": FRAMEWORK, "kind": kind, "gearsets": gearsets(*sets), "modes": modes}
        recipe["tree" if kind == "flow" else "gear"] = piece
        write(HERE / file, {"format": "gearswaplab.recipe", "format_version": 1, "exported_at": EXPORTED_AT,
                            "app_version": APP_VERSION, "recipe": recipe})
        item = {"kind": "recipe", "name": name, "description": description, "tags": tags, "url": file}
        if job:
            item["job"] = job
        items.append(item)

    write(HERE / "catalog.json", {
        "format": "gearswaplab.catalog",
        "format_version": 1,
        "name": "Gearswap Lab starters",
        "description": "A starting project for every job, after SnugSwap's own job templates, and recipes for the patterns they share. Every gear set is empty: fill in your own gear.",
        "author": AUTHOR,
        "homepage": "https://github.com/danielkrainas/gearswaplab/tree/main/catalog",
        "items": items,
    })
    print(f"{len(JOBS)} projects, {len(RECIPES)} recipes")


if __name__ == "__main__":
    main()
