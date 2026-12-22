import type * as BlocklyType from 'blockly'

import {
  COMPARISON_OPS,
  ELEMENTS,
  GEAR_SLOTS,
  PLAYER_STATUSES,
  REGISTRATION_PHASES,
  SPELL_TYPES,
  CONTEXT_PHASES,
  phaseDescriptor,
  type RegistrationPhase,
  type SlotMap,
} from '~/lib/tree'
import type { KnownMode } from '~/lib/references'

/**
 * The project's own names, for the dropdowns that pick a set, a mode, or one
 * of a mode's choices. The canvas keeps this up to date as sets and modes are
 * added and renamed; the dropdowns read it each time they open.
 */
export const canvasNames: { gearsets: string[]; modes: KnownMode[] } = { gearsets: [], modes: [] }

/** What the phase dropdown's key box is introduced by, per kind of key. */
function keysLead(phase: string): string {
  const keys = phaseDescriptor(phase as RegistrationPhase)?.keys
  if (phase === 'status') return 'when status is'
  if (keys === 'one') return 'named'
  return keys === 'many' ? 'for' : ''
}

/**
 * The block language.
 *
 * Two shapes, and the shape says what a block is. Gear stacks: a gear block
 * has a previous and a next connection rather than a single output, so a slot
 * holding two of them means "layer these", which is what the framework's
 * combine does — the same shape you would draw on paper. That is why there is
 * no separate "and combine" block here: stacking is the combine. The tree
 * still has one, and two stacked blocks become it.
 *
 * Not everything that stacks is gear, though. A mode switch stacks its
 * branches and a choose stacks its options, and those blocks go nowhere else:
 * a branch belongs to the switch above it and nothing else takes one. So they
 * are drawn with their own notches — a point for a branch, a tab for an option
 * — and a socket that wants one does not look like anywhere gear goes.
 *
 * A condition plugs in. It is a hexagon, and the slots that take one are
 * hexagonal holes, so a condition cannot be dropped where gear belongs and a
 * slot that wants one says so by its shape rather than by the reader knowing
 * the rule. Combining conditions is written down for the same reason — "all
 * of" and "any of" are blocks with a hole for each condition — rather than
 * implied by stacking them.
 */

/**
 * Connection checks, so a gear block cannot land in a condition slot.
 *
 * A condition carries `Boolean` beside its own name because that is the check
 * the renderer reads to draw a connection as a hexagon. The name in front of
 * it is what actually keeps the two apart: checks match when they have a name
 * in common, and nothing that carries gear carries this one.
 */
const GEAR = 'Gear'
const CONDITION = ['Condition', 'Boolean']
/**
 * The stacking lists that are not gear. They are exported because the renderer
 * draws their notches differently, and it reads the same checks.
 *
 * Lua has three of them rather than one. A code block stacks on another code
 * block, which is `CODE`; a registration takes one above it and one below it,
 * and those are separate names so that a registration cannot end up stacked on
 * a registration — the connection would be legal if both ends said the same
 * word, and "which registration does this code belong to" is not a question
 * the canvas should be able to ask.
 */
export const BRANCH = 'Branch'
export const OPTION = 'Option'
export const CODE = 'Code'
export const CODE_BEFORE = 'CodeBefore'
export const CODE_AFTER = 'CodeAfter'

const COLOURS = {
  registration: 265,
  gearset: 200,
  named: 160,
  mode: 35,
  when: 280,
  choose: 15,
  empty: 0,
  condition: 290,
  // Lua sits away from the rest of the palette on purpose: it is the one
  // thing on the canvas the Lab does not understand, and it should not read
  // as another kind of gear.
  code: 90,
  // The grouping conditions sit a shade apart from the conditions they hold.
  // A group drawn in its children's colour is a group you cannot see the edge
  // of, which makes a nested stack look like it has spilled out of one.
  conditionGroup: 320,
}

/** Conditions that ask about one name, and what to call each one. */
export const NAME_CONDITIONS: [string, string][] = [
  ['spell is', 'spell_name'],
  ['spell type is', 'spell_type'],
  ['action type is', 'action_type'],
  ['key matched', 'key'],
  ['phase is', 'phase'],
  ['status is', 'status'],
  ['buff is active', 'buff'],
  ['subjob is', 'subjob'],
  ['weather is', 'weather'],
  ['day is', 'day'],
]

