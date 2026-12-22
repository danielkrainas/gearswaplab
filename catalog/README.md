# Starter catalog

A Gearswap Lab catalog with a starting project for every job, and recipes for
the patterns those projects share. The app's Docs → Recipes and catalogs page
describes the format.

The projects follow SnugSwap's own job templates: the same modes, the same
conditions, and the same sets in the same places. Every gear set is empty.
Start a project from one, fill in your gear on the Gear sets tab, and export.

## Adding it to the Lab

The app comes with this catalog: it is added the first time the app runs,
from the copy built into it (`include_str!` in `app/src-tauri/src/library.rs`),
under its GitHub address. Refreshing it fetches the latest from `main`, and its
entries are fetched from there when used. If it was removed, Settings →
Catalogs offers to add it back.

To add it by hand, in Settings → Catalogs add either:

- the web address of `catalog.json` on GitHub:
  `https://raw.githubusercontent.com/danielkrainas/gearswaplab/main/catalog/catalog.json`
- or, from a clone of this repository, the path to `catalog/catalog.json`.

Then **From a template** on the Projects page lists the job projects, and
**Recipes** in the editor lists the recipes.

## What's here

| Path | What it is |
| --- | --- |
| `catalog.json` | The catalog: every entry below, by relative path. |
| `projects/<job>.gsl.json` | One project per job, as a project export file. |
| `recipes/*.recipe.json` | Pieces of flow to drop into any project: magic burst that turns itself off, an obi for every element, idle refresh, playstyle modes, utility sets, enhancing on self and others, cures with an obi, spell interruption, enmity, ranged shots, pet-aware idle, and a Treasure Hunter weapon set. |
| `build.py` | Writes all of the above. |

## Changing it

Edit `build.py` and run it; don't edit the JSON by hand:

```sh
python3 catalog/build.py
```

Ids come from each file's name, so building again rewrites the same files and
a change shows up as a small diff. `cargo test` in `app/src-tauri` opens the
catalog the way the app does and imports every project and recipe in it.
