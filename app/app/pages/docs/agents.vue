<template>
  <DocsPage
    title="Your own agent"
    lead="Let an AI agent you already use read your projects and help build them."
  >
    <p>
      Gearswap Lab can run an <strong>MCP server</strong> — the Model Context
      Protocol that Claude Desktop, Claude Code and many other AI tools speak.
      Connect one and you can ask it things like <em>“why does my idle set
      ignore the DT mode?”</em>, <em>“add a Cure set with these pieces”</em>,
      or <em>“export my WHM file to GearSwap”</em>, and it works on the same
      projects you see here. It's your agent and your account; the Lab only
      gives it a way in.
    </p>

    <h2 class="title is-4">Turning it on</h2>
    <p>
      Open <NuxtLink to="/settings">Settings</NuxtLink> and switch on
      <strong>Let your own agent connect</strong>. The section then shows how
      to connect Claude Desktop, Claude Code or any other client, with a button
      to copy what each needs. The app has to be open while the agent works.
    </p>
    <p>
      The server only listens on this computer (<code>127.0.0.1</code>), turns
      away requests from web pages, and needs an access token that lives in
      the app. <strong>New token</strong> replaces it if it ever ends up
      somewhere it shouldn't.
    </p>

    <h2 class="title is-4">What an agent can do</h2>
    <ul>
      <li>List your projects and read any of them: flow, gear sets, modes.</li>
      <li>See the Lua a project generates, and the version history.</li>
      <li>
        With <strong>Allow changes</strong> on: create projects, add or change
        gear sets, rewrite the flow or the modes, restore an earlier version,
        duplicate a project, and export the Lua into your GearSwap folder.
      </li>
    </ul>
    <p>
      Switch <strong>Allow changes</strong> off and agents can still read and
      explain, but change nothing.
    </p>

    <h2 class="title is-4">Keeping track of it</h2>
    <p>
      Every change an agent makes is an ordinary save: a new version, with a
      note in the project's history saying what changed and which agent did it.
      A notice appears in the corner as it happens, and the
      <strong>Recent activity</strong> list in Settings shows every call.
    </p>
    <p>
      Every version saved since agents arrived keeps a copy of the whole
      project, so <strong>Restore</strong> in a project's history puts it back
      exactly as it was. A restore is saved as a new version too, so it can be
      undone the same way.
    </p>
    <p>
      If you have the project open with unsaved changes when an agent saves
      it, the editor says so and lets you choose: keep yours on screen, or
      load the agent's version. Nothing you typed is thrown away without
      asking.
    </p>
  </DocsPage>
</template>
