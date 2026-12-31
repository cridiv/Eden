"""Regenerate Eden brand assets from the Eleko font + the two-leaf mark."""
import pathlib

from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
from fontTools.pens.roundingPen import RoundingPen

ROOT = pathlib.Path(__file__).resolve().parent.parent  # app/
FONT = ROOT / "public/font/Eleko[wght].ttf"
BRAND = ROOT / "public/brand"


def text_path(text: str, wght: int) -> str:
    f = TTFont(str(FONT))
    inst = instantiateVariableFont(f, {"wght": wght})
    gs = inst.getGlyphSet()
    cmap = inst.getBestCmap()
    pen = SVGPathPen(gs)
    rpen = RoundingPen(pen, roundFunc=lambda v: round(v, 1))
    x = 0
    for ch in text:
        g = cmap.get(ord(ch))
        if g is None:
            continue
        gs[g].draw(TransformPen(rpen, (1, 0, 0, -1, x, 0)))
        x += inst["hmtx"][g][0]
    return pen.getCommands()


WORD = text_path("Eden", 700)
LINE1 = text_path("Pull requests for", 600)
LINE2 = text_path("running machines.", 600)

LEAF_DEFS = """    <linearGradient id="leafshine" x1="222.4" y1="199.2" x2="398.4" y2="415.2" gradientUnits="userSpaceOnUse">
      <stop offset="0" stop-color="#DEFF96"/>
      <stop offset="0.48" stop-color="#C8F65A"/>
      <stop offset="1" stop-color="#8CF0B0"/>
    </linearGradient>"""

TILE_BG = """  <rect width="512" height="512" rx="118" fill="#0B0E13"/>
  <rect x="1.5" y="1.5" width="509" height="509" rx="116.5" fill="none" stroke="#FFFFFF" stroke-opacity="0.08" stroke-width="3"/>"""


def leaves(back: str = "#566A2F", front: str = "url(#leafshine)", back_opacity: str = "1") -> str:
    op = f' opacity="{back_opacity}"' if back_opacity != "1" else ""
    return (
        f'  <rect x="113.6" y="64.8" width="176" height="216" rx="62.4" fill="{back}"{op} transform="rotate(-20 201.6 172.8)"/>\n'
        f'  <rect x="222.4" y="199.2" width="176" height="216" rx="62.4" fill="{front}" transform="rotate(-20 310.4 307.2)"/>'
    )


def write(name: str, content: str) -> None:
    (BRAND / name).write_text(content, encoding="utf-8")
    print("wrote", name, len(content))


# ---- tile icon (primary) ----
tile = f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" width="512" height="512" fill="none" role="img" aria-label="Eden">
  <title>Eden</title>
  <defs>
{LEAF_DEFS}
  </defs>
{TILE_BG}
{leaves()}
</svg>
"""
write("eden-icon.svg", tile)

# ---- transparent mark ----
mark = f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" width="512" height="512" fill="none" role="img" aria-label="Eden">
  <title>Eden</title>
  <defs>
{LEAF_DEFS}
  </defs>
{leaves()}
</svg>
"""
write("eden-icon-mark.svg", mark)

# ---- monochrome ----
mono = f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" width="512" height="512" fill="none" role="img" aria-label="Eden">
  <title>Eden</title>
  <g fill="currentColor">
{leaves(back="currentColor", front="currentColor", back_opacity="0.5")}
  </g>
</svg>
"""
write("eden-icon-mono.svg", mono)

# ---- light / cream ----
light = f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" width="512" height="512" fill="none" role="img" aria-label="Eden">
  <title>Eden</title>
  <g fill="#F7F3E8">
{leaves(back="#F7F3E8", front="#F7F3E8", back_opacity="0.55")}
  </g>
</svg>
"""
write("eden-icon-light.svg", light)

# ---- animated mark ----
animated = f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" width="512" height="512" fill="none" role="img" aria-label="Eden">
  <title>Eden</title>
  <defs>
{LEAF_DEFS}
    <radialGradient id="aura" cx="0.5" cy="0.5" r="0.5">
      <stop offset="0" stop-color="#C8F65A" stop-opacity="0.38"/>
      <stop offset="0.55" stop-color="#8CF0B0" stop-opacity="0.14"/>
      <stop offset="1" stop-color="#8CF0B0" stop-opacity="0"/>
    </radialGradient>
    <style>
      .grow {{
        transform-box: fill-box;
        transform-origin: 50% 50%;
        animation: eden-grow 0.9s cubic-bezier(0.34, 1.56, 0.64, 1) both;
      }}
      .g1 {{ animation-delay: 0.1s; }}
      .g2 {{ animation-delay: 0.35s; }}
      .sway {{
        transform-box: fill-box;
        transform-origin: 50% 50%;
        animation: eden-sway 4s ease-in-out infinite alternate;
      }}
      .s1 {{ animation-duration: 4.2s; animation-delay: 1.3s; }}
      .s2 {{ animation-duration: 3.6s; animation-delay: 1.5s; }}
      .aura {{
        transform-box: fill-box;
        transform-origin: 50% 50%;
        animation: eden-aura 4.8s ease-in-out infinite;
      }}
      @keyframes eden-grow {{
        from {{ transform: scale(0.45) rotate(-8deg); opacity: 0; }}
        to {{ transform: scale(1) rotate(0deg); opacity: 1; }}
      }}
      @keyframes eden-sway {{
        from {{ transform: rotate(-2deg); }}
        to {{ transform: rotate(2deg); }}
      }}
      @keyframes eden-aura {{
        0%, 100% {{ opacity: 0.55; transform: scale(0.94); }}
        50% {{ opacity: 0.95; transform: scale(1.05); }}
      }}
      @media (prefers-reduced-motion: reduce) {{
        .grow, .sway, .aura {{ animation: none !important; }}
        .aura {{ opacity: 0.7; }}
      }}
    </style>
  </defs>
  <ellipse class="aura" cx="280" cy="250" rx="235" ry="215" fill="url(#aura)"/>
  <g transform="rotate(-20 201.6 172.8)">
    <g class="sway s1"><g class="grow g1">
      <rect x="113.6" y="64.8" width="176" height="216" rx="62.4" fill="#566A2F"/>
    </g></g>
  </g>
  <g transform="rotate(-20 310.4 307.2)">
    <g class="sway s2"><g class="grow g2">
      <rect x="222.4" y="199.2" width="176" height="216" rx="62.4" fill="url(#leafshine)"/>
    </g></g>
  </g>
