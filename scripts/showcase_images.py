"""Pictures for the showcase data (apps/api/internal/httpapi/showcase).

Each campaign and banner in showcase.json has an `art`: an emoji, a headline,
a line under it and two colours. They are drawn as HTML and photographed by
headless Chrome (Thai text is laid out by the browser, so vowels and tone
marks sit right), then saved as JPEG next to showcase.json in img/.

Run from the repository root after changing showcase.json:

    python scripts/showcase_images.py

The extra coupons of more.json only (keeps the others):

    python scripts/showcase_images.py --more

The logos, covers and missing coupon pictures of pages.json only:

    python scripts/showcase_images.py --pages

Original graphics only: no brand logos, no pictures taken from other sites.
"""

import html
import json
import os
import shutil
import subprocess
import sys
import tempfile
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from PIL import Image

ROOT = Path(__file__).resolve().parent.parent
DATA = ROOT / "apps/api/internal/httpapi/showcase"
OUT = DATA / "img"

CHROME = [
    os.environ.get("CHROME", ""),
    r"C:\Program Files\Google\Chrome\Application\chrome.exe",
    r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe",
    "/usr/bin/google-chrome",
    "/usr/bin/chromium",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
]

PAGE = """<!doctype html><html><head><meta charset="utf-8"><style>
html,body{{margin:0;width:{w}px;height:{h}px;overflow:hidden}}
body{{background:linear-gradient(135deg,{c1} 0%,{c2} 100%);font-family:"Leelawadee UI","Noto Sans Thai","Tahoma",sans-serif;color:#fff;position:relative}}
.ring{{position:absolute;border-radius:50%;background:rgba(255,255,255,.07)}}
.r1{{width:{r1}px;height:{r1}px;right:-{o1}px;top:-{o1}px}}
.r2{{width:{r2}px;height:{r2}px;left:-{o2}px;bottom:-{o2}px}}
.wrap{{position:absolute;inset:0;display:flex;flex-direction:{dir};align-items:center;justify-content:center;text-align:{align};gap:{gap}px;padding:0 {pad}px}}
.emoji{{flex:0 0 auto;width:{e}px;height:{e}px;border-radius:50%;background:rgba(255,255,255,.16);display:grid;place-items:center;font-size:{ef}px;font-family:"Segoe UI Emoji","Apple Color Emoji","Noto Color Emoji",sans-serif}}
.text{{min-width:0}}
.shop{{font-size:{sf}px;font-weight:600;opacity:.88;letter-spacing:.3px}}
.head{{font-size:{hf}px;font-weight:800;line-height:1.15;margin:{hm}px 0;text-shadow:0 3px 14px rgba(0,0,0,.25)}}
.sub{{display:inline-block;font-size:{bf}px;font-weight:600;background:rgba(0,0,0,.22);padding:{bp}px {bp2}px;border-radius:999px}}
.tag{{position:absolute;right:{tr}px;bottom:{tb}px;font-size:{tf}px;opacity:.6}}
</style></head><body>
<div class="ring r1"></div><div class="ring r2"></div>
<div class="wrap"><div class="emoji">{emoji}</div>
<div class="text"><div class="shop">{shop}</div><div class="head">{head}</div><div class="sub">{sub}</div></div></div>
<div class="tag">ภาพตัวอย่าง</div>
</body></html>"""


def chrome():
    for c in CHROME:
        if c and Path(c).exists():
            return c
    sys.exit("Chrome or Edge not found: set CHROME to its path")


def page(art, shop, w, h):
    # Banners 16:9: picture and words side by side. Coupons 1:1: one above
    # the other, centred.
    banner = w / h >= 1.5
    s = h / 675 if banner else h / 1080
    return PAGE.format(
        w=w, h=h, c1=art["colors"][0], c2=art["colors"][1],
        dir="row" if banner else "column", align="left" if banner else "center",
        r1=int(520 * s), o1=int(160 * s), r2=int(380 * s), o2=int(140 * s),
        # Coupon pictures are seen small (a card on a phone): big words.
        gap=int(48 * s if banner else 36 * s), pad=int(90 * s if banner else 80 * s),
        e=int(240 * s if banner else 300 * s), ef=int(140 * s if banner else 180 * s),
        sf=int(32 * s if banner else 48 * s), hf=int(80 * s if banner else 124 * s), hm=int(14 * s),
        bf=int(32 * s if banner else 50 * s), bp=int(8 * s if banner else 12 * s), bp2=int(22 * s if banner else 30 * s),
        tr=int(28 * s), tb=int(20 * s), tf=int(20 * s),
        emoji=html.escape(art["emoji"]), shop=html.escape(shop),
        head=html.escape(art["headline"]), sub=html.escape(art["sub"]),
    )


def shoot(exe, tmp, name, markup, w, h, out=OUT):
    src = tmp / (name + ".html")
    png = tmp / (name + ".png")
    src.write_text(markup, encoding="utf-8")
    subprocess.run(
        [exe, "--headless=new", "--disable-gpu", "--hide-scrollbars", "--force-device-scale-factor=1",
         f"--window-size={w},{h}", f"--screenshot={png}", src.as_uri()],
        check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=60,
    )
    Image.open(png).convert("RGB").crop((0, 0, w, h)).save(out / (name + ".jpg"), "JPEG", quality=84, optimize=True)


