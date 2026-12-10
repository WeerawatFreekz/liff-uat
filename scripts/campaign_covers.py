"""Sample covers for the demo campaigns (apps/api/internal/httpapi/showcase/campaigns).

Flat drawings made here as SVG, with a short line of Thai text laid out by
headless Chrome, saved as 1600x900 JPEG. Original graphics only: no logos, no
pictures from other sites. Run from the repository root (needs the admin app's
node_modules for the font):

    python scripts/campaign_covers.py
"""

import math
import shutil
import subprocess
import tempfile
from pathlib import Path

from PIL import Image

from showcase_images import ROOT, chrome

OUT = ROOT / "apps/api/internal/httpapi/showcase/campaigns"
FONTS = ROOT / "apps/admin/node_modules/@fontsource-variable/anuphan/files"
W, H = 1600, 900


def circle(x, y, r, fill, extra=""):
    return f'<circle cx="{x}" cy="{y}" r="{r}" fill="{fill}" {extra}/>'


def rect(x, y, w, h, fill, r=0, extra=""):
    return f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{r}" fill="{fill}" {extra}/>'


def path(d, fill="none", extra=""):
    return f'<path d="{d}" fill="{fill}" {extra}/>'


def line(d, stroke, width):
    return path(d, extra=f'stroke="{stroke}" stroke-width="{width}" stroke-linecap="round" stroke-linejoin="round"')


def star(x, y, r, fill):
    pts = [(x + (r if i % 2 == 0 else r * .45) * math.sin(i * math.pi / 5),
            y - (r if i % 2 == 0 else r * .45) * math.cos(i * math.pi / 5)) for i in range(10)]
    return f'<polygon points="{" ".join(f"{a:.0f},{b:.0f}" for a, b in pts)}" fill="{fill}" stroke="{fill}" stroke-width="{r * .12:.0f}" stroke-linejoin="round"/>'


def burst(x, y, r, color, n=12):
    out = ""
    for i in range(n):
        a = 2 * math.pi * i / n
        s, c = math.sin(a), math.cos(a)
        out += line(f"M{x + s * r * .38:.0f} {y + c * r * .38:.0f} L{x + s * r * .8:.0f} {y + c * r * .8:.0f}", color, r * .07)
        out += circle(round(x + s * r), round(y + c * r), round(r * .06), color)
    return out


def new_year():
    return (burst(1010, 250, 170, "#FFD166") + burst(1400, 200, 130, "#FF8FA3") + burst(1440, 560, 100, "#8FE3CF", 10)
            + rect(960, 520, 360, 290, "#E63956", 18) + rect(930, 440, 420, 110, "#FF5D73", 18)
            + rect(1105, 440, 70, 370, "#FFD166")
            + path("M1140 440 C1040 290 930 340 985 425 Q1030 450 1140 440 C1240 290 1350 340 1295 425 Q1250 450 1140 440Z", "#FFD166")
            + circle(1140, 432, 34, "#F4B83A"))


def cup(x, y, body, sleeve):
    return (path(f"M{x} {y} L{x + 270} {y} L{x + 232} {y + 450} Q{x + 135} {y + 468} {x + 38} {y + 450}Z", body)
            + path(f"M{x + 14} {y + 150} L{x + 256} {y + 150} L{x + 243} {y + 310} L{x + 27} {y + 310}Z", sleeve)
            + rect(x - 22, y - 52, 314, 62, "#4A2C1D", 18) + rect(x + 14, y - 92, 242, 50, "#4A2C1D", 16)
            + path(f"M{x + 135} {y + 268} c-60 -36 -54 -78 -24 -78 q16 0 24 18 q8 -18 24 -18 c30 0 36 42 -24 78Z", "#FFF6E9"))


def pair():
    return (f'<g transform="rotate(-7 1050 520)">{cup(905, 300, "#FFF6E9", "#E4572E")}</g>'
            f'<g transform="rotate(7 1350 520)">{cup(1225, 300, "#FFF6E9", "#2E8B74")}</g>')


