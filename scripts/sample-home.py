#!/usr/bin/env python3
"""Fill the Homepage with sample shops, campaigns, banners and shelves (UAT / demo only).

Shelves: Most popular, For you, a hand-picked one, ending soon, upcoming.

Run on the server from the platform folder (reads ADMIN_TOKEN and API_DOMAIN from .env):

    python3 scripts/sample-home.py            # add the samples
    python3 scripts/sample-home.py --remove   # take them off again

The ids it creates are kept in scripts/.sample-home.json so --remove takes off
only these. Campaigns cannot be deleted through the API: they are closed, which
hides them from the Homepage. Images come from picsum.photos (random photos).
"""
import datetime as dt
import json
import os
import sys
import urllib.error
import urllib.request

sys.stdout.reconfigure(encoding="utf-8")  # Thai output on any console

HERE = os.path.dirname(os.path.abspath(__file__))
STATE = os.path.join(HERE, ".sample-home.json")
ENV = os.path.join(HERE, "..", ".env")


def env(name):
    with open(ENV, encoding="utf-8") as f:
        for line in f:
            if line.startswith(name + "="):
                return line.split("=", 1)[1].strip().strip('"').strip("'")
    return ""


TOKEN = env("ADMIN_TOKEN")
BASE = os.environ.get("API_BASE") or f"https://{env('API_DOMAIN')}"
if not TOKEN:
    sys.exit("ADMIN_TOKEN ไม่มีใน .env (ต้องตั้งไว้ก่อน สคริปต์นี้ใช้เรียก Admin API)")


def call(method, path, body=None):
    req = urllib.request.Request(
        f"{BASE}/v1/admin{path}",
        method=method,
        data=json.dumps(body if body is not None else {}).encode() if method != "GET" else None,
        headers={"Content-Type": "application/json", "Authorization": "Bearer " + TOKEN},
    )
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            return json.loads(r.read() or b"null")
    except urllib.error.HTTPError as e:
        msg = e.read().decode(errors="replace")
        if e.code == 404 and path == "/home":
            sys.exit("API ยังไม่มีหน้า Homepage: git pull + docker compose up -d --build ก่อน")
        sys.exit(f"{method} {path} -> {e.code} {msg}")
    except urllib.error.URLError as e:
        sys.exit(f"เชื่อมต่อ {BASE} ไม่ได้: {e.reason}")


now = dt.datetime.now(dt.timezone.utc).replace(second=0, microsecond=0)
iso = lambda d: d.isoformat().replace("+00:00", "Z")
hours = lambda n: iso(now + dt.timedelta(hours=n))
img = lambda seed, w=800, h=450: f"https://picsum.photos/seed/{seed}/{w}/{h}"

# (key, shop slug, shop name, title, description, seats, opens in h, closes in h, code settings + category)
CAMPAIGNS = [
    ("coffee", "sample-cafe", "บ้านกาแฟ", "กาแฟฟรี 1 แก้ว",
     "รับกาแฟเมนูใดก็ได้ฟรี 1 แก้ว (ไซซ์ปกติ)\nใช้ได้ทุกสาขา 1 สิทธิ์ต่อ 1 บัญชี LINE", 200, -2, 24 * 7,
     {"codeMode": "random", "codePrefix": "CAFE", "codeLength": 8, "codeDisplay": "all", "category": "drink"}),
    ("cake", "sample-bakery", "ขนมอบแม่มาลี", "ลด 50% เค้กทุกชิ้น",
     "แสดงรหัสที่แคชเชียร์ ลด 50% เค้กชิ้น (ไม่รวมเค้กปอนด์)", 150, -5, 24 * 5,
     {"codeMode": "shared", "sharedCode": "CAKE50", "codeDisplay": "text", "category": "dessert"}),
    ("shabu", "sample-shabu", "ชาบูหม้อร้อน", "ลด 100 บาท เมื่อทานครบ 500",
     "ใช้ได้ทุกวัน ยกเว้นวันหยุดนักขัตฤกษ์ 1 ใบต่อโต๊ะ", 300, -24, 40,
     {"codeMode": "random", "codeLength": 10, "codeDisplay": "barcode", "category": "food"}),
    ("spa", "sample-spa", "ใบไม้สปา", "นวดไทยฟรี 30 นาที",
     "จองล่วงหน้าทาง LINE OA ของร้านก่อนเข้าใช้บริการ", 20, -1, 24 * 3,
     {"codeMode": "random", "codePrefix": "SPA", "codeLength": 6, "codeDisplay": "qr", "category": "beauty"}),
    ("tea", "sample-tea", "ชานมไข่มุกดี", "ซื้อ 1 แถม 1 ชานมไข่มุก",
     "เปิดรับสิทธิ์พรุ่งนี้ จำนวนจำกัด", 500, 20, 24 * 4,
     {"codeMode": "random", "codePrefix": "TEA", "codeLength": 8, "codeDisplay": "all", "category": "drink"}),
    ("fashion", "sample-fashion", "ร้านเสื้อยืดสบาย", "ส่วนลด 20% ทั้งร้าน",
     "ไม่มีขั้นต่ำ ใช้ร่วมกับโปรโมชันอื่นไม่ได้", 100, 72, 24 * 10,
     {"codeMode": "random", "codeLength": 8, "codeDisplay": "all", "category": "fashion"}),
]


