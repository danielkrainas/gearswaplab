<template>
  <DocsPage
    title="The flow"
    lead="The canvas where a file is laid out: what you are dressing for, and what you wear for it."
  >
    <p>
      The Flow tab is the project's shape. Blocks are dragged in from the tray
      on the left, and everything on the canvas hangs off an
      <strong>event</strong> — the moment in the game you are dressing for.
      Events are in the tray's <strong>When (events)</strong> category.
    </p>
    <p>
      A block left loose on the canvas, not attached to an event, is kept with
      the project when you save, but it does nothing in the file. A banner over
      the canvas tells you when there are any, and its
      <strong>Show me</strong> button takes you to them. That makes the canvas a
      fine place to park something you are not ready to use yet.
    </p>

    <h2 class="title is-4">Events</h2>
    <p>
      An event is a phase and, for most phases, the things it applies to.
      Midcast on its own means every spell you cast; midcast for
      <code>Cure, Cure II, Cure III</code> means those three. The box for those
      names only appears on phases that take them, introduced by
      <em>for</em>, <em>when status is</em> or <em>named</em>; idle and engaged
      have none. Hover over an event to read what its phase is for.
    </p>

    <table class="table is-fullwidth is-narrow">
      <thead>
        <tr><th>Phase</th><th>Its box</th><th>What it dresses</th></tr>
      </thead>
      <tbody>
        <tr><td>Idle</td><td>—</td><td>Standing around, not fighting.</td></tr>
        <tr><td>Engaged</td><td>—</td><td>Fighting.</td></tr>
        <tr><td>Status</td><td><em>when status is</em> a status</td><td>A specific player status, such as Resting.</td></tr>
        <tr><td>Fast Cast</td><td><em>for</em> spells or abilities</td><td>The precast gear that shortens casting, for magic spells: white, black, blue magic and the like. Ninjutsu, songs and geomancy skip it, so their casting gear goes in a Precast event.</td></tr>
        <tr><td>Precast</td><td><em>for</em> spells or abilities</td><td>Before the action goes off.</td></tr>
        <tr><td>Midcast</td><td><em>for</em> spells or abilities</td><td>While it is going off — potency, duration, enmity.</td></tr>
        <tr><td>Pre-Midcast</td><td><em>for</em> spells or abilities</td><td>Between the two, for the sets that have to land first.</td></tr>
        <tr><td>Weapon Skill</td><td><em>for</em> weapon skills</td><td>A weapon skill, or several.</td></tr>
        <tr><td>Weapon Set</td><td><em>named</em> a set name</td><td>A named weapon set you switch to.</td></tr>
        <tr><td>Util</td><td><em>named</em> a name</td><td>Utility sets such as <code>warp</code>, <code>nexus</code>, <code>speed</code>.</td></tr>
      </tbody>
    </table>

    <p>
      Leave the box empty and the event applies to every action of that phase,
      which is what a default set is. Fill it in and it applies to what you
      named. Several names go in one box separated by commas.
    </p>

    <h2 class="title is-4">What you can name</h2>
    <p>
      The names in an event's box, and in a <em>key matched</em> condition, are
      not only spell names. When you act, SnugSwap tries these in order and
      wears the first one you have an event for:
    </p>
    <table class="table is-fullwidth is-narrow">
      <thead>
        <tr><th>Kind</th><th>For example</th><th>Covers</th></tr>
      </thead>
      <tbody>
        <tr><td>Spell name</td><td><code>Cure IV</code></td><td>That one spell.</td></tr>
        <tr><td>Family</td><td><code>AllCure</code>, <code>AllKaton</code></td><td>Every tier of it: <code>AllCure</code> is Cure through Cure VI.</td></tr>
        <tr><td>Type</td><td><code>WhiteMagic</code>, <code>BardSong</code></td><td>Every action of that type.</td></tr>
        <tr><td>Skill</td><td><code>Healing Magic</code>, <code>Blue Magic</code></td><td>Every spell of that skill.</td></tr>
      </tbody>
    </table>
    <p>
      Only one of them wins. If you have midcast for <code>Cure IV</code> and
      midcast for <code>Healing Magic</code>, casting Cure IV wears the first and
      not both. To layer them instead, put the broad name on the event and add
      the narrower gear under an <em>only when</em> with a
      <em>key matched</em> <code>AllCure</code> condition.
    </p>

    <h2 class="title is-4">Stacking is layering</h2>
    <p>
      Blocks stacked under one another are worn together, later ones winning
      the slots they name. That is the whole rule, and it is why there is no
      "combine" block to reach for: two sets stacked <em>are</em> the combine.
      A base set with a small block under it holding one waist piece wears the
      base set with that waist.
    </p>

    <h2 class="title is-4">Lua of your own</h2>
    <p>
      Anything the Lab has no word for can be written by hand and dropped into
      the file: the tray's <strong>Lua</strong> category holds a block for code
      and a block that says which end of the file it belongs at, and a code
      block also clips onto an event above or below it. See
      <NuxtLink to="/docs/blocks">Blocks</NuxtLink>.
    </p>

    <h2 class="title is-4">Warnings on blocks</h2>
    <p>
      A block that names a gear set, mode or choice the project does not have
      shows a warning sign. Hover over it to read what is wrong, often with a
      "did you mean" for a near miss. The Flow and Gear sets tabs show an amber
      count of these. They are there to help you; they do not stop you saving.
    </p>
    <p>
      Renaming a gear set or mode updates the blocks that use it for you.
      Deleting one that blocks still use asks first.
    </p>

    <h2 class="title is-4">The right-click menu</h2>
    <p>
      Right-click a block for <strong>Duplicate</strong>,
      <strong>Add a note</strong>, <strong>Fold up</strong> /
      <strong>Unfold</strong> and <strong>Delete</strong>; right-click the empty
      canvas for <strong>Tidy up</strong>. A block's note also shows when you
      hover over the block.
    </p>

    <h2 class="title is-4">The Lua beside it</h2>
    <p>
      <strong>Show Lua</strong> opens the generated file next to the canvas and
      keeps it current as you build — generation happens in your browser, so it
      costs a keystroke rather than a round trip. Drag the pane's edge to resize
      it; the width you leave it at is remembered for next time.
    </p>

    <h2 class="title is-4">Saving</h2>
    <p>
      <strong>Save</strong>, or <strong>Ctrl+S</strong>, writes the canvas
      back to the project straight away as its next version. A notice says
      <em>Saved WHM Endgame as version 3</em> and offers <strong>Add a note</strong>, if you
      want to say what changed for the history. An
      <em>Unsaved changes</em> tag sits beside the button whenever the canvas
      and the saved project have drifted apart, so you can tell at a glance
      which one you are looking at. Leave with unsaved changes and the editor
      offers <strong>Save and leave</strong> as well as leaving without saving.
    </p>
  </DocsPage>
</template>
