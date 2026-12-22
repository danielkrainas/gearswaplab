<template>
  <DocsPage
    title="Recipes and catalogs"
    lead="Pieces of flow to reuse, and lists of them to share."
  >
    <p>
      Most GearSwap files solve the same handful of problems: a mode for idle and DT, a weapon
      skill set that leans on a moonshade when TP is low, Sublimation's own resting gear. A
      <strong>recipe</strong> is one of those solutions in a file of its own, ready to drop into
      any project. A <strong>catalog</strong> is someone's list of recipes and whole project
      templates, so you can pick from what they've shared.
    </p>

    <h2 class="title is-4">Saving a recipe</h2>
    <p>
      In the editor, right-click a block and choose <strong>Save as recipe…</strong>. What gets saved
      depends on the block:
    </p>
    <ul>
      <li>
        An <strong>event</strong>, or Lua stacked on one, saves that whole stack. A Lua
        placement block saves itself.
      </li>
      <li>
        A <strong>gear</strong> block saves that block, everything plugged into it, and everything
        stacked below it: a fragment to plug into someone else's socket.
      </li>
      <li>Right-clicking the empty canvas offers to save the whole flow.</li>
    </ul>
    <p>
      A recipe brings along the gear sets and modes its blocks use, along with any sets those use
      in turn and any sets the modes switch to. The dialog lists them; untick the box to save the
      blocks alone. What's saved is what's on the canvas, saved or not.
    </p>
    <p>
      <strong>Save to My recipes</strong> keeps it in <strong>My recipes</strong>, a catalog of your
      own that the Lab keeps in its data folder (a <code>my-recipes</code> folder, with a
      <code>catalog.json</code> beside the recipe files). It is added for you, listed first under
      <strong>Recipes</strong>, and tagged <em>Recipes you saved</em> in Settings. To share a recipe
      with someone, choose <strong>Save it to a file instead…</strong> and send them the file.
    </p>

    <h2 class="title is-4">Adding one</h2>
    <p>
      <strong>Recipes</strong> above the canvas lists the recipes in your catalogs, with My recipes
      first and recipes for the project's job ahead of the rest, and can open a recipe file directly. Pick one to see what it
      will do before anything changes:
    </p>
    <ul>
      <li>Its blocks go below everything already on the canvas, laid out as the author had them.</li>
      <li>Gear sets and modes you don't have are added.</li>
      <li>
        Gear sets and modes you <em>do</em> have, by the same name, stay as they are. The recipe
        uses yours: it's a formula, and the gear in your <code>idle</code> set is your own.
      </li>
      <li>
        A gear fragment can go on the canvas for you to plug into a socket, or become a gear set of
        its own.
      </li>
    </ul>
    <p>
      If the recipe has an event you already have, with the same phase and the same names in its
      box, the picker warns you: only one of each takes effect in game. You can
      <strong>Replace mine with the recipe's</strong>, which is the default, or
      <strong>Keep mine, and add the recipe's beside it</strong> to compare the two; the recipe's
      does nothing until you remove one of them.
    </p>
    <p>
      Adding a recipe is an edit like any other: save to keep it, or leave without saving to
      forget it.
    </p>

    <h2 class="title is-4">Catalogs</h2>
    <p>
      Add a catalog in <NuxtLink to="/settings#catalogs">Settings</NuxtLink>, by its web address or
      from a file on this computer. The Lab keeps a copy, so it can be browsed offline;
      <strong>Refresh</strong> fetches it again. Its recipes appear under <strong>Recipes</strong>,
      and its project templates under <strong>From a template</strong> on the Projects page. A
      template becomes a new project of your own, with nothing linking it back to the catalog.
    </p>
    <p>
      The app comes with one already: the <strong>starter catalog</strong>, with a project for
      every job and recipes for the patterns they share. Every gear set in it is empty, ready for
      your gear. Its entries are fetched from the Lab's repository on GitHub when you use them. If
      you remove it, Settings offers to add it back.
    </p>

    <h2 class="title is-4">Writing a catalog</h2>
    <p>
      A catalog is one JSON file. Each entry is a recipe (a file saved with Save as recipe) or a
      project (a file saved with Export project), and says where its file is:
    </p>
    <pre v-pre><code>{
  "format": "gearswaplab.catalog",
  "format_version": 1,
  "name": "Snug's kitchen",
  "description": "Recipes from my own files.",
  "author": "Snug",
  "homepage": "https://example.com/snug",
  "items": [
    {
      "kind": "recipe",
      "name": "Sublimation",
      "description": "Resting gear while Sublimation charges.",
      "job": "SCH",
      "tags": ["idle"],
      "url": "recipes/sublimation.recipe.json"
    },
    {
      "kind": "project",
      "name": "WHM starter",
      "url": "https://example.com/snug/whm-starter.gsl.json"
    }
  ]
}</code></pre>
    <p>
      <code>name</code>, <code>kind</code> and <code>url</code> are required; the rest is optional.
      A <code>url</code> can be:
    </p>
    <ul>
      <li>a web address, starting with <code>https://</code> or <code>http://</code>;</li>
      <li>
        a path relative to the catalog, such as <code>recipes/cure.recipe.json</code> or
        <code>../shared/idle.recipe.json</code>, which works for a catalog on the web and for one on
        disk;
      </li>
      <li>
        a path on this computer, such as <code>/home/me/lab/whm.gsl.json</code>,
        <code>~/lab/whm.gsl.json</code> or a <code>file://</code> address. Only a catalog that is
        itself a file on this computer can use these.
      </li>
    </ul>
    <p>
      A catalog from the web can only point at the web, so nobody's catalog can reach into files
      on your computer. Entries this version of the Lab can't read are skipped, and Settings says
      how many.
    </p>
  </DocsPage>
</template>
