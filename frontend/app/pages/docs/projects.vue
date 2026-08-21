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
      version the file is generated against — and optionally a job, a
      description, and whether it starts private or public. The job is a label
      rather than something the generator reads, so it is optional, but a
      project without one is harder to find later. None of it is fixed: all of
      it is editable afterwards on the General tab.
    </p>

    <h2 class="title is-4">The General tab</h2>
    <p>The editor's first tab is the project itself rather than its contents.</p>
    <ul>
      <li><strong>Name</strong> — also where the exported file name comes from.</li>
      <li><strong>Description</strong> — a line about what this build is for. It is written into the generated file as a comment.</li>
      <li>
        <strong>Tags</strong> — free-form words, separated by commas, for
        finding things: <code>endgame</code>, <code>cure</code>,
        <code>low buffer</code>. Anyone browsing can filter by them.
      </li>
      <li><strong>Job</strong> and <strong>Visibility</strong> — see below.</li>
    </ul>

    <h2 class="title is-4">Private and public</h2>
    <p>
      A project is private unless you make it public. A public one can be
      read, starred, and forked by anyone with an account; a private one is
      yours alone. Nothing is published by accident — visibility is a field you
      set, and it starts private.
    </p>
    <p>
      These documentation pages are the part of the site that needs no account.
      Browsing and reading projects does need one, even for public projects.
    </p>

    <h2 class="title is-4">Versions</h2>
    <p>
      Every save bumps the project's version by one and asks, optionally, why.
      The reason is not a commit message you have to write — leave it blank and
      the version is still recorded — but it is what the history shows later,
      and it is the difference between a list of numbers and a record of what
      you changed and when. The current version is written into the generated
      file as a comment, so a file you find on your disk can be traced back to
      the project state that produced it.
    </p>

    <h2 class="title is-4">Stars and forks</h2>
    <p>
      Starring is a bookmark: your starred projects have their own listing.
      Forking takes a deep copy of a public project — its flow, its gear sets,
      its modes — into your account as a new private project. The copy is
      yours: editing it does nothing to the original, and the original changing
      does nothing to yours.
    </p>
    <p>
      A fork records where it came from and at which version, shown as
      <code>user/project@version</code>. Forking your own project is how you
      duplicate one, which is why the button says <em>Duplicate</em> on
      something you already own.
    </p>

    <h2 class="title is-4">Browsing</h2>
    <p>The project listing has four views, and a tag filter that applies to any of them:</p>
    <ul>
      <li><strong>Popular</strong> — public projects, most starred first.</li>
      <li><strong>Everything visible</strong> — public projects and your own, most recently updated first.</li>
      <li><strong>Mine</strong> — yours, public and private.</li>
      <li><strong>Public</strong> — only what is published.</li>
    </ul>
  </DocsPage>
</template>
