# The web UI — how it is built

The SPA in `web/` is Svelte 5 + TypeScript, built by Vite and embedded in the
Go binary. This is how its styles, translations, motion and accessibility
work, and the rules a change to it follows.

## Layout

- `App.svelte`: the sidebar (`lib/Sidebar.svelte`) and the route's page.
  The sidebar is a drawer below 860 px.
- `lib/Gallery.svelte`: a tab's top or a folder. Folders come first
  (`lib/gallery/ItemTile.svelte`, compact blocks on the same columns as the
  pages), then pages as pictures; favorites first within each. The list
  layout (`lib/gallery/ItemRow.svelte`) opens folders in place.
- `lib/PageViewer.svelte`: one row of header (back, title, star, version,
  Share, ⋯), the page in its sandboxed frame (`lib/PageFrame.svelte`), and
  the history or Backend panel beside it.
- `lib/library.svelte.ts`: what these share: the layout, a counter that
  makes lists read again after a change, and the actions on items (star,
  move, archive, rename, copy link), which answer at once and offer Undo.
- `lib/ui/`: the pieces everything uses: `Icon`, `Menu` (a menu that opens
  from a button), `Dialog`, `Thumb` (a page's picture or its cover),
  `ShareSummary` (who else sees an item), `PageBar`, and the toasts.

## Styles

No CSS framework. `src/app.css` holds:

- **Tokens** on `:root`: colours (`--bg`, `--raise`, `--line`, `--tx`,
  `--mu`, `--ac`…), type sizes (`--fs`, `--fs-sm`, `--fs-xs`…), radii and
  timings. The dark values are the default; the light ones apply when the
  system asks for it, or when the user picks it (`html[data-theme]`, set by
  `lib/theme.svelte.ts` before the app renders). Below 860 px the type and
  hit sizes grow.
- **A few shared classes**: `.btn` (`.primary`, `.danger`, `.quiet`,
  `.small`), `.icon-btn`, `.input`, `.select`, `.textarea`, `.field`,
  `.badge`, `.notice`, `.tabs`, `.check`, `.muted`, `.dim`, `.mono`,
  `.truncate`, `.sr-only`.

Everything else is in each component's `<style>`, which Svelte scopes to it.

Colours meet WCAG 2.2 AA in both themes: body and secondary text at least
4.5:1 against their backgrounds, controls' borders and the focus ring at
least 3:1. Use the tokens; a new colour needs the same check.

### Right to left

Every rule uses **logical properties**: `margin-inline-start`,
`padding-block`, `inset-inline-end`, `border-inline-start`, `inline-size`,
`text-align: start`… `npm run lint:css` (Stylelint) refuses `left`, `right`,
`width`, `height` and their kin, so a layout can't silently break right to
left. What can't be logical says so:

- An icon that points somewhere (back, chevrons, external) is mirrored by
  `.flip-rtl` (`lib/ui/Icon.svelte` sets it for those names).
- A transform that moves sideways (`translateX`) has a
  `:global([dir="rtl"])` twin with the opposite sign.
- Arrow keys that open and close (the list's folders) swap.
- Text people wrote (names of pages and folders) is in an element with
  `dir="auto"`, so a Hebrew title in an English UI (or the other way round)
  keeps its own direction.

To see the app right to left without a translation, open it with
`?locale=ar-XB` (English laid out right to left), or `?locale=en-XA`
(accented and a third longer, to find text that doesn't fit or isn't
translated). Both are offered in Settings in development, or after
`localStorage.setItem("specola:pseudo", "1")`.

## Translations

`src/locales/en.json` is the source: one key per message, as ICU
MessageFormat (`"{n, plural, one {# page} other {# pages}}"`, `"Share
“{name}”"`). `lib/i18n.svelte.ts`:

- `t(key, values)`: the message in the current language. Keys are typed
  from `en.json`, so a key that doesn't exist doesn't compile. It is
  reactive: a template that calls it renders again when the language
  changes.
- `fmtDate`, `fmtDateTime`, `fmtRelative` ("2 hours ago"), `fmtList`
  ("Giulia, Luca and Marco"), `fmtNumber`, `fmtBytes`: Intl, in the app's
  language rather than the browser's.
- The language is the one chosen in Settings (kept per browser), else the
  browser's, else English; `html[lang]` and `html[dir]` follow it.
- Other built-in languages load when chosen. An instance adds its own
  through `SPECOLA_LOCALES_DIR` (see the README, "Languages"): the server
  lists them at `/locales/index.json` and serves each at
  `/locales/{lang}.json`; they are merged over the built-in messages.

Rules:

- **Whole sentences**, with placeholders: never build one from pieces, since
  other languages order words differently. Plurals with `plural`, never
  with `n === 1 ? … : …`.
- A new message goes in `en.json` and in every other built-in file.
  `npm run check` runs `scripts/check-i18n.mjs`, which fails on a missing or
  extra key, a message that doesn't parse, or a translation with a
  placeholder English doesn't have; it warns about keys the code no longer
  names.
- What agents read (MCP tool descriptions, instructions) stays English.
- Errors the server gives as codes (`X-Specola-Error`) are translated here;
  a message the server wrote is shown as it is.

## Motion

Short and purposeful: 0.14 s for hovers, 0.2–0.3 s for menus, dialogs and
panels, springs for what answers a click (the star, switches, the focus
pill). Navigating between places cross-fades with View Transitions where
the browser has them (`lib/router.svelte.ts`). Everything respects
`prefers-reduced-motion`.

## Accessibility and keyboard

- Every control is reachable with the keyboard and shows a focus ring.
- Menus are `role="menu"`, with arrows, Home/End and Escape; dialogs keep
  focus inside and give it back when they close.
- The gallery's list is a `treegrid`; the grid's tiles are links.
- Toasts are announced (`role="status"`).
- Hover-only controls are always shown on touch screens.

| Key | Where | Does |
| --- | --- | --- |
| `⌘K` / `Ctrl+K`, `/` | anywhere | search and commands |
| `G`, `L` | gallery | grid, list |
| arrows | gallery | move between items; in the list, `→`/`←` open and close a folder |
| `Enter` | gallery | open |
| `Space` | gallery | preview a page beside the gallery (arrows: the others) |
| `S` | gallery, viewer | star |
| `R`, `M` | gallery | rename, move |
| `H` | viewer | versions |
| `F` | viewer | focus: the header steps aside |
| `Esc` | viewer | back (or out of focus, or the panel closes) |

Shortcuts are matched by the key's position as well as its letter, so they
work with keyboards that type other alphabets.

## Thumbnails

See the README, "Thumbnails". In the UI: `lib/thumbnail.ts` asks the page
for its picture (after the page has had the answer to its hello, so no
other message can be mistaken for it) and uploads it; `lib/ui/Thumb.svelte`
shows it, or a cover (the name's first letter on a colour picked from the
page's id) until there is one, or a shimmer while one is on its way.
