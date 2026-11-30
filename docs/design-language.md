# gowsay design language

Version 0.1.0 · 2026-12-01

## Overview

`gowsay.1mb.dev` is one page: a live ASCII cow that says what you type. The page is a **terminal field**, not a form — the artifact is on screen before anyone types, the cow re-renders in place, there is no submit. It is not an API demo, a catalog, a landing page, or a Slack install page.

The feeling: the tool's own terminal, at reading size. Monochrome, flat, quiet; the ASCII is the only figure and the only thing that moves.

**Users.** A developer who knows cowsay, or someone handed a cow in a chat, PR, or README. They arrive with one line of text and one job: make the cow say it, and take it somewhere. Desktop first-class, phone supported at 400 px.

## Principles (priority order)

1. **The artifact sets the size.** The bubble and cow are one `<pre>`; its widest line sets the type size. No UI text is larger than the art — with one exception, at 400 px, where the entry's 16 px is the iOS zoom floor and a 44-cell line cannot reach it. This is why the page can never become a form with a picture attached.
2. **One grid, one column, one left margin.** All type is the system mono; everything starts on the same left edge; hierarchy is size, brightness, and inversion — never a second family, weight spray, or color.
3. **No hue.** Two neutral grounds, brightness steps, inverse video for state. cowsay emits no color; the cow is a Holstein; every canonical sighting (terminal, man page, README fence, Slack fence) is monochrome. A hue would be imported, not inherited.
4. **Rules, not boxes.** 1 px rules at ≥3:1; no radius, shadow, gradient, card, glass, or blur. The ASCII draws its own borders.
5. **Controls are words; the herd is the page's own.** Affordances are text labels on one grammar line. The cow and mood lists are an inline listbox in the same material — inverse active row, a `*` on the applied value, a filter on a prompt line — not a native widget wearing the page's font. A pick applies and leaves the list open: the `*` is the applied value, the inverse row is where the next pick lands, and they diverge only while the arrows move.
6. **Honest by construction.** State lives in the URL only; theme comes from the OS; the Slack block states what the integration requires; no placeholder strings, no invented capabilities.

## Color tokens

Every value is neutral (r = g = b). No tint, no accent hue. Values are the CSS source of truth; the ratios below are measured (WCAG 2.x sRGB, 2026-11-30).

| Token | Dark | Light | Job |
|---|---|---|---|
| `--bg` | `#0a0a0a` | `#fafafa` | the field |
| `--ink` | `#e8e8e8` | `#141414` | artifact, values, actions |
| `--dim` | `#a3a3a3` | `#575757` | guidance and metadata |
| `--line` | `#666666` | `#8a8a8a` | rules and functional edges |
| `--surface` | `#161616` | `#ffffff` | the herd listbox |
| `--accent-bg` | `var(--ink)` | `var(--ink)` | inverse block (state) |
| `--accent-fg` | `var(--bg)` | `var(--bg)` | text on the inverse block |

| Pair | Dark | Light | Requirement |
|---|---|---|---|
| ink / bg | 16.16:1 | 17.65:1 | 4.5 text |
| dim / bg | 7.85:1 | 6.92:1 | 4.5 text |
| line / bg | 3.45:1 | 3.31:1 | 3.0 UI edge |
| inverse (bg on ink) | 16.16:1 | 17.65:1 | 4.5 text |
| ink / surface | 14.77:1 | 18.42:1 | 4.5 text |
| dim / surface | 7.17:1 | 7.23:1 | 4.5 text |
| line / surface | 3.15:1 | 3.45:1 | 3.0 edge |

Rules of use: **dim** is guidance; **ink** is artifact, value, action; **inverse** is state. Nothing else changes color. No `opacity` on text (a 75 %-opacity footer measured 2.78:1). `::selection` uses the inverse pair, so the browser's default blue never appears.

```css
:root {
  color-scheme: dark;
  --bg:#0a0a0a; --ink:#e8e8e8; --dim:#a3a3a3; --line:#666666; --surface:#161616;
  --accent-bg: var(--ink); --accent-fg: var(--bg);
}
@media (prefers-color-scheme: light) {
  :root { color-scheme: light; --bg:#fafafa; --ink:#141414; --dim:#575757; --line:#8a8a8a; --surface:#ffffff; }
}
::selection { background: var(--accent-bg); color: var(--accent-fg); }
```

