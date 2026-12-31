# Eden — Frontend Landing Page Plan

Status: planning. No page code yet; brand assets exist in `public/brand/`.
App stack: Next.js 16.5 (App Router) + React 19 + Tailwind CSS v4 + TypeScript, pnpm.

> Before writing components, read the bundled Next 16 docs at
> `app/node_modules/next/dist/docs/` — `AGENTS.md` warns this Next version has
> breaking changes vs. older training data.

---

## 1. Goals & positioning

A single long landing page that explains Eden to a developer in under a minute,
then backs it with the real mechanics and CLI.

**Positioning:** "Pull requests for running machines."

Headline candidates (pick one before build):

- Pull requests for running machines
- Fork the garden. Merge the harvest.
- Every machine is a garden. Fork it, work it, merge what grew.

**Tone:** confident, technical, botanical — *botanical plate meets engineering
diagram*. Not biblical illustration, not AI-slop marketing.

**Hard guardrails:**

- No Adam/Eve, no human figures, no serpent, no forbidden-fruit cliché.
- No invented features. Claims must match `README.md` and the code.
- The install scripts (`platform/scripts/install-server.sh`, `demo.sh`) are
  still `TODO`; the page must not pretend they work. See §11.

### Metaphor map (use consistently)

| Eden concept | Garden image |
| --- | --- |
| Running machine | The garden |
| Fork / branch | A branch splitting from the trunk |
| Base checkpoint | Roots / the spring feeding everything |
| Commit | A seed / picked fruit |
| Change kinds (files, packages, schema, rows, services) | Varieties of fruit, pressed leaves, seed pods, bees |
| History service | The river that waters the garden (four tributaries → four change streams) |
| Conflict | Two vines knotted; a thorn |
| Failed merge kept for inspection | A withered branch you can still study |
| Merged result | Grafted tree bearing both fruits |
| Agents / workers | Wildlife: deer, fox, owl, rabbit, songbirds, bees |

---

## 2. Brand & logo

### Concept — "the branch-tree"

A young tree whose trunk **forks into three boughs**. The two knots are a
**seed** (base checkpoint) and a **fruit** (fork/commit node). Each bough ends in
a pointed leaf. It reads three ways at once: a tree, a Git branch graph, and a
sprout — deliberately geometric, no gradients, no 3D, no AI-generated shapes.

### Construction

- Grid: `64 × 64`, centered on `x = 32`.
- Trunk: `M32 58 L32 42`, stroke `5`, round caps.
- Boughs (stroke `3.8`, round):
  - left `M32 42 C32 33 24 26 18 22`
  - center `M32 42 L32 22`
  - right `M32 42 C32 33 40 26 46 22`
- Nodes: fork circle `(32,42) r=4.2`; seed circle `(32,58) r=3` (filled).
- Leaves: pointed teardrop `M0 0 C-5 -4 -6 -12 0 -19 C6 -12 5 -4 0 0 Z`
  (12 × 19) placed at `(18,22) rotate(-38)`, `(32,22)`, `(46,22) rotate(38)`.

Geometry is intentionally hand-authored so it stays crisp at 16 px (favicon)
and scales cleanly to 512 px (app icon/OG).

### Files (in `public/brand/`)

| File | Use |
| --- | --- |
| `eden-icon.svg` | Icon only, forest green — default mark, favicon, nav |
| `eden-icon-light.svg` | Icon only, cream — on dark/night backgrounds |
| `eden-lockup.svg` | Horizontal icon + wordmark "eden" — green |
| `eden-lockup-light.svg` | Horizontal icon + wordmark — cream |

Wordmark: lowercase `eden` in a soft editorial serif (Georgia stack as
placeholder; final build should use the chosen display font — see §3 — and
outline the wordmark to a path so it renders identically everywhere).

### Usage rules

- **Clear space:** ≥ 25% of the icon height on all sides.
- **Min sizes:** icon 16 px; lockup height ≥ 24 px.
- **One color per placement.** Do not recolor individual leaves/nodes.
- **Don't:** rotate, skew, add gradients/drop shadows, put on busy imagery
  without a scrim, or put text inside the icon.
