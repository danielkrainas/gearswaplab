import type { GearItem, SlotMap } from '~/lib/tree'

/**
 * Reading and writing the Lua table form of a gear set.
 *
 * Pasting the output of `//gs export` is a first-class way to fill a set, so
 * the parser accepts what the game actually prints — a `sets.foo = { … }`
 * assignment, single or double quotes, trailing commas, nested item tables
 * with augments — rather than a tidied-up subset of it.
 *
 * This is deliberately a parser for table literals, not for Lua: an exported
 * set is data, and anything with real expressions in it belongs in the visual
 * editor instead.
 */

type LuaValue = string | number | boolean | LuaTable

interface LuaTable {
  /** Keyed fields, e.g. `name = "Volte Cap"`. */
  fields: Record<string, LuaValue>
  /** Positional values, e.g. the entries of an `augments` list. */
  items: LuaValue[]
}

interface Token {
  kind: 'punct' | 'string' | 'number' | 'name'
  value: string
}

const PUNCTUATION = new Set(['{', '}', '[', ']', '=', ',', ';'])

/**
 * Parses a Lua table of equipment into a slot map. Throws an Error whose
 * message is meant to be shown to whoever pasted the text.
 */
export function parseLuaSlots(text: string): SlotMap {
  const tokens = tokenize(text)
  if (tokens.length === 0) {
    return {}
  }

  // `//gs export` writes an assignment; the interesting part starts at the
  // first brace either way.
  const start = tokens.findIndex((token) => token.kind === 'punct' && token.value === '{')
  if (start === -1) {
    throw new Error('No table found. Paste something of the form { head = "…", body = "…" }.')
  }

  const parser = new Parser(tokens.slice(start))
  const table = parser.table()
  parser.expectEnd()

  const slots: SlotMap = {}
  for (const [slot, value] of Object.entries(table.fields)) {
    slots[slot] = toGearItem(slot, value)
  }
  if (table.items.length > 0) {
    throw new Error('Every entry needs a slot name, e.g. head = "Volte Cap".')
  }
  return slots
}

/** Writes a slot map back out as a Lua table, in the conventional slot order. */
export function formatLuaSlots(slots: SlotMap, order: readonly string[]): string {
  const known = order.filter((slot) => slots[slot])
  const extra = Object.keys(slots)
    .filter((slot) => !order.includes(slot))
    .sort()

  const lines = [...known, ...extra].map((slot) => `  ${slot} = ${formatItem(slots[slot]!)},`)
  if (lines.length === 0) {
    return '{\n}'
  }
  return `{\n${lines.join('\n')}\n}`
}

function formatItem(item: GearItem): string {
  const parts: string[] = []
  const decorated = item.augments?.length || item.bag || item.priority !== undefined

  if (!decorated) {
    return quote(item.name)
  }

  parts.push(`name = ${quote(item.name)}`)
  if (item.augments?.length) {
    parts.push(`augments = { ${item.augments.map(quote).join(', ')} }`)
  }
  if (item.bag) {
    parts.push(`bag = ${quote(item.bag)}`)
  }
  if (item.priority !== undefined) {
    parts.push(`priority = ${item.priority}`)
  }
  return `{ ${parts.join(', ')} }`
}

function quote(value: string): string {
  return `"${value.replace(/\\/g, '\\\\').replace(/"/g, '\\"')}"`
}

function toGearItem(slot: string, value: LuaValue): GearItem {
  if (typeof value === 'string') {
    return { name: value }
  }
  if (typeof value !== 'object') {
    throw new Error(`${slot} must be an item name or a table, not ${typeof value}.`)
  }

  const name = value.fields.name
  if (typeof name !== 'string') {
    throw new Error(`${slot} is a table without a name field.`)
  }

  const item: GearItem = { name }
  const augments = value.fields.augments
  if (augments !== undefined) {
    if (typeof augments !== 'object') {
      throw new Error(`${slot}: augments must be a list of strings.`)
    }
    item.augments = augments.items.map((entry) => {
      if (typeof entry !== 'string') {
        throw new Error(`${slot}: augments must be a list of strings.`)
      }
      return entry
    })
  }
  if (typeof value.fields.bag === 'string') {
    item.bag = value.fields.bag
  }
  if (typeof value.fields.priority === 'number') {
    item.priority = value.fields.priority
  }
  return item
}