## Typography

One stack, no download, nothing outside it:

```css
--mono: ui-monospace, "SF Mono", "Cascadia Mono", "Roboto Mono", Menlo,
        Consolas, "Liberation Mono", "DejaVu Sans Mono", monospace;
```

`ui-monospace` resolves to the visitor's own monospace — the point of the page. No `@font-face`, no Google Fonts, no serif: every canonical rendering of this tool is monospace, and an editorial serif is its own AI-startup signal.

The grid must hold: `letter-spacing: 0`, `font-variant-ligatures: none`, `font-variant-numeric: tabular-nums`, `white-space: pre` on the art. Ligatures off because `->` and `||` must not collapse — that breaks both the art and the copied bytes.

| Role | Size | Line height | Color |
|---|---|---|---|
| Artifact (bubble + cow) | computed 12–32 px | 1.15 | ink |
| Entry line | `clamp(1rem, 0.9rem + 0.25vw, 1.125rem)` (16–18 px) | 1.4 | ink |
| Controls, hints, Slack summary, CLI line | 13 px | 1.4 | dim; current value in ink |
| Slack body | 14 px, measure 34rem | 1.7 | ink |
| Herd listbox | rows 14 px / 28 px (44 px on touch), title/filter 13 px | 1.25 | ink; applied `*` in ink |
| Wordmark | 14 px / 600 | 1.2 | ink |

No text below 13 px outside the art. The art floor is 12 px: below that the cow scrolls inside its well rather than shrinking further.

**Art sizing** is a function of the art's own width and the well — never of the breakpoint or the message length, or the cow rescales at every wrap boundary. One column count holds for the session: the server renders at it and emits `--cols` from the widest line it actually produced (`max(columns + 4, widest line)`), inline on the element.

```css
.well { container-type: inline-size; }

.art {
  white-space: pre; letter-spacing: 0;
  font-variant-ligatures: none; font-variant-numeric: tabular-nums;
  overflow-x: auto; max-width: 100%;
  font-size: clamp(0.75rem, calc((100cqw - 0.25rem) / (var(--cols) * 0.602)), 2rem);
}
```

Breakpoint column counts (30/36/40) painted the phone at 40 columns and rewrapped it to 30 on the first keystroke: a ~30 % rescale of the cow at the moment attention is on it. One width removes the jump. The cost is the artifact's size at 400 px — 44 cells in a ~364 px well set the type near 13.7 px, under the entry's 16 px, so at that one width principle 1 inverts. Above 768 px the art is the largest thing on the page by a wide margin.

Cows wider than the column (turtle = 76 cells) hit the floor and scroll inside the well; the page never scrolls horizontally.

## Spacing and layout

Base unit **4 px** (`0.25rem`): `--s1 .25` · `--s2 .5` · `--s3 .75` · `--s4 1` · `--s6 1.5` · `--s8 2` · `--s12 3` rem. No other spacing values.

| Use | Value |
|---|---|
| Page gutter | `clamp(1rem, 4vw, 3rem)` |
| Well (art, entry, rules) | `min(56rem, 100%)` — 896 px, 62% of 1440 |
| Slack prose measure | `34rem` |
| Wordmark → art | `clamp(2rem, 9vh, 5rem)` |
| Art → entry | `--s6` (24 px) — the input hugs the cow's feet |
| Entry → controls | `--s3` (12 px) |
| Controls → lower-layer rule | `--s12` (48 px) |
| Top pad | `clamp(1.5rem, 6vh, 4rem)` |

**Composition.** Top-anchored, one left margin: wordmark, art, entry, controls, lower layer all start at the same x. The well is centred as a column; its contents are left-aligned, because a terminal prints at the left margin. Centring the cow floats it in a void.

At 1440×900 everything fits one screen: wordmark, cow, entry, controls, then the rule, Slack fold and CLI line as one block anchored to the base. The field between the controls and that block is the bubble's headroom, where a long message grows; it is not dead space. At 400×800 the composition is top-anchored so the keyboard does not cover the cow for a typical message, and the action group takes its own line.

