<template>
  <DocsPage
    title="Blocks"
    lead="What each block means, and what its shape tells you before you drag it."
  >
    <p>
      Blocks come in three families — gear, conditions, and Lua — and the shape
      of a block says which it is and where it fits. You do not have to
      remember the rules; the pieces only go together the ways they can.
    </p>

    <h2 class="title is-4">Reading the shapes</h2>

    <div class="docs-shapes">
      <DocsBlockShape kind="gear" label="Gear — a rounded notch" />
      <DocsBlockShape kind="condition" label="Condition — a hexagon" />
      <DocsBlockShape kind="branch" label="Mode branch — a point" />
      <DocsBlockShape kind="option" label="Choose option — a tab" />
      <DocsBlockShape kind="code" label="Lua — teeth" />
    </div>

    <ul>
      <li>
        <strong>A rounded notch</strong> is gear. Blocks with one stack under
        each other, and stacking layers them.
      </li>
      <li>
        <strong>A hexagon</strong> is a condition. It plugs into a hexagonal
        hole, and nothing else does.
      </li>
      <li>
        <strong>A point</strong> is a mode branch. It belongs to a
        <em>depending on mode</em> block and goes nowhere else.
      </li>
      <li>
        <strong>A tab</strong> is an option. It belongs to a
        <em>choose</em> block.
      </li>
      <li>
        <strong>Teeth</strong> are Lua of your own: code blocks, and the two
        edges of an event where one can be attached.
      </li>
    </ul>
    <p>
      So a socket that wants branches does not look like a socket that takes
      gear, and a condition cannot be dropped where a set belongs.
    </p>

    <h2 class="title is-4">Gear blocks</h2>
    <dl>
      <dt><strong>gear: …</strong></dt>
      <dd>Equipment written out slot by slot. Click the pencil to edit the slots, or paste a table from <code>//gs export</code>.</dd>

      <dt><strong>use set … from my sets</strong></dt>
      <dd>
        A set defined elsewhere, named rather than repeated. Naming it once and
        referencing it is the difference between changing your DT set in one
        place and changing it in nine. With <em>my sets</em>, you pick the name
        from a list of the project's gear sets. The other choices are
        <em>the shared library</em> and <em>a custom path</em>; with those you
        type the name, such as <code>weapons.th</code> for a custom path, when
        the set is not one of the project's.
      </dd>

      <dt><strong>depending on mode … wear</strong></dt>
      <dd>One branch per choice of a mode: <em>when it is Normal</em>, <em>when it is DT</em>, and so on. Pick the mode from the list; on a fresh block, that lays out a branch for each of its choices for you. Each branch picks its choice from the mode's list too.</dd>

      <dt><strong>only when</strong></dt>
      <dd>Gear that applies while a condition holds, with an optional <em>otherwise wear</em> for when it does not. The condition goes in the hexagonal hole.</dd>

      <dt><strong>choose the first that applies</strong></dt>
      <dd>A list of options, each with its own condition and priority; the first one whose condition holds wins, highest priority first.</dd>

      <dt><strong>choose every one that applies</strong></dt>
      <dd>The same list, but every option that applies is layered on rather than only the first.</dd>

      <dt><strong>option, priority N</strong></dt>
      <dd>One entry in either choose block: a condition, the gear it brings, and where it sits in the order.</dd>

      <dt><strong>no gear, deliberately</strong></dt>
      <dd>Nothing, on purpose. Useful as the <em>otherwise</em> half of an <em>only when</em>, where leaving it empty would mean "unspecified" rather than "wear nothing extra".</dd>
    </dl>

    <h2 class="title is-4">Lua blocks</h2>
    <p>
      The Lab generates a file, and there is always something it has no word
      for — a helper function, an event handler, a table you keep your own way.
      A <strong>lua</strong> block holds that text and the generator writes it
      out untouched: nothing in it is read, reformatted, or checked. Click the
      pencil to write it; the block shows its first line so a stack of them can
      be told apart.
    </p>
    <p>There are two places one can go:</p>
    <dl>
      <dt><strong>lua at the top / bottom of the file</strong></dt>
      <dd>
        A block that holds Lua the file carries on its own. Stack code blocks
        inside it and they are written in that order, either above everything
        generated — after the <code>include</code>, so it can use the library —
        or below all of it. The dropdown picks which end.
      </dd>

      <dt><strong>Attached to an event</strong></dt>
      <dd>
        A code block also clips onto an event, above it or below it, and that
        is where it is written: inside <code>get_sets</code>, immediately
        before or after that event's own line. Which side you attach it to is
        which side it comes out on. Events do not stack on each other, so a
        code block always belongs to exactly one of them.
      </dd>
    </dl>
    <p>
      A code block sitting on its own belongs nowhere. It is kept with the
      project, but nothing of it is written to the file until you attach it.
    </p>

    <h2 class="title is-4">Condition blocks</h2>
    <p>
      Conditions ask about the game at the moment the gear would be worn.
      <strong>All of</strong> and <strong>any of</strong> hold other conditions,
      and they nest as deep as you need.
    </p>

    <table class="table is-fullwidth is-narrow">
      <thead>
        <tr><th>Family</th><th>Asks about</th></tr>
      </thead>
      <tbody>
        <tr>
          <td>Spell</td>
          <td>Spell is (or is one of), spell type, action type, key matched, phase.</td>
        </tr>
        <tr>
          <td>Player</td>
          <td>Status, buff active, subjob, has a pet, targets self, HP&nbsp;%, TP, MP&nbsp;%.</td>
        </tr>
        <tr>
          <td>World</td>
          <td>Weather, day.</td>
        </tr>
        <tr>
          <td>Modes</td>
          <td>Mode is — one of your project's modes, picked from a list, and one of its choices.</td>
        </tr>
      </tbody>
    </table>

    <p>
      The numeric ones — HP&nbsp;%, TP, MP&nbsp;% — come with a comparison:
      under, at most, exactly, not, at least, over. The rest match a name you
      type, and the fields suggest the values they know about, such as the
      elements for weather and day. <em>Key matched</em> takes the same names an
      event's box does; see
      <NuxtLink to="/docs/flow">The flow</NuxtLink> for what those can be.
    </p>

    <h2 class="title is-4">Warning signs</h2>
    <p>
      A block that names a gear set, mode or choice your project does not have
      carries a warning sign. Hover over it to see what is wrong; when the name
      is close to one you do have, it suggests that one. Warnings do not stop
      you saving.
    </p>

    <h2 class="title is-4">Where else blocks appear</h2>
    <p>
      The same blocks build a gear set's own logic on the
      <NuxtLink to="/docs/gear-sets">Gear sets</NuxtLink> tab, minus the
      events — a set is what an event wears, so it has no moment of its own.
    </p>
  </DocsPage>
</template>