function tokenize(text: string): Token[] {
  const tokens: Token[] = []
  let index = 0

  while (index < text.length) {
    const char = text[index]!

    if (/\s/.test(char)) {
      index++
      continue
    }

    // Lua comments: a line comment, or a long comment --[[ … ]].
    if (char === '-' && text[index + 1] === '-') {
      if (text.startsWith('--[[', index)) {
        const end = text.indexOf(']]', index + 4)
        index = end === -1 ? text.length : end + 2
        continue
      }
      const newline = text.indexOf('\n', index)
      index = newline === -1 ? text.length : newline + 1
      continue
    }

    if (PUNCTUATION.has(char)) {
      tokens.push({ kind: 'punct', value: char })
      index++
      continue
    }

    if (char === '"' || char === "'") {
      const { value, next } = readString(text, index)
      tokens.push({ kind: 'string', value })
      index = next
      continue
    }

    if (/[0-9]/.test(char) || (char === '-' && /[0-9]/.test(text[index + 1] ?? ''))) {
      const match = /^-?[0-9]+(\.[0-9]+)?/.exec(text.slice(index))!
      tokens.push({ kind: 'number', value: match[0] })
      index += match[0].length
      continue
    }

    const name = /^[A-Za-z_][A-Za-z0-9_.]*/.exec(text.slice(index))
    if (name) {
      tokens.push({ kind: 'name', value: name[0] })
      index += name[0].length
      continue
    }

    throw new Error(`Unexpected character ${JSON.stringify(char)}.`)
  }

  return tokens
}

function readString(text: string, start: number): { value: string; next: number } {
  const quoteChar = text[start]
  let value = ''
  let index = start + 1

  while (index < text.length) {
    const char = text[index]!
    if (char === '\\') {
      const escaped = text[index + 1]
      if (escaped === undefined) {
        break
      }
      value += escaped === 'n' ? '\n' : escaped === 't' ? '\t' : escaped
      index += 2
      continue
    }
    if (char === quoteChar) {
      return { value, next: index + 1 }
    }
    value += char
    index++
  }

  throw new Error('Unterminated string: a quote is left open.')
}

class Parser {
  private index = 0

  constructor(private readonly tokens: Token[]) {}

  table(): LuaTable {
    this.expectPunct('{')

    const table: LuaTable = { fields: {}, items: [] }
    while (!this.atPunct('}')) {
      const key = this.tryKey()
      const value = this.value()

      if (key === null) {
        table.items.push(value)
      } else {
        table.fields[key] = value
      }

      if (this.atPunct(',') || this.atPunct(';')) {
        this.index++
        continue
      }
      break
    }

    this.expectPunct('}')
    return table
  }

  /** Reads `name =` or `["name"] =`, or nothing for a positional value. */
  private tryKey(): string | null {
    const token = this.peek()
    if (!token) {
      throw new Error('The table ends before it is closed.')
    }

    if (token.kind === 'name' && this.isPunct(this.tokens[this.index + 1], '=')) {
      this.index += 2
      return token.value
    }
    if (this.isPunct(token, '[')) {
      const key = this.tokens[this.index + 1]
      if (!key || (key.kind !== 'string' && key.kind !== 'number')) {
        throw new Error('A bracketed key must be a string or a number.')
      }
      this.expectPunct('[')
      this.index++
      this.expectPunct(']')
      this.expectPunct('=')
      return key.value
    }
    return null
  }

  private value(): LuaValue {
    const token = this.peek()
    if (!token) {
      throw new Error('A value is missing before the end of the table.')
    }

    if (this.isPunct(token, '{')) {
      return this.table()
    }

    this.index++
    switch (token.kind) {
      case 'string':
        return token.value
      case 'number':
        return Number(token.value)
      case 'name':
        if (token.value === 'true' || token.value === 'false') {
          return token.value === 'true'
        }
        throw new Error(`${token.value} is not a value this editor can read; use the visual tab.`)
      default:
        throw new Error(`Unexpected ${JSON.stringify(token.value)}.`)
    }
  }

  expectEnd(): void {
    if (this.peek()) {
      throw new Error('There is more than one table here; paste a single set.')
    }
  }

  private expectPunct(value: string): void {
    if (!this.atPunct(value)) {
      const found = this.peek()
      throw new Error(
        found
          ? `Expected ${JSON.stringify(value)} but found ${JSON.stringify(found.value)}.`
          : `Expected ${JSON.stringify(value)} but the text ended.`,
      )
    }
    this.index++
  }

  private atPunct(value: string): boolean {
    return this.isPunct(this.peek(), value)
  }

  private isPunct(token: Token | undefined, value: string): boolean {
    return token?.kind === 'punct' && token.value === value
  }

  private peek(): Token | undefined {
    return this.tokens[this.index]
  }
}