export const LIST_CONDITIONS: [string, string][] = [
  ['spell is one of', 'spell_name_any'],
  ['spell type is one of', 'spell_type_any'],
  ['any key matched', 'any_key'],
]

export const FLAG_CONDITIONS: [string, string][] = [
  ['has a pet', 'has_pet'],
  ['targets self', 'target_self'],
]

export const STAT_CONDITIONS: [string, string][] = [
  ['HP %', 'hpp'],
  ['TP', 'tp'],
  ['MP %', 'mpp'],
]

/** Draws one of the small white glyphs a clickable field carries. */
function glyph(path: string): string {
  return (
    'data:image/svg+xml;charset=utf-8,' +
    encodeURIComponent(
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="white">' + path + '</svg>',
    )
  )
}

/** The buttons that add and remove a group's holes. */
const PLUS_ICON = glyph('<path d="M11 5h2v14h-2z"/><path d="M5 11h14v2H5z"/>')
const MINUS_ICON = glyph('<path d="M5 11h14v2H5z"/>')

/** How many holes a group shows when nothing says otherwise. */
export const GROUP_SOCKETS = 2

/** A pencil, for the field that opens the gear dialog. */
const EDIT_ICON =
  'data:image/svg+xml;charset=utf-8,' +
  encodeURIComponent(
    '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="white">' +
      '<path d="M3 17.25V21h3.75L17.81 9.94l-3.75-3.75L3 17.25zM20.71 7.04a1 1 0 0 0 0-1.41l-2.34-2.34a1 1 0 0 0-1.41 0l-1.83 1.83 3.75 3.75 1.83-1.83z"/></svg>',
  )

/** A code block, which carries its Lua rather than showing it. */
export type CodeBlock = BlocklyType.Block & { source: string }

/**
 * How a code block reads on the canvas: its first line, and how many there
 * are. A stack of them is otherwise five identical blocks saying "lua".
 */
export function describeCode(source: string): string {
  const lines = source.split('\n').filter((line) => line.trim() !== '')
  if (lines.length === 0) {
    return 'nothing yet'
  }

  const first = lines[0]!.trim()
  const head = first.length > 32 ? `${first.slice(0, 31)}…` : first
  return lines.length > 1 ? `${head} · ${lines.length} lines` : head
}

/** How a gear set block reads when it is not open in the dialog. */
export function describeSlots(slots: SlotMap): string {
  const filled = Object.keys(slots)
  if (filled.length === 0) {
    return 'no gear yet'
  }

  const ordered = [
    ...GEAR_SLOTS.filter((slot) => filled.includes(slot)),
    ...filled.filter((slot) => !GEAR_SLOTS.includes(slot as (typeof GEAR_SLOTS)[number])).sort(),
  ]
  const shown = ordered.slice(0, 4).map((slot) => slot.replace(/_/g, ' ')).join(', ')
  return ordered.length > 4 ? `${shown}, …` : shown
}

/** The two grouping conditions: their block type, label, and tooltip. */
const CONDITION_GROUPS: [string, string, string][] = [
  [
    'gsl_all',
    'all of',
    'Every condition plugged in must hold. This is a condition itself, so it goes in a hexagonal hole rather than in a slot that wears gear.',
  ],
  [
    'gsl_any',
    'any of',
    'One of the conditions plugged in is enough. This is a condition itself, so it goes in a hexagonal hole rather than in a slot that wears gear.',
  ],
]

/** A grouping block, which carries how many holes it has. */
type GroupBlock = BlocklyType.BlockSvg & {
  sockets: number
  drawSockets(): void
}

/** What a canvas does when a pencil on one of its blocks is clicked. */
export interface CanvasEditors {
  editGear(blockId: string): void
  editCode(blockId: string): void
}

/**
 * Each canvas's pencils, by workspace. Block definitions are global to
 * Blockly, so one canvas defining its own click handlers would take the
 * pencils away from every other canvas open at the time (the flow, say, while
 * a gear set's dialog is open over it). Instead a pencil asks its own block's
 * workspace whom to tell.
 */
const editors = new WeakMap<BlocklyType.Workspace, CanvasEditors>()

/** Gives a canvas's pencils somewhere to go; see editors. */
export function setCanvasEditors(workspace: BlocklyType.Workspace, handlers: CanvasEditors) {
  editors.set(workspace, handlers)
}

