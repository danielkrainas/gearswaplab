import type * as BlocklyType from 'blockly'

import {
  COMPARISON_OPS,
  ELEMENTS,
  GEAR_SLOTS,
  PLAYER_STATUSES,
  REGISTRATION_PHASES,
  SPELL_TYPES,
  CONTEXT_PHASES,
  type SlotMap,
} from '~/lib/tree'

/**
 * The block language.
 *
 * Everything stacks. A gear block has a previous and a next connection rather
 * than a single output, so a slot holding two of them means "layer these",
 * which is what the framework's combine does — the same shape you would draw
 * on paper. Conditions stack the same way, and a stack of them is "all of
 * these", which is the framework's default.
 *
 * That is why there is no separate "and combine" block here: stacking is the
 * combine. The tree still has one, and two stacked blocks become it.
 */

/** Connection checks, so a gear block cannot land in a condition slot. */
const GEAR = 'Gear'
const CONDITION = 'Condition'
const BRANCH = 'Branch'
const OPTION = 'Option'

const COLOURS = {
  registration: 265,
  gearset: 200,
  named: 160,
  mode: 35,
  when: 280,
  choose: 15,
  empty: 0,
  condition: 290,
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

/** A pencil, for the field that opens the gear dialog. */
const EDIT_ICON =
  'data:image/svg+xml;charset=utf-8,' +
  encodeURIComponent(
    '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="white">' +
      '<path d="M3 17.25V21h3.75L17.81 9.94l-3.75-3.75L3 17.25zM20.71 7.04a1 1 0 0 0 0-1.41l-2.34-2.34a1 1 0 0 0-1.41 0l-1.83 1.83 3.75 3.75 1.83-1.83z"/></svg>',
  )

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

/**
 * Defines the blocks on the given Blockly. Called once, after Blockly loads in
 * the browser; the library is not importable on the server.
 */
export function defineBlocks(Blockly: typeof BlocklyType, onEditGear: (blockId: string) => void) {
  Blockly.defineBlocksWithJsonArray([
    {
      type: 'gsl_registration',
      message0: '%1 %2',
      args0: [
        {
          type: 'field_dropdown',
          name: 'PHASE',
          options: REGISTRATION_PHASES.map((phase) => [phase.label, phase.value]),
        },
        { type: 'field_input', name: 'KEYS', text: '' },
      ],
      message1: 'wear %1',
      args1: [{ type: 'input_statement', name: 'GEAR', check: GEAR }],
      colour: COLOURS.registration,
      tooltip:
        'An event to dress for. Leave the keys blank for the default; separate several with commas.',
    },
    {
      type: 'gsl_named_gearset',
      message0: 'gear set %1 from %2',
      args0: [
        { type: 'field_input', name: 'NAME', text: '' },
        {
          type: 'field_dropdown',
          name: 'SCOPE',
          options: [
            ['this project', 'project'],
            ['the library', 'library'],
            ['a path', 'path'],
          ],
        },
      ],
      previousStatement: GEAR,
      nextStatement: GEAR,
      colour: COLOURS.named,
      tooltip: 'A set defined elsewhere: by name, or by a dotted path such as weapons.th.',
    },
    {
      type: 'gsl_mode_switch',
      message0: 'switch on mode %1',
      args0: [{ type: 'field_input', name: 'MODE', text: '' }],
      message1: '%1',
      args1: [{ type: 'input_statement', name: 'BRANCHES', check: BRANCH }],
      previousStatement: GEAR,
      nextStatement: GEAR,
      colour: COLOURS.mode,
      tooltip: 'One branch per value of a mode.',
    },
    {
      type: 'gsl_mode_branch',
      message0: 'when it is %1',
      args0: [{ type: 'field_input', name: 'VALUE', text: '' }],
      message1: 'wear %1',
      args1: [{ type: 'input_statement', name: 'GEAR', check: GEAR }],
      previousStatement: BRANCH,
      nextStatement: BRANCH,
      colour: COLOURS.mode,
    },
    {
      type: 'gsl_when',
      message0: 'only when %1',
      args0: [{ type: 'input_statement', name: 'COND', check: CONDITION }],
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
      message1: '%1',
      args1: [{ type: 'input_statement', name: 'OPTIONS', check: OPTION }],
      previousStatement: GEAR,
      nextStatement: GEAR,
      colour: COLOURS.choose,
      tooltip: 'The first option that produces gear wins, highest priority first.',
    },
    {
      type: 'gsl_choose_all',
      message0: 'choose every one that applies',
      message1: '%1',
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
      args1: [{ type: 'input_statement', name: 'WHEN', check: CONDITION }],
      message2: 'wear %1',
      args2: [{ type: 'input_statement', name: 'GEAR', check: GEAR }],
      previousStatement: OPTION,
      nextStatement: OPTION,
      colour: COLOURS.choose,
    },
    {
      type: 'gsl_empty',
      message0: 'no gear, deliberately',
      previousStatement: GEAR,
      nextStatement: GEAR,
      colour: COLOURS.empty,
    },

    {
      type: 'gsl_all',
      message0: 'all of',
      message1: '%1',
      args1: [{ type: 'input_statement', name: 'TESTS', check: CONDITION }],
      previousStatement: CONDITION,
      nextStatement: CONDITION,
      colour: COLOURS.conditionGroup,
      tooltip:
        'Every condition inside must hold. Like any condition, this goes in an "only when" slot rather than in a slot that wears gear.',
    },
    {
      type: 'gsl_any',
      message0: 'any of',
      message1: '%1',
      args1: [{ type: 'input_statement', name: 'TESTS', check: CONDITION }],
      previousStatement: CONDITION,
      nextStatement: CONDITION,
      colour: COLOURS.conditionGroup,
      tooltip:
        'One of the conditions inside is enough. Like any condition, this goes in an "only when" slot rather than in a slot that wears gear.',
    },
    {
      type: 'gsl_cond_name',
      message0: '%1 %2',
      args0: [
        { type: 'field_dropdown', name: 'KIND', options: NAME_CONDITIONS },
        { type: 'field_input', name: 'VALUE', text: '' },
      ],
      previousStatement: CONDITION,
      nextStatement: CONDITION,
      colour: COLOURS.condition,
    },
    {
      type: 'gsl_cond_any_of',
      message0: '%1 %2',
      args0: [
        { type: 'field_dropdown', name: 'KIND', options: LIST_CONDITIONS },
        { type: 'field_input', name: 'VALUES', text: '' },
      ],
      previousStatement: CONDITION,
      nextStatement: CONDITION,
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
      previousStatement: CONDITION,
      nextStatement: CONDITION,
      colour: COLOURS.condition,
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
      previousStatement: CONDITION,
      nextStatement: CONDITION,
      colour: COLOURS.condition,
    },
    {
      type: 'gsl_cond_mode',
      message0: 'mode %1 is %2',
      args0: [
        { type: 'field_input', name: 'MODE', text: '' },
        { type: 'field_input', name: 'VALUE', text: '' },
      ],
      previousStatement: CONDITION,
      nextStatement: CONDITION,
      colour: COLOURS.condition,
    },
  ])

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
        .appendField('gear set')
        .appendField(new Blockly.FieldLabel(describeSlots({})), 'SUMMARY')
        .appendField(
          new Blockly.FieldImage(EDIT_ICON, 14, 14, 'Edit gear', () => onEditGear(this.id)),
        )
      this.setPreviousStatement(true, GEAR)
      this.setNextStatement(true, GEAR)
      this.setColour(COLOURS.gearset)
      this.setTooltip('Equipment written out slot by slot. Click the pencil to edit it.')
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
      name: 'Registrations',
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
        { kind: 'block', type: 'gsl_mode_switch' },
        { kind: 'block', type: 'gsl_mode_branch' },
        { kind: 'block', type: 'gsl_when' },
        { kind: 'block', type: 'gsl_choose_first' },
        { kind: 'block', type: 'gsl_choose_all' },
        { kind: 'block', type: 'gsl_option' },
        { kind: 'block', type: 'gsl_empty' },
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

/** Suggestions the canvas cannot offer as datalists, kept for the dialogs. */
export const CANVAS_SUGGESTIONS = {
  phases: CONTEXT_PHASES,
  statuses: PLAYER_STATUSES,
  elements: ELEMENTS,
  spellTypes: SPELL_TYPES,
}