def iced():
    ice = "".join(f'<g transform="rotate({a} {x} {y})">{rect(x - 48, y - 48, 96, 96, "#FFFFFF", 16, 'opacity=".55"')}</g>'
                  for x, y, a in ((1090, 390, 12), (1210, 420, -18), (1120, 520, -10), (1225, 560, 20)))
    lemon = circle(1330, 270, 120, "#FFC93C") + circle(1330, 270, 98, "#FFF3C4") + "".join(
        f'<g transform="rotate({i * 60} 1330 270)">{path("M1330 258 L1292 194 Q1330 172 1368 194Z", "#FFD95A")}</g>' for i in range(6))
    return (circle(1160, 450, 370, "#FFFFFF", 'opacity=".22"') + line("M1190 620 L1270 120 L1370 90", "#E4572E", 26) + lemon
            + path("M970 250 L1330 250 L1285 780 Q1150 806 1015 780Z", "#FFFFFF", 'opacity=".5"')
            + path("M980 350 Q1070 320 1150 350 T1321 350 L1285 780 Q1150 806 1015 780Z", "#E8853A") + ice)


def feast():
    def plate(x, y, r, rim, food):
        return circle(x, y, r, rim) + circle(x, y, r * .78, "#FFFFFF") + food
    greens = "".join(circle(x, y, 26, c) for x, y, c in ((905, 225, "#4C9F70"), (950, 205, "#6BBF59"), (940, 255, "#4C9F70")))
    meat = "".join(f'<g transform="rotate({a} 1420 250)">{rect(1360, 236, 120, 30, "#E56B6F", 15)}</g>' for a in (-30, 15, 60))
    egg = circle(930, 680, 58, "#FFF1D0") + circle(935, 685, 27, "#FFB703")
    shrimp = line("M1385 690 q10 -62 70 -50 q50 16 30 66", "#FF8C61", 30)
    pot = (circle(1170, 455, 250, "#3D2B2B") + circle(1170, 455, 212, "#E9622F") + circle(1170, 455, 212, "#FFB36B", 'opacity=".25"')
           + "".join(circle(x, y, r, c) for x, y, r, c in (
               (1090, 390, 46, "#FFF1D0"), (1240, 380, 38, "#6BBF59"), (1275, 490, 48, "#FFF1D0"), (1150, 540, 42, "#4C9F70"),
               (1070, 500, 30, "#FFD166"), (1180, 450, 34, "#E56B6F"), (1215, 570, 26, "#FFD166")))
           + rect(875, 425, 70, 60, "#3D2B2B", 20) + rect(1395, 425, 70, 60, "#3D2B2B", 20))
    return (plate(925, 230, 112, "#F2CC8F", greens) + plate(1420, 250, 118, "#F2CC8F", meat)
            + plate(930, 682, 112, "#F2CC8F", egg) + plate(1430, 675, 112, "#F2CC8F", shrimp) + pot)


def points():
    def stack(x, n):
        return "".join(
            path(f"M{x} {730 - i * 56} v40 a120 34 0 0 0 240 0 v-40Z", "#E09F1F")
            + f'<ellipse cx="{x + 120}" cy="{730 - i * 56}" rx="120" ry="34" fill="#FFD166"/>' for i in range(n))
    return (stack(880, 3) + stack(1110, 5) + stack(1340, 2)
            + circle(1230, 260, 150, "#FFD166") + circle(1230, 260, 118, "#F4B83A") + star(1230, 264, 82, "#FFF6DC")
            + star(930, 400, 34, "#FFFFFF") + star(1455, 430, 42, "#FFFFFF") + star(1010, 190, 24, "#FFFFFF"))