- **Animation (site):** inline the mark as a React SVG using `currentColor`,
  draw the limbs with `stroke-dashoffset` on load, then unfurl the leaves —
  "the tree grows". Static SVGs above are the fallback assets.
- **Nice-to-have variants later:** stacked lockup (for OG/social), monochrome
  black/white, and an SVG favicon `app/icon.svg` wired via Next file convention.

### Why not AI-generated

Logos need consistent geometry, small-size legibility, and editability.
Generated raster art fails all three. The mark above is exact, editable vector.

---

## 3. Theme color

**Recommendation: "Day Garden" default + "Night Garden" dark mode.**
Forest emerald as primary, warm parchment as canvas, amber-gold as the
sun/fruit accent, terracotta reserved for conflicts/errors.

### Day Garden (light, default)

| Token | Hex | Role |
| --- | --- | --- |
| `--bg` | `#F7F3E8` | Canvas / parchment |
| `--surface` | `#FCF9F0` | Cards, raised surfaces |
| `--ink` | `#10261A` | Primary text (≈14:1 on bg) |
| `--ink-muted` | `#4A5F51` | Secondary text |
| `--primary` | `#1F6B4A` | Brand forest, links, logo (≈5.8:1 on bg) |
| `--primary-deep` | `#155238` | Hover / pressed |
| `--leaf` | `#2F8F5B` | Highlights, positive state |
| `--sage` | `#8FB09A` | Borders, secondary graphics |
| `--gold` | `#D9A441` | Sun/fruit accent — **large/decorative only** (low contrast on cream) |
| `--gold-soft` | `#F0D9A8` | Glow fills, badges |
| `--earth` | `#B8563A` | Conflict / error / thorn (≈4.3:1, large text + UI) |
| `--line` | `#DCD3BD` | Hairline dividers |

### Night Garden (dark)

| Token | Hex | Role |
| --- | --- | --- |
| `--bg` | `#07140E` | Deep forest night |
| `--surface` | `#0D2117` | Cards |
| `--ink` | `#E8F1E4` | Primary text |
| `--ink-muted` | `#9DB8A8` | Secondary text |
| `--primary` | `#3FA46F` | Brand emerald, brighter for dark (≈6:1 on bg) |
| `--leaf` | `#5BC98A` | Highlights |
| `--gold` | `#F2C14E` | Firefly/sun accent (high contrast on dark) |
| `--earth` | `#E07A5A` | Conflict / error |
| `--line` | `#1C3A2A` | Borders |
| `--glow` | `#B8F07A` | Firefly/pollen glow (sparingly) |

### Typography

- **Display:** `Fraunces` (variable serif, botanical/editorial) — headings.
  Alternative: `Newsreader`.
- **Body/UI:** `Geist` (already available in the scaffold) or `Inter`.
- **Mono:** `JetBrains Mono` — CLI blocks, diagram labels, YAML snippets.
- Load via `next/font` (no layout shift); all are open-source.

### Usage rules

- Cream, not pure white; never stark `#fff` on `#000`.
- Gold never carries body text on light — accent fills, sunbeams, fruit.
- Keep primary green for interactive elements; terracotta only for conflict UI.
- Test all text, focus rings, and interactive states against WCAG AA.

---

## 4. Information architecture (single long page)

1. **Header** — logo mark + wordmark, nav anchors (How it works, Concepts,
   Use cases, CLI), day/night toggle, GitHub link.
2. **Hero** — full-bleed day-garden art, animated vine growing across the
   frame, headline, subline, copyable install pill + two CTAs
   (*Get started* / *How it works*). Small "fork → branch → merge" motif.
3. **Why Eden** — 3-up: "Git merges code." / "Eden also merges the database,
   packages and services." / "and verifies the result with tests." Quote the
   rule: *Merges apply recorded changes. They never rerun commands.*
4. **How it works** — the 7 steps: checkpoint → fork → work → commit →
   plan → apply → verify → checkpoint. Horizontal animated vine/git-graph with
   fruit nodes appearing on scroll.