</svg>
"""
write("eden-icon-animated.svg", animated)


def lockup(fill: str) -> str:
    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 224 64" width="224" height="64" fill="none" role="img" aria-label="Eden">
  <title>Eden</title>
  <defs>
{LEAF_DEFS}
  </defs>
  <g transform="scale(0.125)">
{TILE_BG}
{leaves()}
  </g>
  <path d="{WORD}" transform="translate(74 52) scale(0.055)" fill="{fill}"/>
</svg>
"""
write("eden-lockup.svg", lockup("#1F6B4A"))
write("eden-lockup-light.svg", lockup("#F7F3E8"))

# ---- OG card ----
og = f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1200 630" width="1200" height="630" fill="none" role="img" aria-label="Eden — pull requests for running machines">
  <title>Eden — pull requests for running machines</title>
  <defs>
{LEAF_DEFS}
    <linearGradient id="bg" x1="0" y1="0" x2="1200" y2="630" gradientUnits="userSpaceOnUse">
      <stop offset="0" stop-color="#06120C"/>
      <stop offset="0.55" stop-color="#0B2317"/>
      <stop offset="1" stop-color="#0E2E1D"/>
    </linearGradient>
    <radialGradient id="glow" cx="0.5" cy="0.5" r="0.5">
      <stop offset="0" stop-color="#1AA35F" stop-opacity="0.42"/>
      <stop offset="0.55" stop-color="#149455" stop-opacity="0.14"/>
      <stop offset="1" stop-color="#0B2317" stop-opacity="0"/>
    </radialGradient>
    <radialGradient id="glow2" cx="0.5" cy="0.5" r="0.5">
      <stop offset="0" stop-color="#C8F65A" stop-opacity="0.18"/>
      <stop offset="1" stop-color="#0B2317" stop-opacity="0"/>
    </radialGradient>
  </defs>

  <rect width="1200" height="630" fill="url(#bg)"/>
  <circle cx="320" cy="300" r="420" fill="url(#glow)"/>
  <circle cx="1010" cy="510" r="360" fill="url(#glow2)"/>

  <!-- ghost leaves on the right -->
  <g transform="translate(785 55) scale(1.16)" opacity="0.085">
    <g fill="#C8F65A">
      <rect x="113.6" y="64.8" width="176" height="216" rx="62.4" transform="rotate(-20 201.6 172.8)"/>
      <rect x="222.4" y="199.2" width="176" height="216" rx="62.4" transform="rotate(-20 310.4 307.2)"/>
    </g>
  </g>

  <!-- brand lockup -->
  <g transform="translate(80 64) scale(0.1875)">
{TILE_BG}
{leaves()}
  </g>
  <path d="{WORD}" transform="translate(206 141) scale(0.075)" fill="#F7F3E8"/>

  <!-- headline (Eleko outlined) -->
  <path d="{LINE1}" transform="translate(80 340) scale(0.064)" fill="#F7F3E8"/>
  <path d="{LINE2}" transform="translate(80 430) scale(0.064)" fill="#8CF0B0"/>

  <!-- tagline -->
  <text x="80" y="510" fill="#B7CDBF" font-family="Inter, 'Segoe UI', system-ui, Helvetica, Arial, sans-serif" font-size="30" font-weight="400">Fork a machine. Merge the changes. Verify the result.</text>

  <path d="M80 544 H1120" stroke="#1C3A2A" stroke-width="1"/>

  <!-- footer row -->
  <text x="80" y="590" fill="#7FE0A8" font-family="ui-monospace, 'SFMono-Regular', Menlo, Consolas, monospace" font-size="22">eden merge agent-a agent-b --into main</text>
  <text x="1120" y="590" text-anchor="end" fill="#9DB8A8" font-family="Inter, 'Segoe UI', system-ui, Helvetica, Arial, sans-serif" font-size="22">Built for the Virtax holiday hackathon</text>
</svg>
"""
write("eden-og.svg", og)

# favicon / app icon (Next.js file convention)
(ROOT / "app" / "icon.svg").write_text(tile, encoding="utf-8")
print("wrote app/icon.svg")
