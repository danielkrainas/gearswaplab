<template>
  <DocsPage
    title="Modes"
    lead="The switches you flip in game, and the gear that reads them."
  >
    <p>
      A mode is a named value you change while playing — an idle mode you cycle
      between Normal and DT, a toggle for whether you want your capacity ring
      on. The Modes tab defines them; the flow reads them.
    </p>

    <h2 class="title is-4">Two kinds</h2>
    <ul>
      <li>
        <strong>List of choices</strong> — steps through values of its own, in
        the order you list them.
      </li>
      <li>
        <strong>On / off switch (true or false)</strong> — flipped between true
        and false.
      </li>
    </ul>
    <p>
      A new mode starts as a list of choices with the values
      <code>off, on</code>, starting at <code>off</code>. That behaves like a
      switch, without the catch described at the bottom of this page.
    </p>

    <h2 class="title is-4">What a mode carries</h2>
    <ul>
      <li><strong>Name</strong> — how the flow and the game refer to it.</li>
      <li><strong>Kind</strong> — a list of choices or an on / off switch, as above.</li>
      <li><strong>Values</strong> — for a list of choices, comma separated, in the order it steps through them.</li>
      <li><strong>Starts at</strong> — where it stands when the file loads.</li>
      <li>
        <strong>Shortcut</strong> — a key that moves it to the next choice in
        game. Click the box and press the key you want, such as
        <strong>Ctrl+F9</strong>. Two modes cannot share one, and the editor
        says so before you save.
      </li>
      <li><strong>Description</strong> — what it is for, carried into the generated file.</li>
      <li>
        <strong>Gear per value</strong> — a gear set for each value the mode
        takes, so the framework can dress a mode without the flow spelling it
        out. Change a mode's values and gear for a value that no longer exists
        goes with it.
      </li>
    </ul>
    <p>
      Each mode in the list also shows its in-game command, which does the
      same as its shortcut: <code>//gs c toggle NAME</code> for SnugSwap, and
      for Mote-Include <code>//gs c toggle NAME</code> on an on/off mode or
      <code>//gs c cycle NAME</code> on a mode with a list of values. It also shows
      how many blocks use it (<em>used by 3 blocks</em>). Renaming a mode updates
      those blocks for you, and deleting one that is still in use asks first.
    </p>

    <h2 class="title is-4">Reading a mode in the flow</h2>
    <p>Two blocks read modes, and which you want depends on what you are writing:</p>
    <ul>
      <li>
        <strong>depending on mode</strong> — a branch per value, when the gear
        is different for each. Pick the mode and a branch for each of its
        choices is laid out for you.
      </li>
      <li>
        <strong>mode is</strong> — a condition, when a mode is one of several
        things that have to be true. You pick the mode and the choice from
        lists. It goes in an <em>only when</em>, an
        option, or an <em>all of</em> alongside other conditions.
      </li>
    </ul>

    <h2 class="title is-4">One thing to know about on / off switches</h2>
    <p>
      SnugSwap reads an on / off switch that starts at <code>false</code> as though
      no starting value were given, and brings it up true. The generated file
      says so in a comment where that applies, so a mode that comes up the other
      way round in game is explained in the file rather than a mystery, and the
      editor warns you when you pick it. If a mode has to start off, turn it
      around — name it for the state it is off in — or use a list of choices
      such as <code>off, on</code>.
    </p>
  </DocsPage>
</template>