5. **Concepts** — cards for Base, Commit, Checkpoint, Untracked, Conflict with
   botanical icons + the YAML commit snippet.
6. **What gets tracked** — 6 cards (Code, Files, Packages, DB schema, DB rows,
   Services) each with "how captured / how merged".
7. **Git-inspired architecture** — two-column Git ↔ Eden mapping table.
8. **Architecture diagram** — animated SVG: CLI → Virtax → forks A/B →
   history service, dashed flow + two-phase Seal.
9. **Use cases** — parallel agents, safe migration testing, preview of merged
   state, multi-agent DB experiments, keep-the-failed-fork.
10. **CLI showcase** — typing terminal with the real commands from README,
    copy button.
11. **Install** — stone-gate art, command tabs (see §11), requirements:
    KVM + kernel 6.17+, Go 1.26+, Postgres `wal_level=logical`, PKs on merged
    tables.
12. **Under the hood (accordion, optional)** — two-phase checkpoint, Whois
    identity, logical decoding.
13. **Footer** — logo, GitHub, "Built for the Virtax holiday hackathon",
    404 page as "lost in the garden".

---

## 5. Image plan

### Style bible (append to every prompt)

> painterly botanical illustration with fine ink linework, luminous
> golden-hour light, deep emerald and moss greens with warm amber highlights,
> soft mist, cream paper texture, storybook editorial, highly detailed,
> no people, no text, no watermark

**Negative prompt:** no humans, no faces, no Adam and Eve, no serpent, no text,
no logos, no watermark, no stock-photo look.

**Consistency:** same generator + model, reuse a seed/style-reference image for
every prompt, generate PNG then export WebP/AVIF. Keep the hero ≤ ~300 KB.

### Image list

| # | Name | Where used | Ratio | Prompt |
| --- | --- | --- | --- | --- |
| 1 | `hero-garden` | Hero background | 16:9 | Vast ancient walled garden at golden hour, immense branching trees, a river winding through, deer and foxes in the distance, shafts of sunlight through mist, tiny glowing seed-like orbs hanging in the canopy |
| 2 | `branching-tree` | Fork / branch concept | 3:4 | A single majestic tree whose branches split repeatedly, each branch bearing a different fruit — figs, pomegranates, citrus — roots visible, soft sunlit meadow |
| 3 | `grafted-merge` | Merge section | 3:2 | Two distinct flowering trees grafted into one healthy tree bearing both kinds of fruit, intertwined branches, warm light |
| 4 | `conflict-knot` | Conflict | 3:2 | Two vines crossing and knotting around a thorn, one side blooming, one side slightly wilted, muted emerald with a hint of terracotta |
| 5 | `seed-sprout` | Checkpoint / commit | 1:1 | Macro of a seed splitting open with a glowing sprout, dark rich soil, amber light |
| 6 | `river-stream` | History service | 16:9 | A clear river flowing through a garden, smooth stones, dappled light, four small tributaries joining |
| 7 | `root-lineage` | Lineage / ancestry | 16:9 | Cross-section of a great tree showing intricate glowing roots and a single central root base, underground amber light |
| 8 | `herbarium-plate` | Concepts / glossary | 1:1 (×4) | Pressed botanical specimen plate: leaves, fruit cross-section, seed pod, flower — cream background, fine ink illustration, no labels |
| 9 | `stone-gate` | Install section | 3:2 | Moss-covered stone archway overgrown with vines opening into a sunlit garden, inviting path |
| 10 | `night-garden` | Dark hero / footer | 16:9 | Garden at blue hour, fireflies, bioluminescent leaves, silver moonlight, deep teal-black |
| 11 | `dew-leaves` | Section texture / CTA | 16:9 | Close-up of dewy leaves with soft bokeh, emerald and gold depth of field |
| 12 | `harvest-basket` | Results / use cases | 3:2 | Woven basket full of varied fruits and seeds on mossy ground, warm still life |
| 13 | `wildlife-deer` | Agents / workers | 1:1 | A gentle deer standing among ferns in a sunlit garden, painterly |
| 14 | `wildlife-fox` | Agents / workers | 1:1 | A red fox resting near flowering bushes, tail curled, golden light |
| 15 | `wildlife-owl` | Agents / workers | 1:1 | An owl perched on a moonlit branch, soft glow |
| 16 | `wildlife-songbird` | Agents / workers | 1:1 | A small songbird carrying a seed in flight, motion, soft background |
| 17 | `canopy-divider` | Section dividers | 21:9 | Looking up through a dense green canopy with sunbeams piercing the leaves |
| 18 | `vine-corner` | Decorative borders | transparent PNG | Delicate illustrated vine and leaf corner sprig, isolated on transparent background |
| 19 | `tracked-set` | "What gets tracked" cards | 1:1 (×6) | Matching miniature botanical object set: a code branch with a leaf, pressed leaf, seed pod, tree-ring cross-section, ripe fruit, a small bee — consistent ink + gouache style on cream |