let defined = false

/**
 * Defines the blocks on the given Blockly. Called by every canvas as it loads
 * (the library is not importable on the server), and does the work once.
 */
export function defineBlocks(Blockly: typeof BlocklyType) {
  if (defined) {
    return
  }
  defined = true
  definePickField(Blockly)
  defineExtensions(Blockly)
  Blockly.defineBlocksWithJsonArray([
    {
      type: 'gsl_registration',
      message0: '%1 %2 %3',
      args0: [
        {
          type: 'field_dropdown',
          name: 'PHASE',
          options: REGISTRATION_PHASES.map((phase) => [phase.label, phase.value]),
        },
        { type: 'field_label', name: 'KEYS_LEAD', text: '' },
        { type: 'field_input', name: 'KEYS', text: '' },
      ],
      message1: 'wear %1',
      args1: [{ type: 'input_statement', name: 'GEAR', check: GEAR }],
      // Lua only: a registration is a root, and the one thing that may sit
      // above or below it is a line of someone's own file.
      previousStatement: CODE_BEFORE,
      nextStatement: CODE_AFTER,
      colour: COLOURS.registration,
      extensions: ['gsl_registration_phase'],
    },
    {
      type: 'gsl_named_gearset',
      message0: 'use set %1 %2 from %3',
      args0: [
        { type: 'field_gsl_pick', name: 'SET', list: 'gearsets' },
        { type: 'field_input', name: 'NAME', text: '' },
        {
          type: 'field_dropdown',
          name: 'SCOPE',
          options: [
            ['my sets', 'project'],
            ['the shared library', 'library'],
            ['a custom path', 'path'],
          ],
        },
      ],
      previousStatement: GEAR,
      nextStatement: GEAR,
      colour: COLOURS.named,
      tooltip:
        'Wears one of the gear sets on the Gear sets tab, by name. From the shared library or a custom path (such as weapons.th), type the name instead.',
      extensions: ['gsl_named_gearset_scope'],
    },
    {
      type: 'gsl_mode_switch',
      message0: 'depending on mode %1',
      args0: [{ type: 'field_gsl_pick', name: 'MODE', list: 'modes' }],
      message1: 'wear %1',
      args1: [{ type: 'input_statement', name: 'BRANCHES', check: BRANCH }],
      previousStatement: GEAR,
      nextStatement: GEAR,
      colour: COLOURS.mode,
      tooltip:
        'Different gear for each choice of a mode. Pick the mode and a slot appears for each of its choices.',
    },
    {
      type: 'gsl_mode_branch',
      message0: 'when it is %1',
      args0: [{ type: 'field_gsl_pick', name: 'VALUE', list: 'branchValues' }],
      message1: 'wear %1',
      args1: [{ type: 'input_statement', name: 'GEAR', check: GEAR }],
      previousStatement: BRANCH,
      nextStatement: BRANCH,
      colour: COLOURS.mode,
      tooltip: 'One choice of the mode, and what to wear for it. Goes in a "depending on mode" block.',
    },
    {
      type: 'gsl_when',
      message0: 'only when %1',
      args0: [{ type: 'input_value', name: 'COND', check: CONDITION }],
      message1: 'wear %1',
      args1: [{ type: 'input_statement', name: 'THEN', check: GEAR }],
      message2: 'otherwise wear %1',
      args2: [{ type: 'input_statement', name: 'ELSE', check: GEAR }],
      previousStatement: GEAR,
      nextStatement: GEAR,
      colour: COLOURS.when,
      tooltip:
        'Gear that applies only while the conditions hold. Conditions go in the "only when" slot; the two below it take gear.',
    },
    {
      type: 'gsl_choose_first',
      message0: 'choose the first that applies',
      message1: 'from these options %1',
      args1: [{ type: 'input_statement', name: 'OPTIONS', check: OPTION }],
      previousStatement: GEAR,
      nextStatement: GEAR,
      colour: COLOURS.choose,
      tooltip: 'The first option that produces gear wins, highest priority first.',
    },
    {
      type: 'gsl_choose_all',
      message0: 'choose every one that applies',
      message1: 'from these options %1',
      args1: [{ type: 'input_statement', name: 'OPTIONS', check: OPTION }],
      previousStatement: GEAR,
      nextStatement: GEAR,
      colour: COLOURS.choose,
      tooltip: 'Every option that produces gear is layered on, highest priority first.',
    },
    {
      type: 'gsl_option',
      message0: 'option, priority %1',
      args0: [{ type: 'field_number', name: 'PRIORITY', value: 0, precision: 1 }],
      message1: 'only when %1',
      args1: [{ type: 'input_value', name: 'WHEN', check: CONDITION }],
      message2: 'wear %1',
      args2: [{ type: 'input_statement', name: 'GEAR', check: GEAR }],
      previousStatement: OPTION,
      nextStatement: OPTION,
      colour: COLOURS.choose,
      tooltip: 'Gear and when it applies. Goes in a choose block.',
    },
    {
      type: 'gsl_code_placement',
      message0: 'lua at the %1 of the file',
      args0: [
        {
          type: 'field_dropdown',
          name: 'POSITION',
          options: [
            ['top', 'top'],
            ['bottom', 'bottom'],
          ],
        },
      ],
      message1: '%1',
      args1: [{ type: 'input_statement', name: 'CODE', check: CODE }],
      colour: COLOURS.code,
      tooltip:
        'Lua written into the file itself, above everything generated or below it, in the order stacked here.',
    },
    {
      type: 'gsl_empty',
      message0: 'no gear, deliberately',
      previousStatement: GEAR,
      nextStatement: GEAR,
      colour: COLOURS.empty,
      tooltip: 'Changes nothing. Use it where something must be worn but nothing should change.',
    },

    {
      type: 'gsl_cond_name',
      message0: '%1 %2',
      args0: [
        { type: 'field_dropdown', name: 'KIND', options: NAME_CONDITIONS },
        { type: 'field_input', name: 'VALUE', text: '' },
      ],
      output: CONDITION,
      colour: COLOURS.condition,
      tooltip:
        'Holds when the name matches, e.g. spell is Cure IV, spell type is WhiteMagic, buff is active Sublimation: Activated, day is Lightsday. "Key matched" takes a key such as AllCure (every tier of Cure).',
    },
    {
      type: 'gsl_cond_any_of',
      message0: '%1 %2',
      args0: [
        { type: 'field_dropdown', name: 'KIND', options: LIST_CONDITIONS },
        { type: 'field_input', name: 'VALUES', text: '' },
      ],
      output: CONDITION,
      colour: COLOURS.condition,
      tooltip: 'Several names, separated by commas. Any one of them matches.',
    },
    {
      type: 'gsl_cond_flag',
      message0: '%1 %2',
      args0: [
        { type: 'field_dropdown', name: 'KIND', options: FLAG_CONDITIONS },
        {
          type: 'field_dropdown',
          name: 'VALUE',
          options: [
            ['yes', 'yes'],
            ['no', 'no'],
          ],
        },
      ],
      output: CONDITION,
      colour: COLOURS.condition,
      tooltip: 'Holds when the answer is the one picked.',
    },
    {
      type: 'gsl_cond_stat',
      message0: '%1 %2 %3',
      args0: [
        { type: 'field_dropdown', name: 'KIND', options: STAT_CONDITIONS },
        {
          type: 'field_dropdown',
          name: 'OP',
          options: COMPARISON_OPS.map((op) => [op.label, op.value]),
        },
        { type: 'field_number', name: 'VALUE', value: 50 },
      ],
      output: CONDITION,
      colour: COLOURS.condition,
      tooltip: 'Holds when the number compares as picked, at the moment gear is chosen.',
    },
    {
      type: 'gsl_cond_mode',
      message0: 'mode %1 is %2',
      args0: [
        { type: 'field_gsl_pick', name: 'MODE', list: 'modes' },
        { type: 'field_gsl_pick', name: 'VALUE', list: 'conditionValues' },
      ],
      output: CONDITION,
      colour: COLOURS.condition,
      tooltip: 'Holds while the mode is set to that choice.',
    },
  ])

  /**
   * "all of" and "any of": a hexagon with a hole for each condition it holds.
   *
   * How many holes is the block's own state rather than a fixed part of its
   * definition, because a group holds as many conditions as someone puts in
   * it. The buttons add and remove one at a time; a condition in the hole
   * being removed is unplugged onto the canvas rather than thrown away.
   */
  for (const [type, label, tooltip] of CONDITION_GROUPS) {
    Blockly.Blocks[type] = {
      sockets: GROUP_SOCKETS,

      init(this: GroupBlock) {
        this.sockets = GROUP_SOCKETS
        this.appendDummyInput('LABEL')
          .appendField(label)
          .appendField(
            new Blockly.FieldImage(PLUS_ICON, 12, 12, 'One more condition', () => {
              this.sockets += 1
              this.drawSockets()
            }),
          )
          .appendField(
            new Blockly.FieldImage(MINUS_ICON, 12, 12, 'One condition fewer', () => {
              if (this.sockets <= GROUP_SOCKETS) {
                return
              }
              this.sockets -= 1
              this.drawSockets()
            }),
          )
        this.setOutput(true, CONDITION)
        this.setColour(COLOURS.conditionGroup)
        this.setTooltip(tooltip)
        this.drawSockets()
      },

      /** Brings the holes on the block in line with how many there should be. */
      drawSockets(this: GroupBlock) {
        let drawn = 0
        while (this.getInput(`COND${drawn}`)) {
          drawn += 1
        }

        for (let i = drawn; i < this.sockets; i++) {
          this.appendValueInput(`COND${i}`).setCheck(CONDITION)
        }
        for (let i = this.sockets; i < drawn; i++) {
          // Whatever was plugged in stays on the canvas: a hole going away is
          // not a reason to lose the condition someone wrote. It is set down
          // beside the group rather than left where it was — behind it, where
          // it would look like it had gone.
          const held = this.getInput(`COND${i}`)?.connection?.targetBlock()
          if (held) {
            held.unplug()
            held.moveBy(this.getHeightWidth().width + 24, 0)
            held.bumpNeighbours()
          }
          this.removeInput(`COND${i}`, true)
        }
      },

      saveExtraState(this: GroupBlock) {
        return { sockets: this.sockets }
      },

      loadExtraState(this: GroupBlock, state: { sockets?: number }) {
        this.sockets = Math.max(GROUP_SOCKETS, state.sockets ?? GROUP_SOCKETS)
        this.drawSockets()
      },
    }
  }

  /**
   * The code block holds whatever Lua someone typed, which is more than a
   * field can show and is edited in a dialog with a real text area. Like the
   * gear set block, the text rides along as the block's own state, so it
   * survives being dragged, copied, and saved; the block itself shows a line
   * of it so a stack of them can be told apart at a glance.
   */
  Blockly.Blocks['gsl_code'] = {
    source: '',

    init(this: CodeBlock) {
      this.source = ''
      this.appendDummyInput()
        .appendField('lua')
        .appendField(new Blockly.FieldLabel(describeCode('')), 'SUMMARY')
        .appendField(
          new Blockly.FieldImage(EDIT_ICON, 14, 14, 'Edit lua', () => editors.get(this.workspace)?.editCode(this.id)),
        )
      // Above a code block, below a code block, or against a registration on
      // either side of it. See CODE_BEFORE and CODE_AFTER.
      this.setPreviousStatement(true, [CODE, CODE_AFTER])
      this.setNextStatement(true, [CODE, CODE_BEFORE])
      this.setColour(COLOURS.code)
      this.setTooltip(
        'Lua written into the file as it stands. Nothing here is read or checked by the Lab.',
      )
    },

    saveExtraState(this: CodeBlock) {
      return { source: this.source }
    },

    loadExtraState(this: CodeBlock, state: { source?: string }) {
      this.source = state.source ?? ''
      this.getField('SUMMARY')?.setValue(describeCode(this.source))
    },
  }

  /**
   * The gear set block holds a slot map, which is more than a field can carry
   * and is edited in a dialog rather than on the canvas. It rides along as the
   * block's own state, so it survives being dragged, copied, and saved.
   */
  Blockly.Blocks['gsl_gearset'] = {
    slots: {} as SlotMap,

    init(this: BlocklyType.Block & { slots: SlotMap }) {
      this.slots = {}
      this.appendDummyInput()
        .appendField('gear:')
        .appendField(new Blockly.FieldLabel(describeSlots({})), 'SUMMARY')
        .appendField(
          new Blockly.FieldImage(EDIT_ICON, 14, 14, 'Edit gear', () => editors.get(this.workspace)?.editGear(this.id)),
        )
      this.setPreviousStatement(true, GEAR)
      this.setNextStatement(true, GEAR)
      this.setColour(COLOURS.gearset)
      this.setTooltip(
        'Gear typed in right here, slot by slot. Click the pencil to fill it in. To wear one of your saved sets instead, use "use set".',
      )
    },

    saveExtraState(this: BlocklyType.Block & { slots: SlotMap }) {
      return { slots: this.slots }
    },

    loadExtraState(this: BlocklyType.Block & { slots: SlotMap }, state: { slots?: SlotMap }) {
      this.slots = state.slots ?? {}
      this.getField('SUMMARY')?.setValue(describeSlots(this.slots))
    },
  }
}

