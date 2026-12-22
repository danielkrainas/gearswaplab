/**
 * The documentation section, as a list.
 *
 * The sidebar, the contents on the front page, and the "next" link at the foot
 * of every page all read this, so a page is added in one place and appears in
 * all three — and the order someone reads them in is written down rather than
 * implied by three separate lists agreeing with each other.
 */
export interface DocsSection {
  path: string
  title: string
  /** One line, for the sidebar's sake as much as the reader's. */
  blurb: string
}

export const DOCS_SECTIONS: DocsSection[] = [
  {
    path: '/docs',
    title: 'Overview',
    blurb: 'What the Lab is, what it needs, and how a file gets made.',
  },
  {
    path: '/docs/projects',
    title: 'Projects',
    blurb: 'One job, one file: names, tags, versions, duplicates, files.',
  },
  {
    path: '/docs/flow',
    title: 'The flow',
    blurb: 'Registrations, stacking, and the Lua beside the canvas.',
  },
  {
    path: '/docs/blocks',
    title: 'Blocks',
    blurb: 'Every block, what it means, and what its shape tells you.',
  },
  {
    path: '/docs/gear-sets',
    title: 'Gear sets',
    blurb: 'Naming a set, pasting one in, and letting it carry its own logic.',
  },
  {
    path: '/docs/modes',
    title: 'Modes',
    blurb: 'What you cycle in game, and how gear reads it.',
  },
  {
    path: '/docs/export',
    title: 'Exporting Lua',
    blurb: 'What comes out, and where it goes.',
  },
  {
    path: '/docs/recipes',
    title: 'Recipes and catalogs',
    blurb: 'Pieces of flow to reuse, and lists of them to share.',
  },
  {
    path: '/docs/agents',
    title: 'Your own agent',
    blurb: 'Connecting Claude or another MCP client to your projects.',
  },
]

/** The sections either side of a page, for the links at the foot of it. */
export function docsNeighbours(path: string) {
  const index = DOCS_SECTIONS.findIndex((section) => section.path === path)
  return {
    previous: index > 0 ? DOCS_SECTIONS[index - 1] : undefined,
    next: index >= 0 && index < DOCS_SECTIONS.length - 1 ? DOCS_SECTIONS[index + 1] : undefined,
  }
}