Wildlife squares (13–16) + herbarium plates (8) give visual density without
bloating the hero.

### Storage & optimization

- Source PNGs in a working folder; ship WebP/AVIF in `public/art/`.
- `next/image` for every photo/illustration; preload hero only, lazy-load rest,
  blur placeholders for below-the-fold art.
- Reuse decorative art (canopy, dew) across sections via CSS rather than new
  downloads.

---

## 6. Animated SVG & icon system

- **Hero vine** — SVG branch that draws itself on load; leaves unfurl after
  (`stroke-dashoffset` + `pathLength`).
- **Animated fork → merge graph** — centerpiece for "How it works": trunk =
  base, two branches split, work nodes bloom as fruit, branches graft back.
- **Custom line-icon set** with interior motion: code = branch with leaf;
  files = pressed leaf; packages = seed pod; schema = tree rings; rows = fruit;
  services = bee; tests = sprout; conflict = knot; checkpoint = seed. Hover =
  draw-in + gentle sway.
- **River flow** — dashed path animating in the architecture diagram
  (CLI → forks → history).
- **Floating pollen / fireflies** — low-density CSS/canvas particles; pause
  off-screen.
- **Terminal typing** — typewriter on CLI showcase + copy feedback.
- **Day/night toggle** — sun ↔ moon + canopy glow shift, not a plain invert.
- **Scroll progress vine** — grows down the side of the page.
- **Breathing fruit nodes** — subtle glow pulse on graph nodes.
- **404** — sprout peeking from soil, "This path hasn't grown yet."

Implementation: CSS + WAAPI + IntersectionObserver; inline React SVG with
`currentColor`. No heavy animation library unless needed. Every animation must
respect `prefers-reduced-motion` (static fallback).

---

## 7. Nice-to-haves (ranked)

**High value**
- Interactive fork/merge playground (static mock data, no backend).
- Scroll-driven growth narrative (tree grows through the merge steps).
- Copy-to-clipboard on install/CLI blocks with toast feedback.
- Light/dark persisted, no SSR flash.
- Static `prefers-reduced-motion` fallbacks.
- OG/Twitter card, leaf favicon, sitemap/meta.

**Medium**
- "Under the hood" accordions.
- Stats strip (change kinds, steps to merge, tests verified).
- FAQ (requirements, limitations, not-tracked list).
- Roadmap section sourced from README.
- 404 garden, loading/skeleton states.
- Keyboard shortcuts, focus rings, alt text on every illustration.

**Later**
- "Herbarium" gallery page of all botanical plates.
- "Field notes" write-up / blog.
- No sound. No i18n for now.

---

## 8. Component & file structure (when we build)