/** The blocks on offer, grouped the way they are reached for. */
export const TOOLBOX = {
  kind: 'categoryToolbox',
  contents: [
    {
      kind: 'category',
      name: 'When (events)',
      colour: String(COLOURS.registration),
      contents: [{ kind: 'block', type: 'gsl_registration' }],
    },
    {
      kind: 'category',
      name: 'Gear',
      colour: String(COLOURS.gearset),
      contents: [
        { kind: 'block', type: 'gsl_gearset' },
        { kind: 'block', type: 'gsl_named_gearset' },
        {
          kind: 'block',
          type: 'gsl_mode_switch',
          inputs: { BRANCHES: { block: { type: 'gsl_mode_branch' } } },
        },
        { kind: 'block', type: 'gsl_mode_branch' },
        { kind: 'block', type: 'gsl_when' },
        {
          kind: 'block',
          type: 'gsl_choose_first',
          inputs: { OPTIONS: { block: { type: 'gsl_option' } } },
        },
        {
          kind: 'block',
          type: 'gsl_choose_all',
          inputs: { OPTIONS: { block: { type: 'gsl_option' } } },
        },
        { kind: 'block', type: 'gsl_option' },
        { kind: 'block', type: 'gsl_empty' },
      ],
    },
    {
      kind: 'category',
      name: 'Lua',
      colour: String(COLOURS.code),
      contents: [
        {
          kind: 'block',
          type: 'gsl_code_placement',
          inputs: { CODE: { block: { type: 'gsl_code' } } },
        },
        { kind: 'block', type: 'gsl_code' },
      ],
    },
    {
      kind: 'category',
      name: 'Conditions',
      colour: String(COLOURS.condition),
      contents: [
        { kind: 'block', type: 'gsl_all' },
        { kind: 'block', type: 'gsl_any' },
        { kind: 'block', type: 'gsl_cond_name' },
        { kind: 'block', type: 'gsl_cond_any_of' },
        { kind: 'block', type: 'gsl_cond_flag' },
        { kind: 'block', type: 'gsl_cond_stat' },
        { kind: 'block', type: 'gsl_cond_mode' },
      ],
    },
  ],
}

