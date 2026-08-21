<template>
  <DocsPage
    title="Gear sets"
    lead="Name a set once, reference it anywhere, and let it carry the logic that belongs to it."
  >
    <p>
      A project's Gear sets tab holds the sets you want to name. A named set
      becomes a <code>local</code> in the generated file, and the flow refers to
      it with a <em>gear set … from this project</em> block instead of repeating
      the slots.
    </p>

    <h2 class="title is-4">Slots</h2>
    <p>
      The Slots tab is a row per equipment slot. It is the fast way to write a
      set down, and it is what most sets are: main, sub, range, ammo, and the
      rest, each holding an item name.
    </p>
    <p>
      Beside it is a <strong>Lua</strong> tab holding the same set as a raw
      table, so the output of <code>//gs export</code> in game can be pasted
      straight in rather than retyped. The two tabs are two views of one set;
      the Lua tab hands its contents over when they parse, and tells you when
      they do not. A pasted set can carry slots the editor does not list, and
      they are kept.
    </p>

    <h2 class="title is-4">Conditions and overlays</h2>
    <p>
      The second tab is a canvas, with the same blocks the flow uses. It is
      there because a set is not always just slots. SnugSwap lets a set lay
      another over itself and decide for itself when it applies, and that logic
      often belongs to the set rather than to the project using it: an obi that
      only goes on when the weather agrees is a fact about that set, wherever it
      is worn.
    </p>
    <p>
      So a gear set holds what a slot in the flow holds — a gear expression.
      Most sets are the plain case and the Slots tab is all you need. When a set
      grows a condition or an overlay, the Slots tab keeps editing the gear the
      set is built on, and the list marks the set <em>conditional</em> so you
      can see which sets carry logic of their own.
    </p>
    <p>
      The value of this shows up when a set is used in more than one place: the
      condition travels with the set instead of being repeated — and corrected
      in only one place — at every registration that wears it.
    </p>

    <h2 class="title is-4">Where sets live</h2>
    <p>
      Today a named set belongs to the project it was made in, and forking a
      project copies its sets along with everything else. Sets shared across
      projects from an account-wide library are not part of the site yet.
    </p>
  </DocsPage>
</template>
