# Gearswap Lab — Design Document

**Working title:** Gearswap Lab  
**Tagline:** A visual authoring environment for FFXI Windower GearSwap scripts

## 1. Purpose

Gearswap Lab is a web application that lets players author GearSwap configurations visually (Scratch / Blockly-style blocks) instead of writing Lua by hand. The primary code-generation target is [SnugSwap](https://github.com/danielkrainas/snugswap), a declarative helper library, but the architecture treats the target framework as pluggable so forks or alternative libraries can be supported later.

Goals:

- Lower the barrier to creating and maintaining high-quality GearSwap files.
- Make conditional logic, mode-driven sets, and layered overlays visible and editable.
- Support sharing of both complete setups and reusable logic patterns (recipes).
- Keep generated Lua clean, readable, and self-contained.

## 2. High-Level Architecture

| Layer | Technology |
|-------|------------|
| Frontend | Nuxt (Vue) |
| Backend | Go, chi router |
| Database | PostgreSQL via pgx |
| Migrations | pressly/goose |
| API contract | OpenAPI (source of truth → generated server + client) |
| Auth | Discord OAuth + email/password |
| Authorization | Simple RBAC (roles on the user) |

The Nuxt application owns the interactive editor experience and performs client-side code generation for instant feedback. The Go service handles persistence, authentication, authorization, and gated advanced features (linter, smart import).

## 3. Core Domain Concepts

### 3.1 Project (GearSwap)

A Project is one complete GearSwap configuration (typically one job).

- Belongs to a single user (owner).
- Has `visibility`: `private` (default) or `public`.
- Public projects can be viewed by anyone and forked (copied into the viewer’s account as a new private project).
- Pinned to a **framework target** (`id` + `version`), e.g. `{ id: "snugswap", version: "1.0.0" }`.
- Can be **starred** by any user who can see it, their own included. A user's star counts once, so the count is a headcount rather than a score, and a fork starts at zero.
- Contains:
  - Mode definitions
  - The composition tree (registrations + gear logic)
  - References to named gearsets (job-scoped or library)

### 3.2 Framework Target

Projects are not hard-wired to SnugSwap. A small catalog of supported frameworks/versions exists:

```ts
FrameworkTarget {
  id: string               // "snugswap", future forks, etc.
  name: string
  version: string
  supports: {              // capability flags used by the editor
    modes?: boolean
    namedGearsets?: boolean
    midcastAll?: boolean
    // ...
  }
}
```

The editor enables/disables blocks and options according to the selected target’s capabilities. Code generation is pluggable per framework+version. Users choose when to upgrade a project.

### 3.3 Modes

Modes are runtime variables the player can cycle in-game (via SnugSwap’s `add_mode` / self-commands).

- Defined **per project** in a dedicated list + form editor (not as canvas blocks).
- Kinds: `toggle` (e.g. `off`/`on`) or `enum` (list of string values).
- Fields: name, description, values, initial value.
- Referenced from the composition tree by name (`mode_is`, `gearset_from_mode`, etc.).

### 3.4 Named Gearsets

Reusable gear expressions that become `local`s in the generated Lua.

Two scopes:

- **Job-scoped** — belongs to one project, only visible while editing that project.
- **Account-wide library** — belongs to the user, can be referenced from any of their projects.

Named gearsets carry an optional description and tags. References in the tree record both name and scope so codegen stays unambiguous.

### 3.5 Recipes

Logic-only, shareable fragments of the composition tree with all concrete gear removed.

- Can be private or public.
- Applying a recipe inserts the structure into a project and leaves clear “fill in gear” placeholders.
- May declare required modes.
- Useful for distributing patterns (“Cure + light obi + SIRD when engaged”, “Pet DT overlay”, etc.) without forcing specific equipment.

### 3.6 Composition Tree

The heart of a project. A decorated tree that mirrors SnugSwap’s declarative style.

Rough shape:

```
Registration (phase + optional key)
└── GearExpression
    ├── BaseGear / SlotMap
    ├── NamedGearset reference
    ├── ModeSwitch (branches by mode value)
    ├── When (predicate → GearExpression, optional otherwise)
    └── AndCombine (ordered list of GearExpressions)
```

Every node may carry an optional free-text `description` (shown as tooltip / sidebar note and emitted as a Lua comment on codegen).

### 3.7 SlotMap / Gear Item

Represents a concrete set of equipment.

- Supports both simple string items and the common `{ name, augments }` form.
- Edited via a **two-tab interface**:
  1. **Visual tab** — list of slots with item names (friendly).
  2. **Lua table tab** — raw Lua table so users can paste output from `//gs export`.
- The same component is reused for inline gear, named gearsets, and recipe fill-in.

## 4. Visual Editor

### 4.1 Block System (Scratch-inspired)

**Hat blocks (registrations)**  
Default Idle, Default Engaged, Default Fast Cast, Default Weapon Set, Default Weapon Skill, Midcast [key], Precast [key], Pre-Midcast [key], Weapon Skill [name], Weapon Set [name], Util [name], Midcast All [list], etc.

**Gear expression blocks**  
Gear Set (inline SlotMap), Named Gear Set (reference), Empty Gear, Mode Switch, When, And Combine, Or Instead.

**Boolean / predicate reporters**  
status, buff active/not active, has pet, target is self, mode is [name] [value], MPP/HPP comparisons, weather, day, key/family, plus `and` / `or` / `not`.

**Modes and named gearsets** are managed in separate list + form UIs, not as definition blocks on the canvas. The canvas only *references* them.

### 4.2 Mutation Log & Undo

All edits produce discrete, invertible mutations. The editor maintains:

- Materialized project state
- History stack (undo)
- Future stack (redo)

This gives reliable undo/redo, dirty detection, and a foundation for a future change log.

### 4.3 Dual-Tab Gear Editor

Described in §3.7. Round-trips cleanly between the visual slot list and a Lua table representation so `//gs export` paste is first-class.

## 5. Sharing & Visibility

- Projects and recipes have `private` | `public` visibility.
- Public items are readable by anyone and can be forked.
- Stars follow visibility: a project can only be starred by someone who can already see it, so a private project is only ever starred by its owner.
- Account-wide named gearsets are private to the owner by default (individual visibility can be added later if needed).

## 6. Authentication & Authorization

- Discord OAuth (primary, low-friction for the FFXI audience).
- Email + password (fallback).
- Both paths produce the same `User` record.
- Users carry a `roles` array (`user` by default; `toy` / `beta` / `admin` assigned manually).
- Feature flags are simple role checks.

**Currently planned gated features**
- Linter (structural + semantic diagnostics on the tree)
- Smart Import (LLM-assisted conversion of existing Lua into the Lab’s internal format)

## 7. Backend Responsibilities (Go)

- Auth (Discord callback, register, login, token issuance)
- RBAC middleware
- CRUD for users, projects, named gearsets, modes, recipes
- Ownership and visibility enforcement
- Linter execution (gated)
- Smart Import orchestration (gated) — receive Lua, call LLM with schema-constrained prompt, validate returned tree, return for user review
- OpenAPI-defined surface; generated handlers + client

Postgres tables will use JSONB for the composition tree and other flexible documents while keeping relational integrity for ownership, visibility, and references.

## 8. Code Generation

- Client-side (Nuxt) for live preview.
- Emits clean, idiomatic Lua for the selected framework + version.
- Named gearsets and modes become ordinary `local`s / `add_mode` calls.
- Descriptions become Lua comments.
- Output is self-contained (no runtime dependency on the Lab or the account library).

## 9. Extensibility Notes

- Framework catalog is deliberately generic.
- New predicates or registration types can be added behind capability flags.
- Mutation types and tree node kinds are versioned by the framework target where necessary.
- Smart Import and the linter are the first “toy” features; the same gating mechanism supports future experiments.

## 10. Non-Goals (for initial versions)

- Real-time collaborative editing
- Full multi-user permissions / teams
- In-game Windower plugin that talks directly to the Lab
- Automatic inventory / augments scraping (may appear later as a gated feature)
- Supporting arbitrary non-SnugSwap GearSwap styles on day one

## 11. Open Implementation Order (suggested)

1. OpenAPI skeleton + goose migrations for core tables
2. chi + pgx wiring, auth, basic RBAC
3. Composition-tree JSON schema (shared)
4. Nuxt project shell + dual-tab gear editor component
5. Minimal block canvas that can round-trip a small hard-coded tree
6. Codegen for SnugSwap 1.x
7. Named gearsets + modes editors
8. Public/private + fork
9. Recipes
10. Gated linter and smart import

---

*This document reflects the design consensus as of the initial ideation pass. It should be updated as implementation decisions solidify.*
