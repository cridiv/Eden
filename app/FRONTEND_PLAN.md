# Eden — Frontend Landing Page Plan

Status: hero section implemented; remaining sections pending.
App stack: Next.js 16.5 (App Router) + React 19 + Tailwind CSS v4 + TypeScript, pnpm.

Implemented so far:

- Brand assets + OG in `public/brand/` (see §2).
- Hero in `components/hero/` (`Hero.tsx`, `HeroArt.tsx`, `HeroGraph.tsx`),
  header in `components/site/Header.tsx`, copy button in `components/ui/`.
- Eleko loaded via `next/font/local` (`--font-eleko`), Geist / Geist Mono kept
  for body + mono.
- React Bits components in `components/react-bits/`: `LightRays` (hero
  background, from the registry) and `SplitText` (headline entrance, via
  `gsap` + `@gsap/react`). License kept alongside.
- Hero art auto-activates from `public/images/hero-bg.webp` (fallback
  `hero-bg.jpeg`, or `public/art/hero-garden.*`); `public/images/hero-bg.webp`
  is an optimized copy of the uploaded `hero-bg.jpeg`.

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

### Concept — "the git-branch tree"

A minimal Git-branch glyph that reads as a living branch: a trunk with three
commit nodes (seed at the base, fork point, tip), one curving side branch, and
three leaves sprouting from the tips. Geometry is hand-authored vector on a
64×64 grid; the only color is a green "shine" gradient (bright leaf green at
top-left → deep forest at the base) plus thin veins and dew highlights.

Reads at 16px (favicon) up to app-icon/OG sizes. No gradients-as-decoration,
no 3D, no generated raster art.

### Construction (64×64)

- trunk `M24 54 C22.2 45 25.8 32 24 20` (stroke 4.8, round caps)
- side branch `M24 36 C31 36.2 39.5 33 44 24` (stroke 4.2)
- nodes: `(24,54) r4.8`, `(24,20) r4.4`, `(44,24) r4.4`
- leaves: 10×15 pointed teardrop at top `(24,19)`, side `(44.6,22) rotate(35)`,
  small left leaf `(23.6,30) rotate(-52)`
- shine gradient: `#8CF0B0 → #31C776 → #149455 → #0A5234`

### Files (in `public/brand/`)

| File | Use |
| --- | --- |
| `eden-icon.svg` | Default mark, gradient green — nav, hero, favicon |
| `eden-icon-mono.svg` | Monochrome via `currentColor` (black standalone; recolor inline) |
| `eden-icon-light.svg` | Cream variant for dark / night backgrounds |
| `eden-icon-animated.svg` | Branches draw on, nodes pop, leaves sprout + sway, soft aura glow; `prefers-reduced-motion` fallback |
| `eden-lockup.svg` | Icon + **Eden** wordmark (Eleko, capital E, outlined) — green |
| `eden-lockup-light.svg` | Lockup — cream |
| `eden-og.svg` / `eden-og.png` | 1200×630 social card (night-garden gradient, outlined Eleko headline) |

Wordmark: **Eden** with a capital E, set in Eleko `wght 700` and outlined to
paths so the SVGs are font-independent. Font source: `public/font/Eleko[wght].ttf`
(OFL).

### Usage rules

- Clear space ≥ 25% of icon height; icon min 16px; lockup min 24px tall.
- One treatment per placement: gradient green on light, cream on dark, mono
  inherits `currentColor`.
- Don't rotate, skew, add shadows/bevels, recolor individual leaves/nodes, put
  text inside the icon, or place on busy art without a scrim.
- In the site, inline the mark as a React component (`currentColor`) and reuse
  the animated version's draw/grow choreography in the hero.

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

- **Display / headers (≥ 48px):** `Eleko` — Yoruba-inspired variable serif,
  `public/font/Eleko[wght].ttf` (weights 300–800). Load with `next/font/local`
  and map to `--font-eleko`. Use for hero/section headings and the **Eden**
  wordmark (capital E).
- **Body / UI / smaller headings:** `Geist` (already wired in `app/layout.tsx`
  via `next/font/google`) — the "normal" font for everything under 48px.
- **Mono:** `Geist_Mono` — CLI blocks, YAML snippets, diagram labels.
- Load all via `next/font` (no layout shift); all are open-source.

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
- **Fonts:** Eleko (`public/font/Eleko[wght].ttf`) for headings ≥ 48px and the
  wordmark; Geist / Geist Mono for everything smaller.
- **Installed UI tooling:**
  - `@ui-sdk/react` + `@ui-sdk/core` (headless, accessible components —
    accordion, dialog, tabs, etc.). Docs ship in
    `app/node_modules/@ui-sdk/react/docs/llms.txt`.
  - React Bits skill at `app/.agents/skills/react-bits/SKILL.md` — use it for
    animated backgrounds, text reveals, cards, and controls; fetch chosen free
    components from the `reactbits.dev` registry.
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
7. ~~Confirm display typeface~~ — **resolved:** Eleko for headings ≥ 48px and the
   outlined wordmark; Geist for body; Geist Mono for code.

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