A long message wraps at the session's fixed columns and grows downward; the entry stays directly beneath the cow's last line.

## Material

- The ASCII is the only figure. The balloon's `_ - < > |` are the page's borders; no CSS border reproduces them.
- Rules are 1 px, `--line`, 3:1, and span the well. They mark exactly three boundaries: the entry baseline, the herd listbox edge, and the line above the lower layer. No other lines.
- The listbox is a background step (`--surface`, 1.09:1 against the field) with a 1 px edge; the edge carries the boundary, the fill only separates. No radius, shadow, blur, or glass: a text terminal has no lighting model.
- The listbox is a viewport layer, anchored once to its trigger when it opens, so neither the art re-rendering behind it nor a taller cow moves it: the list you are picking from is a stationary target. It costs no reflow and adds no page scroll — its window is capped to the space under the trigger, floored at two rows, and opened above when nothing fits below. It stays open across picks and closes on Escape, a second trigger press, a pick on the other list, an outside pointerdown, focusout, a page scroll, or resize — never on a pick. It is a viewport layer, placed against the viewport rather than against the art's sized container, so the cow's sizing rules cannot reach it.
- A trigger's value is bracketed — `/cow [default]` — in the page's own argument grammar (the Slack usage line writes `[think|surprise] [cow]`). Brackets are dim, inked on hover and focus; solid underline stays reserved for navigation (`install`, `source`). No caret glyph: it falls outside the mono face and is the one icon-shaped mark on the page.
- A confirmation (`copied`, `link copied`) inverts the control and returns it; the label's width is reserved so the row never shifts.

## Motion, focus, theme

**No authored motion.** No transitions, keyframes, hover lift, fade, or smooth scroll. State changes are discrete, like a terminal: `copy` becomes `copied`, the entry baseline darkens to ink, the inverse row moves. The only motion is the native caret, in the OS's own blink.

**Focus.** `:focus-visible { outline: 2px solid var(--ink); outline-offset: 2px; }`. The entry baseline goes `--line` → `--ink` on focus-within. Every control keeps a visible ring; no `outline: none` without a replacement.

**Theme.** `prefers-color-scheme` plus `color-scheme` on the root. No toggle, no stored preference, no URL parameter: the OS already knows. Dark is the base (`color-scheme: dark`), light is the media-query block; both are first-class because the inverse accent is a var reference, not a second palette.

## Voice

The man page's flat declarative, spoken through a deadpan cow: terse, lowercase controls, no first person, no exclamation, no assistant warmth. `moo.` is the first-load line and the empty state.

## The icon

One mark: a filled speech balloon with the terminal's `>` knocked out, drawn on the dark theme's `--bg`. The balloon is the page's own shape and the chevron is its prompt; at 16 px those two silhouettes are what survives. It ships as `favicon.svg` (the source), a 16/32 `.ico` fallback, a 180 px Apple touch icon, 192 and 512 px manifest icons, a padded 512 for maskable use, and a 1200×630 share card built from the page's own material. Every color is a token value: `--bg` for the ground, `--ink` for the mark. The manifest, the theme-color metas and the share card agree with it.

## The Slack surface

One native `<details>`, closed, in the lower layer. The summary carries the constraint before it is opened: `Slack: /moo, self-hosted`. Open, it is ~40 words: the usage line, the requirement (a Slack app slash command pointed at your own gowsay host, with `SLACK_SIGNING_SECRET` set), a reply that is the cow in a code block, and a README setup link.

What it may not say: "Add to Slack", "works with Slack", "coming soon", or any install implication — no public app exists, and this host's `/say` verifies only the operator's own signing secret. What every visitor *can* do is copy the cow and paste it into a Slack code block; the page says that by being copyable, not by adding a button.

## Constraints — what this page does not do