```
app/
├── app/
│   ├── layout.tsx        # fonts, metadata, theme provider
│   ├── page.tsx          # section composition
│   ├── globals.css       # Tailwind v4 tokens + day/night vars
│   ├── icon.svg          # favicon from eden-icon
│   └── not-found.tsx     # "lost in the garden"
├── components/
│   ├── Header.tsx  Footer.tsx  ThemeToggle.tsx
│   ├── Hero.tsx  WhyEden.tsx  HowItWorks.tsx
│   ├── Concepts.tsx  Tracked.tsx  Architecture.tsx
│   ├── UseCases.tsx  Terminal.tsx  Install.tsx
│   ├── Logo.tsx          # inline currentColor mark for animation
│   ├── art/              # inline animated SVGs (Vine, MergeGraph, Icons)
│   └── ui/               # CopyButton, Badge, SectionHeading...
├── content/
│   └── site.ts           # all copy/data in one typed file
├── public/
│   ├── art/              # generated WebP/AVIF images
│   └── brand/            # logo SVGs (already here)
└── lib/                  # helpers
```

- Tailwind v4 theme tokens in `globals.css` via `@theme` / CSS vars so day/night
  is one class on `<html>`.
- Keep copy in `content/site.ts` so text edits never touch components.
- Server components by default; client components only for toggle, terminal,
  scroll observers, and the playground.

---

## 9. Technical notes

- **Next 16:** read `app/node_modules/next/dist/docs/` before coding; use the
  installed APIs (`next/image`, `next/font`), avoid deprecated patterns.
- **Performance:** 18+ images is a lot — hero preloaded, everything else lazy;
  budget hero ≤ 300 KB; reuse art; keep JS small.
- **Dark mode:** class toggle on `<html>` + inline pre-hydration script to avoid
  flash; default to system preference.
- **Motion:** respect `prefers-reduced-motion`; pause off-screen animations via
  IntersectionObserver.
- **Accessibility:** AA contrast per §3, visible focus rings, alt text /
  `aria-label` on every illustration, keyboard-operable nav and accordions.
- **SEO:** metadata, OG image (lockup + hero crop), favicon.

---

## 10. Content claims (keep honest)

- CLI commands from `README.md` §"How it looks": `checkpoint`, `fork`, `commit`,
  `status`, `log`, `diff`, `merge --dry-run`, `merge`.
- Rule: "merges apply recorded changes. They never rerun commands."
- Requirements: Linux/KVM + kernel 6.17+, Virtax, oci image with Git+Postgres,
  Go 1.26+, Postgres `wal_level=logical`, PKs on merged tables.
- Limitations to optionally surface: one stack, one worker, services restart
  during merge, duplicate-ID inserts conflict, secrets must stay out of tracked
  paths.

---

## 11. Install command — decision needed

`platform/scripts/install-server.sh` and `demo.sh` are still `TODO` stubs, and
the CLI is built from source via `platform/scripts/build.sh`.

Options:

1. **Build-from-source** (honest today):
   `git clone <repo> && cd Eden && sh platform/scripts/build.sh`
   then `VIRTAX_API=... go run ./platform/cmd/eden --help`.
2. **One-liner placeholder** (`curl -fsSL https://<domain>/install.sh | sh`)
   — only if we also write the script.
3. **Tabs with both.**

Recommendation: tabbed Install section — "One-liner" (scaffold the script so it
is real) and "From source" (works today). Decide before build.

---

## 12. Open questions

1. Install command: option 1, 2, or 3 (and domain if one-liner)?
2. Image generator / model (Midjourney, Flux, DALL·E, SD) — to tune prompts and
   settings.
3. Art style: painterly storybook botanical (recommended) vs flat editorial
   vector vs soft 3D.
4. Light-first with night toggle (recommended) or dark-first?
5. Single long page (recommended) or multi-page?
6. Tone: hackathon demo energy vs polished product marketing.
7. Confirm display typeface (Fraunces recommended) so the wordmark can be
   outlined to paths.

---

## 13. Build order

1. Lock style with 3 images: hero, branching-tree, grafted-merge.
2. Theme tokens + fonts + layout shell + header/footer + logo component.
3. Art pipeline: export WebP/AVIF, placeholders.
4. Sections in order: Hero → Why → How it works → Concepts → Tracked →
   Architecture → Use cases → CLI → Install → Footer.
5. Motion pass: vine growth, merge graph, icons, particles, terminal.
6. Day/night pass + reduced-motion fallbacks.
7. Polish: responsive, a11y, OG/meta, 404, performance budget.
