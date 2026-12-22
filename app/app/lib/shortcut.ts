/** Windower's modifier marks, in the order it writes them, and what a player calls each. */
export const SHORTCUT_MODIFIERS: [keyof KeyboardEvent, string, string][] = [
  ['ctrlKey', '^', 'Ctrl'],
  ['altKey', '!', 'Alt'],
  ['metaKey', '@', 'Win'],
  ['shiftKey', '~', 'Shift'],
]

/** `^!f9` as a player would say it: Ctrl+Alt+F9. */
export function speakShortcut(bind: string): string {
  let rest = bind.trim()
  const parts: string[] = []
  for (const [, mark, label] of SHORTCUT_MODIFIERS) {
    if (rest.startsWith(mark)) {
      parts.push(label)
      rest = rest.slice(1)
    }
  }
  return rest ? [...parts, rest.toUpperCase()].join('+') : ''
}