/**
 * What a gear set can be made of: the same blocks, without the registrations
 * and without the Lua. A set is what a registration wears, so there is nothing
 * to register here and no file to write around — a set is generated wherever
 * it is used. The categories are otherwise the flow's, because a set that
 * carries its own conditions carries the same conditions.
 */
const GEAR_CATEGORIES = ['When (events)', 'Lua']

export const GEAR_TOOLBOX = {
  kind: 'categoryToolbox',
  contents: TOOLBOX.contents.filter((category) => !GEAR_CATEGORIES.includes(category.name)),
}

/** Suggestions the canvas cannot offer as datalists, kept for the dialogs. */
export const CANVAS_SUGGESTIONS = {
  phases: CONTEXT_PHASES,
  statuses: PLAYER_STATUSES,
  elements: ELEMENTS,
  spellTypes: SPELL_TYPES,
}

/** Shows or hides a field and redraws the block around it. */
function showField(field: BlocklyType.Field | null, visible: boolean) {
  if (!field || field.isVisible() === visible) return
  field.setVisible(visible)
  const block = field.getSourceBlock() as BlocklyType.BlockSvg | null
  if (block?.rendered) block.queueRender()
}

/**
 * The behaviour that is more than a definition can say.
 *
 * A registration's key box only shows for the phases that take keys, with a
 * word in front of it that says what goes in it, and its tooltip explains the
 * phase picked. A named set picks from the project's sets, or takes a typed
 * name for the library and custom paths, and NAME stays the one the converter
 * reads: the picker writes into it.
 */
