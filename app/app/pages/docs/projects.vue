<template>
  <DocsPage
    title="Projects"
    lead="A project is one job's GearSwap file, with everything that goes into it."
  >
    <p>
      Everything you build lives in a project: its flow, its gear sets, and its
      modes. A project generates exactly one Lua file, so if you play three jobs
      you have three projects.
    </p>

    <h2 class="title is-4">Starting one</h2>
    <p>
      A new project asks for a name and a framework target — the library and
      version the file is generated against — and optionally a job and a
      description. The job names the exported file (<code>WHM.lua</code>,
      which GearSwap loads by itself), so it is worth setting. None of it is
      fixed: all of it is editable afterwards on the editor's File info tab.
    </p>

    <h2 class="title is-4">The File info tab</h2>
    <p>The editor's last tab is about the project itself rather than its contents.</p>
    <ul>
      <li><strong>Name</strong> — what the project is called in the Lab.</li>
      <li><strong>Description</strong> — a line about what this build is for. It is written into the generated file as a comment.</li>
      <li>
        <strong>Tags</strong> — free-form words, separated by commas, for
        finding things: <code>endgame</code>, <code>cure</code>,
        <code>low buffer</code>. The project list can filter by them.
      </li>
      <li><strong>Job</strong> — a label for the list, and what the exported file is named after (<code>WHM.lua</code>).</li>
      <li><strong>File name</strong> — the name to export as, when <code>JOB.lua</code> isn't the one you want (<code>Snugglez_WHM.lua</code>).</li>
    </ul>

    <h2 class="title is-4">Where projects live</h2>
    <p>
      Projects are stored on this computer, in the Lab's own data folder — the
      Settings page says where. Nothing is uploaded anywhere. To move a project
      to another machine, or hand it to a friend, use <strong>Export
      project</strong> on its page: that writes one <code>.gsl.json</code> file
      holding the flow, the gear sets and the modes, and <strong>Import</strong>
      on the Projects page reads one back in as a new project.
    </p>

    <h2 class="title is-4">Versions</h2>
    <p>
      Every save bumps the project's version by one, straight away. The notice
      that says <em>Saved WHM Endgame as version 3</em> offers <strong>Add a note</strong>,
      for saying why. The note is not a commit message you have to write — skip
      it and the version is still recorded — but it is what the history shows later,
      and it is the difference between a list of numbers and a record of what
      you changed and when. The current version is written into the generated
      file as a comment, so a file you find on your disk can be traced back to
      the project state that produced it.
    </p>

    <h2 class="title is-4">Duplicating</h2>
    <p>
      <strong>Duplicate</strong> takes a deep copy of a project — its flow, its
      gear sets, its modes — as a new project. The copy is independent: editing
      it does nothing to the original, and the original changing does nothing to
      the copy. It is the way to try a different approach to a job without
      losing the one that works.
    </p>

    <h2 class="title is-4">Finding them again</h2>
    <p>
      The Projects page lists everything, most recently updated first. The
      search box matches names, jobs, descriptions and tags, and clicking a tag
      anywhere narrows the list to projects wearing it. The sidebar keeps the
      few you touched last one click away.
    </p>
  </DocsPage>
</template>
