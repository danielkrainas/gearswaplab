/**
 * Lua cut into tokens for colouring: enough of the grammar to tell comments,
 * strings, numbers, keywords and calls apart, which is all a reader needs.
 * Joined back together the tokens are the source exactly, so anything this
 * doesn't recognise is still shown, just uncoloured.
 */

export type LuaTokenKind =
  | 'comment'
  | 'string'
  | 'number'
  | 'keyword'
  | 'constant'
  | 'builtin'
  | 'function'
  | 'field'
  | 'operator'
  | 'text'

export interface LuaToken {
  kind: LuaTokenKind
  text: string
}

const KEYWORDS = new Set([
  'and', 'break', 'do', 'else', 'elseif', 'end', 'for', 'function', 'goto', 'if', 'in',
  'local', 'not', 'or', 'repeat', 'return', 'then', 'until', 'while',
])

const CONSTANTS = new Set(['nil', 'true', 'false'])

/** Globals a GearSwap file leans on: Lua's own, GearSwap's and the frameworks'. */
const BUILTINS = new Set([
  'ipairs', 'pairs', 'next', 'type', 'tostring', 'tonumber', 'print', 'select', 'unpack',
  'setmetatable', 'getmetatable', 'rawget', 'rawset', 'pcall', 'error', 'assert', 'require',
  'string', 'table', 'math', 'os',
  'include', 'equip', 'set_combine', 'send_command', 'add_to_chat', 'cancel_spell', 'windower',
  'player', 'pet', 'world', 'buffactive', 'sets', 'state', 'M', 'self',
  'snugs', 'gearset', 'gearset_from_mode', 'when', 'lab',
])

/** A long bracket's opening, [[ or [==[, and how many = it has. */
function longBracket(source: string, at: number): number | null {
  const match = /^\[(=*)\[/.exec(source.slice(at, at + 64))
  return match ? match[1]!.length : null
}

function longEnd(source: string, from: number, level: number): number {
  const close = `]${'='.repeat(level)}]`
  const end = source.indexOf(close, from)
  return end === -1 ? source.length : end + close.length
}

export function tokenizeLua(source: string): LuaToken[] {
  const tokens: LuaToken[] = []
  let i = 0
  let text = ''
  // The last few characters of code before this point, with comments left
  // out, so a name can tell what it follows (`.`, `{`, `function`) even when a
  // comment sits between them, as in `body = {…}, -- note` then `neck = …`.
  let tail = ''

  const push = (kind: LuaTokenKind, value: string) => {
    tail = (tail + (kind === 'comment' ? ' ' : value)).slice(-32)
    if (kind === 'text') {
      text += value
      return
    }
    if (text) {
      tokens.push({ kind: 'text', text })
      text = ''
    }
    tokens.push({ kind, text: value })
  }

  while (i < source.length) {
    const ch = source[i]!
    const rest = source.slice(i, i + 2)

    // Comments: -- to the end of the line, or a long --[[ ]] one.
    if (rest === '--') {
      const level = longBracket(source, i + 2)
      const lineEnd = source.indexOf('\n', i)
      const end = level !== null ? longEnd(source, i + 4 + level, level) : lineEnd === -1 ? source.length : lineEnd
      push('comment', source.slice(i, end))
      i = end
      continue
    }

    // Long strings, [[ ]] and [==[ ]==].
    if (ch === '[') {
      const level = longBracket(source, i)
      if (level !== null) {
        const end = longEnd(source, i + 2 + level, level)
        push('string', source.slice(i, end))
        i = end
        continue
      }
    }

    // Quoted strings, with escapes; an unclosed one stops at the line's end.
    if (ch === '"' || ch === "'") {
      let j = i + 1
      while (j < source.length && source[j] !== ch && source[j] !== '\n') {
        j += source[j] === '\\' ? 2 : 1
      }
      const end = Math.min(source[j] === ch ? j + 1 : j, source.length)
      push('string', source.slice(i, end))
      i = end
      continue
    }

    // Numbers: 12, 3.5, 1e3, 0x1F.
    if (/[0-9]/.test(ch) || (ch === '.' && /[0-9]/.test(source[i + 1] ?? ''))) {
      const match = /^(0[xX][0-9a-fA-F.]+(?:[pP][+-]?\d+)?|(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?)/.exec(source.slice(i))
      const value = match ? match[0] : ch
      push('number', value)
      i += value.length
      continue
    }

    // Names: keywords, constants, known globals, calls and fields.
    if (/[A-Za-z_]/.test(ch)) {
      const name = /^[A-Za-z_][A-Za-z0-9_]*/.exec(source.slice(i))![0]
      const before = tail.trimEnd()
      const after = source.slice(i + name.length).trimStart()
      const afterDot = before.endsWith('.') && !before.endsWith('..')
      const afterColon = before.endsWith(':') && !before.endsWith('::')
      // Called: f(x), f "x", f { x }, f [[x]]; or named by `function f`.
      const called = /^[("'{]/.test(after) || after.startsWith('[[') || after.startsWith('[=')
      const declared = /\bfunction$/.test(before) && !/^[.:]/.test(after)
      let kind: LuaTokenKind = 'text'
      if (KEYWORDS.has(name)) kind = 'keyword'
      else if (CONSTANTS.has(name)) kind = 'constant'
      else if (called || declared) kind = 'function'
      else if (afterDot || afterColon) kind = 'field'
      // A key in a table, { sets = ... }: a field, whatever global shares its name.
      else if (/^=(?!=)/.test(after) && /[{,]$/.test(before)) kind = 'field'
      else if (BUILTINS.has(name)) kind = 'builtin'
      push(kind, name)
      i += name.length
      continue
    }

    if (/[=~<>+\-*/%^#.:]/.test(ch)) {
      push('operator', ch)
      i += 1
      continue
    }

    push('text', ch)
    i += 1
  }

  if (text) tokens.push({ kind: 'text', text })
  return tokens
}

const ESCAPES: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }

function escapeHtml(value: string): string {
  return value.replace(/[&<>"']/g, (ch) => ESCAPES[ch]!)
}

/**
 * The source as escaped HTML with a span per coloured token. Built as one
 * string because a generated file runs to thousands of tokens, and a span
 * each through the virtual DOM is needlessly slow to update while typing.
 */
export function highlightLua(source: string): string {
  return tokenizeLua(source)
    .map((token) =>
      token.kind === 'text' ? escapeHtml(token.text) : `<span class="lua-${token.kind}">${escapeHtml(token.text)}</span>`,
    )
    .join('')
}