function defineExtensions(Blockly: typeof BlocklyType) {
  if (!Blockly.Extensions.isRegistered('gsl_registration_phase')) {
    Blockly.Extensions.register('gsl_registration_phase', function (this: BlocklyType.Block) {
      const update = (phase: string) => {
        const lead = keysLead(phase)
        this.getField('KEYS_LEAD')?.setValue(lead)
        showField(this.getField('KEYS_LEAD'), lead !== '')
        showField(this.getField('KEYS'), lead !== '')
      }
      this.getField('PHASE')?.setValidator((phase: string) => {
        update(phase)
        return undefined
      })
      update(this.getFieldValue('PHASE'))
      this.setTooltip(() => {
        const phase = phaseDescriptor(this.getFieldValue('PHASE') as RegistrationPhase)
        const many = phase?.keys === 'many' ? ' Separate several names with commas.' : ''
        return phase ? `${phase.label}: ${phase.help}${many}` : ''
      })
    })
  }

  if (!Blockly.Extensions.isRegistered('gsl_named_gearset_scope')) {
    Blockly.Extensions.register('gsl_named_gearset_scope', function (this: BlocklyType.Block) {
      const set = this.getField('SET')
      const name = this.getField('NAME')
      const scope = this.getField('SCOPE')
      const update = (value: string) => {
        showField(set, value === 'project')
        showField(name, value !== 'project')
      }
      // Each mirrors into the other. Inside a validator the field still holds
      // its old value, so without the guard the two would echo forever.
      let mirroring = false
      const mirror = (into: BlocklyType.Field | null) => (value: string) => {
        if (!mirroring && into && into.getValue() !== value) {
          mirroring = true
          try {
            into.setValue(value)
          } finally {
            mirroring = false
          }
        }
        return undefined
      }
      set?.setValidator(mirror(name))
      name?.setValidator(mirror(set))
      scope?.setValidator((value: string) => {
        update(value)
        return undefined
      })
      update(this.getFieldValue('SCOPE'))
    })
  }
}