def more():
    """Only the coupons of more.json (api -demo-more), next to the others."""
    data = json.loads((DATA / "showcase.json").read_text(encoding="utf-8"))
    names = {s["slug"]: s["name"].split(" (")[0] for s in data["shops"]}
    names.update({s["slug"]: s["name"] for s in json.loads((DATA / "pages.json").read_text(encoding="utf-8"))["shops"] if "name" in s})
    extra = json.loads((DATA / "more.json").read_text(encoding="utf-8"))
    exe = chrome()
    OUT.mkdir(parents=True, exist_ok=True)
    tmp = Path(tempfile.mkdtemp())
    try:
        for c in extra["coupons"]:
            shoot(exe, tmp, c["key"], page(c["art"], names.get(c["shop"], ""), 1080, 1080), 1080, 1080)
    finally:
        shutil.rmtree(tmp, ignore_errors=True)
    print(len(extra["coupons"]), "pictures in", OUT)


FACE = """<!doctype html><html><head><meta charset="utf-8"><style>
html,body{{margin:0;width:{w}px;height:{h}px;overflow:hidden}}
body{{background:linear-gradient(135deg,{c1} 0%,{c2} 100%);position:relative;font-family:"Segoe UI Emoji","Apple Color Emoji","Noto Color Emoji",sans-serif}}
.ring{{position:absolute;border-radius:50%;background:rgba(255,255,255,.09)}}
span{{position:absolute;transform:translate(-50%,-50%) rotate(var(--a));filter:drop-shadow(0 8px 18px rgba(0,0,0,.28));line-height:1}}
.tag{{position:absolute;right:28px;top:20px;font:20px "Leelawadee UI","Noto Sans Thai",sans-serif;color:#fff;opacity:.6}}
</style></head><body>{body}</body></html>"""


def face(shop, cover):
    """A shop's cover (16:9: its emojis in a row; the page puts the logo over
    the bottom left) or its logo (1:1, seen round: the first emoji)."""
    icons = list(graphemes(shop["emoji"]))
    if not cover:
        body = f'<div class="ring" style="inset:34px"></div><span style="left:50%;top:51%;font-size:200px;--a:0deg">{icons[0]}</span>'
        return FACE.format(w=400, h=400, c1=shop["colors"][0], c2=shop["colors"][1], body=body)
    body = ('<div class="ring" style="width:620px;height:620px;right:-180px;top:-240px"></div>'
            '<div class="ring" style="width:460px;height:460px;left:-150px;bottom:-200px"></div>')
    for icon, (x, y, size, a) in zip(icons, ((26, 46, 250, -6), (50, 58, 210, 5), (71, 38, 190, -4), (88, 66, 160, 8))):
        body += f'<span style="left:{x}%;top:{y}%;font-size:{size}px;--a:{a}deg">{icon}</span>'
    return FACE.format(w=1280, h=720, c1=shop["colors"][0], c2=shop["colors"][1], body=body + '<div class="tag">ภาพตัวอย่าง</div>')


def graphemes(s):
    """The emojis of a string: joined ones (ZWJ, variation selector) stay whole."""
    out = []
    for ch in s:
        if out and (ch in "\u200d\ufe0f" or out[-1].endswith("\u200d")):
            out[-1] += ch
        else:
            out.append(ch)
    return out


def pages():
    """Only what pages.json names (api -demo-full), into pages/."""
    data = json.loads((DATA / "pages.json").read_text(encoding="utf-8"))
    shops = {s["slug"]: s for s in data["shops"]}
    out = DATA / "pages"
    shutil.rmtree(out, ignore_errors=True)
    out.mkdir()
    exe = chrome()
    tmp = Path(tempfile.mkdtemp())
    jobs = []
    for slug, s in shops.items():
        jobs.append((slug + "-logo", face(s, False), 400, 400))
        jobs.append((slug + "-cover", face(s, True), 1280, 720))
    for c in data["coupons"]:
        s = shops[c["shop"]]
        jobs.append((c["key"], page({**c, "colors": s["colors"]}, s["name"], 1080, 1080), 1080, 1080))
    try:
        with ThreadPoolExecutor(6) as pool:
            list(pool.map(lambda j: shoot(exe, tmp, *j, out), jobs))
    finally:
        shutil.rmtree(tmp, ignore_errors=True)
    print(len(jobs), "pictures in", out)


def main():
    if "--pages" in sys.argv:
        return pages()
    if "--more" in sys.argv:
        return more()
    data = json.loads((DATA / "showcase.json").read_text(encoding="utf-8"))
    exe = chrome()
    if OUT.exists():
        shutil.rmtree(OUT)
    OUT.mkdir(parents=True)
    tmp = Path(tempfile.mkdtemp())
    try:
        names = {}
        for shop in data["shops"]:
            short = shop["name"].split(" (")[0]
            for c in shop["campaigns"]:
                if "art" not in c:  # an M Card picture, downloaded when seeding
                    continue
                names[c["key"]] = short
                shoot(exe, tmp, c["key"], page(c["art"], short, 1080, 1080), 1080, 1080)
        for i, b in enumerate(data["banners"]):
            if "art" not in b:
                continue
            shoot(exe, tmp, f"banner-{i + 1}", page(b["art"], "", 1200, 675), 1200, 675)
    finally:
        shutil.rmtree(tmp, ignore_errors=True)
    print(len(list(OUT.glob("*.jpg"))), "pictures in", OUT)


if __name__ == "__main__":
    main()