def travel():
    return (circle(1290, 290, 130, "#FFD166")
            + path("M730 740 L1010 320 L1150 520 L1240 400 L1480 650 V740Z", "#2F6F73") + path("M950 410 L1010 320 L1073 410 L1040 436 L1008 408 L978 440Z", "#FFFFFF")
            + path("M0 690 Q300 650 600 680 T1100 640 T1600 630 V900 H0Z", "#3FA7A0") + path("M0 770 Q300 730 600 765 T1130 735 T1600 725 V900 H0Z", "#5FB9B3")
            + rect(1180, 500, 290, 320, "#E4572E", 34) + line("M1270 500 V420 H1380 V500", "#7A2E17", 24)
            + rect(1235, 500, 22, 320, "#B93F1B") + rect(1393, 500, 22, 320, "#B93F1B") + circle(1325, 640, 46, "#FFF6E9") + star(1325, 642, 28, "#E4572E")
            + line("M880 190 q22 -24 44 0 q22 -24 44 0", "#FFFFFF", 10) + line("M1040 130 q18 -20 36 0 q18 -20 36 0", "#FFFFFF", 9))


def care():
    petal = "M1170 640 C1060 560 1060 380 1170 250 C1280 380 1280 560 1170 640Z"
    lotus = "".join(f'<g transform="rotate({a} 1170 640)">{path(petal, c)}</g>' for a, c in (
        (-72, "#F2A7B5"), (72, "#F2A7B5"), (-46, "#F7BFC9"), (46, "#F7BFC9"), (-22, "#FBD7DD"), (22, "#FBD7DD"), (0, "#FFF0F2")))
    return (circle(1170, 440, 330, "#FFFFFF", 'opacity=".25"') + lotus
            + '<ellipse cx="1170" cy="690" rx="250" ry="52" fill="#5C6B66"/><ellipse cx="1170" cy="768" rx="320" ry="60" fill="#44524E"/>')


def home():
    tree = rect(1437, 600, 26, 180, "#8A5A3C", 8) + circle(1450, 520, 110, "#4C9F70") + circle(1400, 590, 70, "#6BBF59")
    win = lambda x, y: rect(x, y, 100, 100, "#FFE8A3", 10) + line(f"M{x + 50} {y} v100 M{x} {y + 50} h100", "#FFFFFF", 10)
    return (tree + rect(900, 430, 440, 350, "#FFF6E9") + path("M840 450 L1120 190 L1400 450Z", "#E4572E", 'stroke="#E4572E" stroke-width="24" stroke-linejoin="round"')
            + path("M1120 400 c-76 -48 -70 -104 -30 -104 q22 0 30 24 q8 -24 30 -24 c40 0 46 56 -30 104Z", "#FFF6E9")
            + win(940, 500) + win(1200, 500) + rect(1068, 570, 106, 210, "#2E6F8E", 12) + circle(1150, 680, 9, "#FFD166")
            + rect(0, 776, 1600, 140, "#6BBF59") + circle(850, 770, 50, "#4C9F70") + circle(905, 785, 36, "#6BBF59"))


def movie():
    corn = "".join(circle(x, y, r, c) for x, y, r, c in (
        (960, 350, 62, "#FFE8A3"), (1050, 300, 72, "#FFF3CF"), (1150, 330, 66, "#FFE8A3"), (1235, 350, 60, "#FFF3CF"),
        (1000, 400, 60, "#FFF3CF"), (1100, 395, 70, "#FFE8A3"), (1195, 405, 60, "#FFF3CF"), (1100, 235, 52, "#FFE8A3"), (1300, 215, 34, "#FFF3CF")))
    stripes = "".join(path(f"M{900 + i * 80} 420 h40 l{(3 - i) * 8 - 12} 380 h-36Z", "#E63956") for i in range(5))
    ticket = ('<g transform="rotate(14 1390 600)">' + path(
        "M1270 520 h260 v55 a28 28 0 0 0 0 56 v55 h-260 v-55 a28 28 0 0 0 0 -56Z", "#FFD166")
        + star(1380, 604, 46, "#E09F1F") + line("M1468 540 v16 M1468 586 v16 M1468 632 v16", "#E09F1F", 8) + "</g>")
    return corn + path("M890 420 H1290 L1250 800 H930Z", "#FFF6E9") + stripes + ticket