def add():
    if os.path.exists(STATE):
        sys.exit("มีตัวอย่างอยู่แล้ว รัน --remove ก่อนถ้าจะใส่ใหม่")
    call("GET", "/home")  # fails early if the Homepage is not deployed yet
    ids = {"campaigns": {}, "banners": [], "shelves": []}
    for key, slug, shop, title, desc, seats, opens, closes, codes in CAMPAIGNS:
        r = call("POST", "/campaigns", {
            "workspaceSlug": slug, "workspaceName": shop, "title": title, "description": desc,
            "imageUrl": img(f"liff-{key}"), "capacity": seats,
            "opensAt": hours(opens), "closesAt": hours(closes), "status": "open", "showOnHome": True,
            **codes,
        })
        ids["campaigns"][key] = {"id": r["id"], "workspaceId": r["workspaceId"]}
        print(f"แคมเปญ  {shop}: {title}")
    c = lambda k: ids["campaigns"][k]["id"]

    for title, seed, link, sort in [
        ("กาแฟฟรีทุกสาขา", "banner-coffee", c("coffee"), 1),
        ("ชาบูลด 100 ใกล้หมดเวลา", "banner-shabu", c("shabu"), 2),
        ("ยินดีต้อนรับ", "banner-welcome", "", 3),
    ]:
        r = call("POST", "/home/banners", {"title": title, "imageUrl": img(seed, 1200, 600), "campaignId": link, "sort": sort})
        ids["banners"].append(r["id"])
        print(f"แบนเนอร์ {title}")

    for title, kind, picked, sort in [
        ("ยอดนิยม", "popular", None, 1),
        ("แนะนำสำหรับคุณ", "for_you", None, 2),  # shows once the person has opened a campaign
        ("คัดมาให้คุณ", "manual", [c("cake"), c("spa"), c("coffee")], 3),
        ("ใกล้หมดเวลา", "ending_soon", None, 4),
        ("เร็วๆ นี้", "upcoming", None, 5),
    ]:
        body = {"title": title, "kind": kind, "sort": sort}
        if picked:
            body["campaignIds"] = picked
        r = call("POST", "/home/shelves", body)
        ids["shelves"].append(r["id"])
        print(f"Shelf    {title}")

    with open(STATE, "w", encoding="utf-8") as f:
        json.dump(ids, f, indent=2)
    print(f"\nเสร็จ เปิด LIFF โดยไม่ใส่ ?c= เพื่อดูหน้า Homepage (เห็นผลภายใน 15 วินาที)")


def remove():
    if not os.path.exists(STATE):
        sys.exit("ไม่พบ scripts/.sample-home.json (ยังไม่ได้ใส่ตัวอย่าง หรือลบไปแล้ว)")
    with open(STATE, encoding="utf-8") as f:
        ids = json.load(f)
    for b in ids["banners"]:
        call("DELETE", f"/home/banners/{b}")
    for s in ids["shelves"]:
        call("DELETE", f"/home/shelves/{s}")
    for key, c in ids["campaigns"].items():
        call("PATCH", f"/workspaces/{c['workspaceId']}/campaigns/{c['id']}", {"status": "closed"})
    os.remove(STATE)
    print("เอาตัวอย่างออกแล้ว (แบนเนอร์และ Shelf ถูกลบ แคมเปญถูกปิด)")


if __name__ == "__main__":
    remove() if "--remove" in sys.argv else add()
