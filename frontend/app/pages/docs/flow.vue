<template>
  <DocsPage
    title="The flow"
    lead="The canvas where a file is laid out: what you are dressing for, and what you wear for it."
  >
    <p>
      The Flow tab is the project's shape. Blocks are dragged in from the tray
      on the left, and everything on the canvas hangs off a
      <strong>registration</strong> — the moment in the game you are dressing
      for. A block that is not under a registration is not part of the file, and
      the editor says so under the canvas rather than quietly dropping it.
    </p>

    <h2 class="title is-4">Registrations</h2>
    <p>
      A registration is a phase and, for most phases, the things it applies to.
      Midcast on its own means every spell you cast; midcast on
      <code>Cure, Cure II, Cure III</code> means those three.
    </p>

    <table class="table is-fullwidth is-narrow">
      <thead>
        <tr><th>Phase</th><th>Applies to</th><th>What it dresses</th></tr>
      </thead>
      <tbody>
        <tr><td>Idle</td><td>—</td><td>Standing around, not fighting.</td></tr>
        <tr><td>Engaged</td><td>—</td><td>Fighting.</td></tr>
        <tr><td>Status</td><td>A status</td><td>A specific player status, such as Resting.</td></tr>
        <tr><td>Fast Cast</td><td>Spells or abilities</td><td>The precast gear that shortens casting.</td></tr>
        <tr><td>Precast</td><td>Spells or abilities</td><td>Before the action goes off.</td></tr>
        <tr><td>Midcast</td><td>Spells or abilities</td><td>While it is going off — potency, duration, enmity.</td></tr>
        <tr><td>Pre-Midcast</td><td>Spells or abilities</td><td>Between the two, for the sets that have to land first.</td></tr>
        <tr><td>Weapon Skill</td><td>Weapon skills</td><td>A weapon skill, or several.</td></tr>
        <tr><td>Weapon Set</td><td>A set name</td><td>A named weapon set you switch to.</td></tr>
        <tr><td>Util</td><td>A name</td><td>Utility sets such as <code>warp</code>, <code>nexus</code>, <code>speed</code>.</td></tr>
      </tbody>
    </table>

    <p>
      Leave a phase's list empty and it applies to everything of that kind,
      which is what a default set is. Fill it in and it applies to what you
      named.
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
      block also clips onto a registration above or below it. See
      <NuxtLink to="/docs/blocks">Blocks</NuxtLink>.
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
      <strong>Save flow</strong> writes the canvas back to the project, which
      bumps its version and asks for an optional note about what changed. An
      <em>Unsaved changes</em> tag sits beside the button whenever the canvas
      and the saved project have drifted apart, so you can tell at a glance
      which one you are looking at.
    </p>
  </DocsPage>
</template>