def fine():
    plate = circle(1180, 610, 300, "#EDE3D1") + circle(1180, 610, 232, "#FFFFFF") + circle(1180, 610, 232, "#EDE3D1", 'opacity=".35"')
    cloche = (path("M960 590 A220 220 0 0 1 1400 590Z", "#C9A45C") + path("M995 560 A190 190 0 0 1 1110 420", extra='stroke="#F1DCA7" stroke-width="18" stroke-linecap="round" fill="none"')
              + rect(930, 585, 500, 34, "#B08D47", 17) + circle(1180, 352, 32, "#B08D47"))
    fork = line("M800 380 v420 M770 380 v110 q30 40 60 0 v-110", "#EDE3D1", 18)
    knife = path("M1560 380 q48 120 0 240 v180", extra='stroke="#EDE3D1" stroke-width="22" stroke-linecap="round" fill="none"')
    stars = star(1080, 190, 40, "#F1C96B") + star(1180, 160, 48, "#F1C96B") + star(1280, 190, 40, "#F1C96B")
    return plate + cloche + fork + knife + stars


# file name, two lines of text, background, text colour, drawing
COVERS = [
    ("new-year", "ส่งท้ายปี", "ฉลองปีใหม่", "#1F2A5A", "#FFE9B8", new_year),
    ("bogo", "มาคู่", "คุ้มกว่า", "#F6C28B", "#4A2C1D", pair),
    ("cool-drinks", "ดับร้อน", "ให้ชื่นใจ", "#8ED1DC", "#0F4450", iced),
    ("feast", "ล้อมวง", "กินให้อิ่ม", "#8C2F2B", "#FFE3C2", feast),
    ("points", "มีแต้ม", "แลกให้คุ้ม", "#4B3B8F", "#FFE9B8", points),
    ("travel", "เก็บกระเป๋า", "ออกเดินทาง", "#A9DCE3", "#12474C", travel),
    ("self-care", "พักบ้าง", "ดูแลตัวเอง", "#BFD8C8", "#25443A", care),
    ("home-family", "บ้านน่าอยู่", "ทั้งครอบครัว", "#BFE3F2", "#17445A", home),
    ("movies", "วันหยุดนี้", "ดูหนังกัน", "#23233B", "#FFE9B8", movie),
    ("fine-dining", "อร่อยระดับ", "ดาวมิชลิน", "#2E1F1A", "#F1DCA7", fine),
]


def page(one, two, bg, ink, art):
    fonts = "".join(
        f'@font-face{{font-family:A;src:url("{(FONTS / f"anuphan-{s}-wght-normal.woff2").as_uri()}");font-weight:100 700;unicode-range:{r}}}'
        for s, r in (("thai", "U+0E01-0E5B,U+200C-200D,U+25CC"), ("latin", "U+0000-00FF")))
    return f"""<!doctype html><meta charset="utf-8"><style>{fonts}
body{{margin:0;width:{W}px;height:{H}px;overflow:hidden;background:{bg};color:{ink};font-family:A;position:relative}}
svg{{position:absolute;inset:0}} p{{margin:0;position:absolute;left:96px;top:270px;font-size:132px;line-height:1.35;font-weight:700;white-space:nowrap}}
small{{position:absolute;left:100px;bottom:56px;font-size:30px;font-weight:500}}</style>
<svg width="{W}" height="{H}" viewBox="0 0 {W} {H}">{art()}</svg><p>{one}<br>{two}</p><small>ภาพตัวอย่าง</small>"""


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    tmp = Path(tempfile.mkdtemp())
    try:
        for name, one, two, bg, ink, art in COVERS:
            src, png = tmp / f"{name}.html", tmp / f"{name}.png"
            src.write_text(page(one, two, bg, ink, art), encoding="utf-8")
            subprocess.run(
                [chrome(), "--headless=new", "--disable-gpu", "--hide-scrollbars", "--force-device-scale-factor=1",
                 "--allow-file-access-from-files", "--virtual-time-budget=3000", f"--window-size={W},{H}", f"--screenshot={png}", src.as_uri()],
                check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=60)
            Image.open(png).convert("RGB").crop((0, 0, W, H)).save(OUT / f"{name}.jpg", "JPEG", quality=86, optimize=True)
    finally:
        shutil.rmtree(tmp, ignore_errors=True)
    print(len(COVERS), "covers in", OUT)


if __name__ == "__main__":
    main()