/** Where each picker gets its choices. */
const PICK_LISTS: Record<string, (field: BlocklyType.Field) => string[]> = {
  gearsets: () => canvasNames.gearsets,
  modes: () => canvasNames.modes.map((mode) => mode.name),
  /** A branch's choices are those of the mode its switch follows. */
  branchValues: (field) => {
    const parent = field.getSourceBlock()?.getSurroundParent()
    const mode = parent?.type === 'gsl_mode_switch' ? parent.getFieldValue('MODE') : undefined
    return canvasNames.modes.find((entry) => entry.name === mode)?.values ?? []
  },
  conditionValues: (field) => {
    const mode = field.getSourceBlock()?.getFieldValue('MODE')
    return canvasNames.modes.find((entry) => entry.name === mode)?.values ?? []
  },
}

/**
 * A dropdown of the project's own names that still holds a name it doesn't
 * list. A plain dropdown refuses a value it has no option for, which would
 * empty a block that names a set not made yet, or one from before a rename:
 * this one keeps it, shows it, and leaves the warning on the block to say it
 * points at nothing.
 */
function definePickField(Blockly: typeof BlocklyType) {
  if (Blockly.registry.hasItem(Blockly.registry.Type.FIELD, 'field_gsl_pick')) {
    return
  }

  class FieldPick extends Blockly.FieldDropdown {
    constructor(list: string) {
      super(function (this: BlocklyType.FieldDropdown) {
        const names = [...new Set((PICK_LISTS[list]?.(this) ?? []).filter(Boolean))]
        const current = (this.getValue() as string | null) ?? ''
        const options: [string, string][] = names.map((name) => [name, name])
        if (current && !names.includes(current)) options.push([current, current])
        if (!current || options.length === 0) {
          options.unshift([names.length ? 'pick…' : list === 'gearsets' ? 'no sets yet' : 'none yet', ''])
        }
        return options
      })
    }

    /** Always asks again: the project's names change while the canvas is open. */
    override getOptions(): BlocklyType.MenuOption[] {
      return super.getOptions(false)
    }

    protected override doClassValidation_(value?: string): string | null {
      return typeof value === 'string' ? value : null
    }

    static override fromJson(options: BlocklyType.FieldDropdownFromJsonConfig & { list?: string }) {
      return new FieldPick(options.list ?? '')
    }
  }

  Blockly.fieldRegistry.register('field_gsl_pick', FieldPick)
}
