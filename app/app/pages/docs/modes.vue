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
        <strong>Boolean</strong> — flipped between true and false.
      </li>
      <li>
        <strong>Cycle</strong> — steps through values of its own, in the order
        you list them.
      </li>
    </ul>

    <h2 class="title is-4">What a mode carries</h2>
    <ul>
      <li><strong>Name</strong> — how the flow and the game refer to it.</li>
      <li><strong>Kind</strong> — boolean or cycle, as above.</li>
      <li><strong>Values</strong> — for a cycle, comma separated, in the order it steps through them.</li>
      <li><strong>Starts at</strong> — where it stands when the file loads.</li>
      <li><strong>Shortcut</strong> — a single key that cycles it in game. Two modes cannot share one, and the editor says so before you save.</li>
      <li><strong>Description</strong> — what it is for, carried into the generated file.</li>
      <li>
        <strong>Gear per value</strong> — a gear set for each value the mode
        takes, so the framework can dress a mode without the flow spelling it
        out. Change a mode's values and gear for a value that no longer exists
        goes with it.
      </li>
    </ul>

    <h2 class="title is-4">Reading a mode in the flow</h2>
    <p>Two blocks read modes, and which you want depends on what you are writing:</p>
    <ul>
      <li>
        <strong>switch on mode</strong> — a branch per value, when the gear is
        different for each.
      </li>
      <li>
        <strong>mode is</strong> — a condition, when a mode is one of several
        things that have to be true. It goes in an <em>only when</em>, an
        option, or an <em>all of</em> alongside other conditions.
      </li>
    </ul>

    <h2 class="title is-4">One thing to know about booleans</h2>
    <p>
      SnugSwap reads a boolean mode that starts at <code>false</code> as though
      no starting value were given, and brings it up true. The generated file
      says so in a comment where that applies, so a mode that comes up the other
      way round in game is explained in the file rather than a mystery. If a
      mode has to start off, turn it around — name it for the state it is off
      in.
    </p>
  </DocsPage>
</template>