- No accent hue, brand color, gradient, or tinted neutral.
- No serif, proportional type, webfont, or font-smoothing hack.
- No uppercase micro-labels or letter-spaced eyebrow text.
- No cards, panels, radius, shadows, glass, or blur.
- No transitions, keyframes, hover lift, or scroll-driven effects.
- No toast, modal, or backdrop; the herd is an inline listbox, not a focus-trapping dialog.
- No icon-only buttons. The favicon, the app icons, the manifest icons and the share card are the only images, and each is monochrome on the page's dark ground.
- No theme toggle, stored preference, or theme parameter.
- No API/JSON demo, endpoint list, or "API docs" link.
- No body text below 13 px (the art floor is 12 px); no text below 4.5:1; no UI edge below 3:1.
- No horizontal page scroll; ASCII scrolls only inside the well.
- No placeholder copy, no accounts, no history, no storage. The URL is the only persistence.
- No analytics, UTM parameters, or engagement mechanics.

## Decision log

| Date | Decision | Why |
|---|---|---|
| 2026-11-30 | No hue; inverse video for state | The renderer emits no color; every canonical sighting is monochrome; the terminal's own selection is inversion. Warm cream and amber read as a stock assistant palette; green belongs to another product. |
| 2026-11-30 | System mono only, no webfont | The page sets type in the visitor's terminal font; no download, no build step, no brand. |
| 2026-11-30 | No authored motion | Nothing to disable under reduced motion; the artifact's behavior is "the text changes". |
| 2026-11-30 | Delete the mode toggle | A toggle resets on reload, cannot persist, and argues with the OS. |
| 2026-11-30 | Left margin, top-anchored | A terminal prints at the left margin; centring floated the bubble in a void. |
| 2026-11-30 | One wordmark (`gowsay`), never the domain | The duplicate domain repeats the address bar and spends the first fixation. |
| 2026-11-30 | Counts appear once, in the picker titles | Inventory is not the product; the trigger shows the current value. |
| 2026-11-30 | Slack fold, constraint in the summary | No public app; installing is not something a visitor can do. |
| 2026-11-30 | The herd is an inline listbox; `share` is the label | Native selects and icon controls were rejected: the list belongs to the page's own material, and `share` produces a link, not a sheet. |
| 2026-11-30 | Well 56 rem, art cap 32 px | At 1440 the earlier 46 rem well with a 26 px cap read as a 1280 layout (the well 51 % of the width, the art 30 % of the height). The pair moves together: the cap alone is inert below a 692.7 px well. Cost: ~55 px of long-message room; the entry cap at 3 rows gives some back. |
| 2026-11-30 | Values bracketed, not underlined | The underline is the link signifier (`install`, `source`); brackets are the terminal's argument slot and the Slack usage already uses them. |
| 2026-12-01 | One column count for the session, computed by the server | Breakpoint sizing rewrapped 40 → 30 on the first keystroke at 400 px, a ~30 % rescale of the cow exactly when attention is on it. One width removes the jump and one render path. Cost: the art is ~13.7 px on a 400 px phone instead of ~18 px, so principle 1 inverts at that width; above 768 px nothing changes. |
| 2026-12-01 | The listbox stays open on a pick, and is anchored to the viewport while open | Closing on pick made the trigger a mode: three cows cost six activations. The cost was the close, not the listbox. The candidates measured: a persistent index of every cow takes 142 px of headroom and scrolls the page at 1440×900 with a long message (962 px) and at 400×800 (1316 px); anchoring the popup was needed too, because a taller cow moved it by up to 147 px while one was being picked. |

## Decisions

| # | Decision | Ruling | Note |
|---|---|---|---|
| A | Herd picker | **inline listbox** | The list in the page's material: `--surface`, 1px edge, inverse active row, `*` on the applied value, a filter on a prompt line. A native select was rejected: the list belongs to the page's own material. |
| B | First paint | **server-rendered `/`** | The no-JS recipient and the `?t` share are the win. A static document rendered by the client was the alternative. |
| C | Slack | **honest fold** | No public app exists; an installable Slack app is a separate distribution workstream. |
| D | Copy-link label | **`share`** | Confirmation is `link copied`; the control produces a link, not a share sheet. |
| E | Input | **`<textarea rows=1>`** | The renderer supports newlines and a paste must not be eaten; a single-line field would drop a pasted newline. |

Each row is the shipped choice; the alternative named in its Note is what a later change reopens.

## Where this lives

This is the tracked specification. `web/static/page.css` is the value source of truth for the tokens and `TestContrastTokens` parses it, so a token edited in one place and not the other fails the build. The icon and share-card files in `web/static/` are the published images; the document names them in its head.
