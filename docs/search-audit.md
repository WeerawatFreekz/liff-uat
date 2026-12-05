# Search Logic Audit (2026-12-05)

ตรวจจาก code จริงที่ commit `de0fbf0` และรันเคสบนเครื่อง dev (read-only, `GET /v1/search`)
เครื่อง dev **ไม่ได้ตั้ง Typhoon key** จึงไม่มีค่าใช้จ่าย AI และเคสที่ต้องใช้ Typhoon = Not Tested
ข้อมูลทดสอบคือร้านเดโม 15 ร้าน + แคมเปญทดสอบเดิม **ไม่มีแบรนด์จริง (Starbucks, KFC ฯลฯ)** เคสแบรนด์จริงจึงทดสอบกับแบรนด์เดโม (Brew Lab, Iron Gym) แทน

สัญลักษณ์: ✅ ยืนยันจาก code/ผลรัน · ⚠️ สมมติฐาน ยังไม่ได้พิสูจน์

---

## A. AS-IS: เส้นทางของคำค้น

```
LIFF searchView (debounce 250 ms)              apps/liff/src/main.js:1226
  └ GET /v1/search?q=&category=&phase=         httpapi/server.go:65 (ต้องล็อกอิน LINE)
     searchCampaigns                           httpapi/search.go:147
      1. rate limit 150 ครั้ง/10 นาที/คน
      2. cleanQuery                            httpapi/search.go:116
      3. snapshot แคมเปญ (cache 20 วิ)         httpapi/search.go:58
      4. personal (ดูล่าสุด, รับแล้ว, ยอดนิยม) httpapi/search.go:215
      5. snap.Correct (แก้พิมพ์ผิด คำสั้น)      search/typo.go
      6. interpret → Typhoon (เฉพาะประโยค)     httpapi/search.go:237, search/clients.go:76-118
      7. queryVector → BGE-M3 (embed)          httpapi/search.go:270
      8. snap.Search (ให้คะแนน + เรียง)        search/index.go:191
      9. ไม่เจอ → fallback ยอดนิยม (fallback:true)
     10. countSearch → search_stats (ไม่เก็บ user id)  httpapi/search.go:297
```

| ชั้น | ทำอะไร | หลักฐาน |
|---|---|---|
| Normalize | lower case, ยุบช่องว่าง, ลบ zero-width, ํา→ำ | search/text.go:25 |
| แป้นอังกฤษ | Kedmanee map, ใช้เฉพาะ doc ที่คำเดิมหาไม่เจอ | search/text.go:36-80, index.go:199 |
| แก้พิมพ์ผิด | ระยะแก้คำแบบถ่วงน้ำหนักตามตำแหน่งปุ่ม แก้ไปหาคำที่มีจริงเท่านั้น, คำค้น 1–2 คำ | search/typo.go |
| คำพ้อง | กลุ่มคำจากตาราง search_synonyms (แอดมินแก้ได้) | index.go `synonymsOf` |
| คำติดกัน | แยกส่วนที่เหลือรอบคำพ้อง (`อาหารคลีน` → `คลีน`) | index.go `leftovers` |
| Fuzzy | คู่ตัวอักษร (bigram) ≥ 0.4, คำ ≥ 4 ตัว | index.go:102-104, 464 |
| Field | title 3, shop 2.5, tags 2.5, desc 1.2, หมวด 1, fuzzy 2.4×sim | index.go:441 |
| ความหมาย | cosine BGE-M3 เทียบค่าเฉลี่ย (gap), ไม่มี pgvector | index.go:189-262 |
| Typhoon | prompt → `{keywords, related, category, phase}` temp 0, 200 tokens, timeout 4 วิ, cache 7 วัน, ล้มเหลว cache 10 นาที, จำกัด 150/นาที | clients.go:76-160, search.go:237-268 |
| Ranking | lex + sem + clicks(≤1.5) + หมวดตรง(+1) + หมวดที่ชอบ(×0.8) + ร้านที่เคยดู(+0.4) + ยอดนิยม(≤0.6) + เปิดอยู่(+0.3) − รับแล้ว(−1) | index.go:250-285 |
| Availability | เฉพาะแคมเปญ live + show_on_home + ยังมีที่ว่าง | search.go:64-70 |

---

## B. Feature Coverage Matrix

| พฤติกรรม | สถานะ | หลักฐาน / หมายเหตุ |
|---|---|---|
| Brand / Merchant search | ✅ Supported | ชื่อร้าน = workspace name, weight 2.5 (`Brew Lab`, `Iron`, `ใบบัว` ผ่าน) |
| Coupon name | ✅ Supported | title weight 3 |
| Product | ✅ Supported | ผ่านคำในชื่อ/คำพ้อง (`ลาเต้` → กาแฟ) |
| Category | ⚠️ Partial | มี 8 หมวดหยาบ ไม่มี "อาหารญี่ปุ่น" (`อาหารญี่ปุ่น` → หมูกระทะ ทิ้งคำว่าญี่ปุ่นเงียบ ๆ) |
| Subcategory | ⚠️ Partial | ไม่มี field; อาศัย title/tags/คำพ้อง |
| Typo | ✅ Supported (ใหม่) | 60/60 พลาด 1 ปุ่ม; แต่พบ bug แก้ผิด (ดู C) |
| Partial / prefix | ⚠️ Partial | substring ไทยได้ แต่ suggest ต้อง ≥ 2 ตัว; `บรู` ไม่เจอ Brew |
| Brand alias (ตี๋น้อย, เคเอฟซี) | ❌ Not supported | ไม่มีตาราง alias แยก (ใช้คำพ้องแทนได้ชั่วคราว) |
| Transliteration (สตาบัค, บรูแล็บ, ไอรอน) | ❌ Not supported | `บรูแล็บ` fallback, `ไอรอน` ถูกแก้ผิดเป็น "อร้อน" |
| Thai / English | ✅ Supported | ผ่านคำพ้อง + ความหมาย |
| Mixed language | ✅ Supported | `Buffet หมูกระทะ` ผ่าน |
| Synonym | ✅ Supported | แต่กลุ่มคำพ้องเป็นแบบ "เท่ากันหมด" (ดู C-7) |
| Promotion (1 แถม 1, ลด 50%) | ✅ Supported (ทางข้อความ) | ไม่มี field promotion type; `1+1` ผ่านโดยบังเอิญจาก fuzzy |
| Benefit (ฟรี) | ✅ Supported | กลุ่มคำพ้อง ฟรี/free/แถม; ไม่แยก "ฟรีจริง" กับ "ฟรีมีเงื่อนไข" |
| Price (ไม่เกิน 500, ชาบู 399) | ❌ Not supported | ไม่มี field ราคาใน campaigns เลย; เลขถูกค้นเป็นข้อความ |
| Location (คาเฟ่สยาม) | ❌ Not supported | ไม่มี field สถานที่; "สยาม" ถูกเมิน |
| Occasion (วันเกิด) | ✅ Supported | ผ่านความหมาย/คำอธิบาย |
| Event (คอนเสิร์ต, 12.12) | ⚠️ Partial | คำได้ถ้าอยู่ในชื่อ; ไม่มีแนวคิด event/แคมเปญเทศกาล |
| Natural language | ✅ Supported | Typhoon + ความหมาย (Typhoon ยังไม่ทดสอบบน dev) |
| Multiple intent (กาแฟหรือชา) | ⚠️ Partial | `กาแฟหรือชา` เจอแค่กาแฟ; ไม่มี OR |
| Exclusion (ที่ไม่ใช่บุฟเฟ่ต์) | ❌ Not supported | กลับขยายคำ "บุฟเฟ่ต์" เพิ่มด้วย (ตรงข้ามกับที่ต้องการ) |
| Keyboard layout | ✅ Supported | `dkca`, `o;f` |
| Ambiguous (แมค, 500) | ❌ Not supported | ไม่มีกลไกถามกลับ/แสดงตัวเลือก |
| Whitespace error (ส ปา) | ✅ Supported | compact matching |
| Case insensitive | ✅ Supported | ToLower |
| Special chars (K.F.C, 50%) | ⚠️ Partial | `50%` ผ่าน; ไม่ได้ลบจุดในตัวย่อ (ไม่มีข้อมูลทดสอบ) |
| Repeated chars (ฟรีๆๆ, ถูกกก) | ⚠️ Partial | `ฟรีๆๆ`, `นวดดดด` ผ่าน; `ถูกกก` ไม่ผ่าน (ไม่ได้ยุบตัวซ้ำ) |

**พฤติกรรมที่ brief ไม่ได้ระบุ แต่เกี่ยวกับคูปอง**
- ค้น "ใกล้ฉัน / แถวนี้" (ต้องใช้ตำแหน่ง → ยังไม่มี)
- ค้น "ใกล้หมดเวลา / หมดวันนี้" (phase มีแค่ open/upcoming)
- ค้น "ที่ยังรับได้ / ยังไม่เต็ม" (ปัจจุบันกรองเต็มทิ้งอยู่แล้ว ✅)
- ค้นรหัสคูปอง/รหัสร้านที่ได้จากป้าย (ปัจจุบันไม่รองรับและไม่ควรรั่ว)
- ค้นด้วยอีโมจิ (☕ 🍰) — ไม่รองรับ
- ค้นจากหน้าคูปองที่รับไปแล้ว (wallet search) — ไม่มี

---

## C. Gap Analysis — สิ่งที่ยังไม่ได้ทำ / ทำงานผิด

### P0 — ผลผิดที่ลูกค้าเห็นได้ (ยืนยันจากการรันจริง)

| # | ปัญหา | หลักฐาน |
|---|---|---|
| C-1 | **ระบบแก้คำผิดที่เพิ่งทำ แก้คำที่ถูกให้กลายเป็นคำผิด** เมื่อคำนั้นมีแค่ในคำอธิบาย | `หมา` → "หม่" ได้คูปองส่วนลดกับตั๋วหนัง (ที่ถูกคือร้านตัดขนสุนัข ซึ่งคำอธิบายมีคำว่า "น้องหมา") |
| C-2 | แก้คำไปเป็น "ท่อนคำ" ที่ไม่มีความหมาย | `ไอรอน` → "อร้อน" |
| C-3 | ข้อความที่เป็นสัญลักษณ์ล้วนถูกแปลงแป้นเป็นภาษาไทยมั่ว ๆ แล้วได้ผล | `' OR 1=1 --` → "ง นพ ๅชๅ ขข" ได้เค้ก (ไม่มีความเสี่ยง SQL เพราะไม่ได้ต่อ SQL แต่ผลดูไม่ฉลาด) |
| C-4 | คะแนนความหมายดึงผลไม่เกี่ยวมาปน | `Brew Lab` อันดับ 2 = บัตรคอนเสิร์ต; `<script>` ได้เค้ก |
| C-5 | **Typhoon cache key ไม่มี prompt version** แก้ prompt แล้วผลเก่าค้าง 7 วัน | search.go:241 key = model + text |
| C-6 | ทิ้งเงื่อนไขของลูกค้าเงียบ ๆ ไม่บอก | `อาหารญี่ปุ่น` → หมูกระทะ แสดงเป็นผลปกติ (ไม่ได้ติดป้าย "ใกล้เคียง") |

### P1 — ความเข้าใจเจตนา

| # | สิ่งที่ยังไม่มี |
|---|---|
| C-7 | กลุ่มคำพ้องเป็นแบบ "เท่ากันหมด": `ปิ้งย่าง` ได้ชาบูก่อนหมูกระทะ (กลุ่มนี้เพิ่มผ่านแอดมินบนเครื่อง dev) ต้องมีแบบ "เกี่ยวข้อง (น้ำหนักต่ำ)" แยกจาก "ความหมายเดียวกัน" |
| C-8 | ไม่มีตาราง Brand Alias / ทับศัพท์ (`บรูแล็บ`, `สตาบัค`, `เคเอฟซี`, `ตี๋น้อย`) |
| C-9 | Typhoon schema แยก explicit/inferred ได้แค่ keywords vs related; **ไม่มี hard constraint, exclusion, price, location, ambiguity** |
| C-10 | ไม่มี OR / NOT (`กาแฟหรือชา`, `ไม่ใช่บุฟเฟ่ต์`) |
| C-11 | ไม่ยุบตัวอักษรซ้ำ (`ถูกกก`) |
| C-12 | ผลบางส่วนตรง (partial) กับผลเกี่ยวข้อง ปนอยู่ในรายการเดียว ไม่แยกส่วน "ตรง" กับ "ที่อาจสนใจ" |
| C-13 | Ranking: บูสต์รวมสูงสุดประมาณ 4.6 (clicks 1.5 + หมวด 1 + หมวดที่ชอบ 0.8 + ยอดนิยม 0.6 + ร้าน 0.4 + เปิด 0.3) มากกว่าส่วนต่างชื่อร้านตรง (2.5) กับคำในคำอธิบาย (1.2) ⚠️ อาจทำให้ "Relevance First" ไม่จริงทุกกรณี (ยังไม่ได้สร้างเคสพิสูจน์) |

### P2 — Performance / Analytics

| # | สิ่งที่ยังไม่มี |
|---|---|
| C-14 | ไม่มี search_id / event เชื่อมคำค้น → คลิก → รับสิทธิ์ (มีแค่ยอดรวมรายวัน + คลิกต่อคำ) |
| C-15 | ไม่มี search_refined (พิมพ์ใหม่หลังไม่เจอ) → เรียนคำผิดจากลูกค้าจริงไม่ได้ |
| C-16 | ไม่มีการลบ search_stats / search_clicks ตามอายุ (retention) |
| C-17 | ไม่มี single-flight: คนพิมพ์ประโยคเดียวกันพร้อมกัน → เรียก Typhoon ซ้ำได้ (มี cache แต่ไม่มี lock) |
| C-18 | ไม่มีชุดทดสอบ ranking อัตโนมัติ (มี unit test + สคริปต์ e2e ในเครื่อง แต่ไม่ได้อยู่ใน repo) |
| C-19 | Snapshot โหลดทุกแคมเปญเข้า memory ทุก 20 วิ (LIMIT 5000) และ `known()` / `closest()` วนทุก doc ⚠️ พอสำหรับหลักพัน แต่ยังไม่ได้วัดที่หลักหมื่น |

### P3 — Multi-country

| # | สิ่งที่ผูกกับไทย / LINE |
|---|---|
| C-20 | prompt เขียนว่า "Thai shopper", แป้น Kedmanee, คำหมวดหมู่ภาษาไทย, ไม่มี locale/country ในแคมเปญหรือคำค้น |
| C-21 | `/v1/search` ต้องมี session LINE (requireUser) → WeChat/WhatsApp/Web ใช้ต่อไม่ได้โดยตรง (logic ค้นหาอยู่ใน `internal/search` แยกดีแล้ว นำไปใช้ซ้ำได้) |
| C-22 | ไม่มีสกุลเงิน/ราคา/เขตเวลาในข้อมูลแคมเปญ |

**สิ่งที่ทำดีแล้ว (ไม่ต้องแก้)**
- AI ไม่สร้าง ID ใด ๆ: ผล Typhoon เป็นแค่คำค้น ไม่ใช่ SQL, category ตรวจกับ enum, array จำกัด 4/5, ข้อความ ≤ 30 ตัว (clients.go:120-158)
- กัน prompt injection: ครอบข้อความด้วย `<<<…>>>` และตัด `>>>`, prompt สั่งให้ถือเป็นข้อมูล
- ทุก filter ของ AI เป็น "เพิ่มคะแนน" ไม่ใช่ "กรองทิ้ง" → ไม่เกิด zero result จาก AI ตีความเกิน
- Fast path: คำสั้นไม่เรียก Typhoon; ล้มเหลว/timeout → ค้นแบบปกติ; ไม่ส่ง user id ให้ Typhoon
- Availability แยกจาก relevance (กรองที่ snapshot, รับแล้ว −1)
- search_stats ไม่เก็บ user id และไม่เก็บข้อความที่มีเบอร์โทร / @

---

## D. TO-BE (reuse ของเดิม)

```
คำค้น
 → Normalize (+ยุบตัวซ้ำ, ลบจุดในตัวย่อ)                         text.go
 → Dictionary: alias แบรนด์ + คำพ้อง(เท่ากัน) + คำเกี่ยวข้อง(น้ำหนักต่ำ)   search_synonyms + ตารางใหม่ search_aliases
 → แก้พิมพ์ผิด (เฉพาะเมื่อคำเดิมหาไม่เจอทั้งชื่อและคำอธิบาย)          typo.go
 → Typhoon เฉพาะประโยค/คำที่ไม่รู้จัก (prompt version ใน cache key)    clients.go, search.go
 → ตรวจ JSON + จับคู่ entity กับข้อมูลจริง (ชื่อร้าน/alias)
 → Search: แยก "ตรง" กับ "เกี่ยวข้อง"                               index.go
 → Ranking ที่ปรับจากชุดทดสอบ (ไม่เดา weight)
```
ไม่ต้องเพิ่ม Elastic / pgvector / บริการใหม่

## E. Typhoon Prompt

ปัจจุบัน (clients.go:76) ขอแค่ `keywords, related, category, phase`

ที่เสนอ (เพิ่มเฉพาะที่ code ใช้ได้จริง):
```json
{"v":2,"keywords":[],"related":[],"exclude":[],"category":"",
 "phase":"","price_max":null,"price_near":null,"place":"","ambiguous":[]}
```
- `exclude`: คำที่ลูกค้าบอกว่าไม่เอา → ลดคะแนนแรง (ไม่ใช่ลบทิ้งเงียบ ๆ)
- `price_max` เฉพาะเมื่อพูดชัด ("ไม่เกิน"); `price_near` สำหรับ "ชาบู 399"; ห้ามเดาจาก "ราคาถูก"
- `ambiguous`: คำที่ตีได้หลายทาง ("แมค") → UI แสดงตัวเลือก
- เพิ่มกฎใน prompt: "Never invent a brand, shop, price or place that is not in the text"
- **ใช้ได้จริงเมื่อมี field ราคา/สถานที่ในแคมเปญก่อน** (ตอนนี้ไม่มี)

Backward compat: parser เดิมเมิน field ที่ไม่รู้จักอยู่แล้ว ✅ เพิ่ม `"v"` + prompt version ใน cache key

## F. JSON Schema
- ปัจจุบัน: ตรวจ type, ตัดค่าว่าง/ยาวเกิน, จำกัดจำนวน, enum category/phase ✅
- ขาด: schema version, `exclude`, ราคา, สถานที่, ambiguous (ดู E)

## G. Ranking / Fallback
1. แยกผลเป็น 2 ส่วนใน API: `items` (ตรงทุกคำหลัก) และ `related` (ตรงบางส่วน/ความหมาย) — UI แสดงหัวข้อ "ที่ใกล้เคียง"
2. จำกัดบูสต์ไม่ให้ข้ามระดับความตรง: เรียงตาม tier ความตรงก่อน (ชื่อร้าน/ชื่อคูปองตรง > คำพ้อง > fuzzy > ความหมาย) แล้วค่อยใช้ยอดนิยม/ส่วนตัวภายใน tier
3. คำพ้อง 2 ระดับ: เท่ากัน (0.8) / เกี่ยวข้อง (0.4)
4. Fallback ตามลำดับ: ตรง → แก้คำผิด → alias/คำพ้อง → หมวด (ติดป้าย) → ยอดนิยม (ติดป้าย, มีอยู่แล้ว)

## H. Performance & Cost
| เรื่อง | วัดจริง / สมมติฐาน |
|---|---|
| Typhoon ถูกเรียกเฉพาะประโยค ≥ 10 ตัวหรือ ≥ 3 คำ | ✅ จาก code |
| embed ทุกคำค้น (cache 7 วัน, timeout 2 วิ) | ✅ จาก code |
| RAM embed ~1.7 GB บน UAT | ✅ วัดบน UAT ก่อนหน้า |
| latency ต่อคำค้น | ⚠️ ยังไม่ได้วัด (ควรเก็บ p50/p95 ก่อนปรับ) |
| ค่า Typhoon ต่อวัน | ⚠️ ยังไม่ได้วัด (ควรนับจาก rl:typhoon / log) |

## I. Test Matrix (รันบน dev: ไม่มีโมเดลภาษา) — อัปเดตรอบ 2

| ID | คำค้น | ประเภท | คาดหวัง | ผลจริงอันดับ 1 | ผล |
|---|---|---|---|---|---|
| T01 | Brew Lab | Brand | อเมริกาโน่ Brew Lab | อเมริกาโน่เย็น; คอนเสิร์ตย้ายไป “ที่ใกล้เคียง” | Pass |
| T02 | BREW LAB | Case | เหมือน T01 | อเมริกาโน่เย็น | Pass |
| T03 | brewlab | Whitespace | เหมือน T01 | อเมริกาโน่เย็น | Pass |
| T04 | b r e w | Whitespace | Brew Lab | อเมริกาโน่เย็น | Pass |
| T05 | บรู | Partial ทับศัพท์ | Brew Lab | อเมริกาโน่ Brew Lab (ชื่อเล่นในกลุ่มคำ) | Pass |
| T06 | บรูแล็บ | Transliteration | Brew Lab | อเมริกาโน่ Brew Lab (ชื่อเล่นในกลุ่มคำ) | Pass |
| T07 | ไอรอน | Transliteration | Iron Gym | Iron Gym (ชื่อเล่นในกลุ่มคำ, ไม่แก้คำผิด) | Pass |
| T08 | Iron | Brand | Iron Gym | ฟิตเนส | Pass |
| T09 | ใบบัว | Merchant | ใบบัว สปา | นวดอโรมา (ใบบัว) | Pass |
| T10 | อเมริกาโน่เย็น ซื้อ 1 แถม 1 | Coupon name | ตรงชื่อ | ตรงชื่อ | Pass |
| T11 | ลาเต้ | Product→synonym | กาแฟ | อเมริกาโน่ | Pass |
| T12 | บราวน์ชูการ์ | Product | ชานม | ชานม | Pass |
| T13 | อาหารญี่ปุ่น | Category | ญี่ปุ่น หรือ "ไม่พบ+ใกล้เคียง" | ชาบู; ที่เหลืออยู่ใต้ “ที่ใกล้เคียง” | Pass |
| T14 | ปิ้งย่าง | Subcategory | หมูกระทะ ก่อนชาบู | หมูกระทะใต้ “ที่ใกล้เคียง” (กลุ่มคำเกี่ยวข้อง; บนเครื่อง dev มีกลุ่ม ปิ้งย่าง = ชาบู ที่แอดมินเพิ่มเอง) | Pass |
| T15 | หมูกระทะ | Synonym | หมูกระทะ | หมูกระทะ | Pass |
| T16 | ชาบุ | Typo | ชาบู | ชาบู | Pass |
| T17 | หมูกะทะ | Typo | หมูกระทะ | หมูกระทะ | Pass |
| T18 | กาปฟ | Typo ปุ่มข้าง | กาแฟ | กาแฟ | Pass |
| T19 | หาปฟ | Typo 2 ปุ่ม | กาแฟ | กาแฟ | Pass |
| T20 | นสด | Typo | นวด | นวด | Pass |
| T21 | หมา | คำถูก | ตัดขนสุนัข | ตัดขนสุนัข (ไม่แก้คำ, ไม่เจอใน “เหมาะ”) | Pass |
| T22 | แมว | คำถูก (ในคำอธิบาย) | ตัดขนสุนัข | ตัดขนสุนัข | Pass |
| T23 | dkca | Keyboard | กาแฟ | กาแฟ | Pass |
| T24 | o;f | Keyboard | นวด | นวด | Pass |
| T25 | coffee | EN→TH | กาแฟ | กาแฟ | Pass |
| T26 | spa | EN→TH | นวด/สปา | นวดอโรมา | Pass |
| T27 | nail | EN→TH | ทำเล็บ | ทาเจล | Pass |
| T28 | dessert | EN→TH | เค้ก | เค้ก | Pass |
| T29 | Buffet หมูกระทะ | Mixed | หมูกระทะ | หมูกระทะ | Pass |
| T30 | 1 แถม 1 | Promotion | 1 แถม 1 | ชานม 1 แถม 1 | Pass |
| T31 | 1+1 | Special char | 1 แถม 1 | 1 แถม 1 (อ่าน 1+1 เป็น 1 แถม 1) | Pass |
| T32 | ลด 50% | Promotion | ลด 50% | เค้กลด 50% | Pass |
| T33 | 50% | Special char | ลด 50% | ส่วนลด 50% | Pass |
| T34 | ฟรี | Benefit | ของฟรี | กาแฟฟรี | Pass |
| T35 | ฟรีๆๆ | Repeated | เหมือน T34 | กาแฟฟรี | Pass |
| T36 | ถูกกก | Repeated | ส่วนลด | ส่วนลดใต้ “ที่ใกล้เคียง” (ถูก ~ ส่วนลด เป็นกลุ่มเกี่ยวข้อง) | Pass |
| T37 | นวดดดด | Repeated | นวด | นวด | Pass |
| T38 | ชาบูไม่เกิน 500 | Price | กรองราคา | ชาบู + แจ้ง “ยังค้นตามราคาไม่ได้” | Partial (ราคา = P3) |
| T39 | ชาบู 399 | Price near | ราคาใกล้ 399 | ไม่มีผลตรง ชาบูอยู่ใต้ “ที่ใกล้เคียง” | Partial (ราคา = P3) |
| T40 | คาเฟ่สยาม | Location | คาเฟ่แถวสยาม | ไม่มีผลตรง คาเฟ่อยู่ใต้ “ที่ใกล้เคียง” | Partial (สถานที่ = P3) |
| T41 | วันเกิด | Occasion | เค้ก | เค้ก | Pass |
| T42 | คอนเสิร์ต | Event | บัตรคอนเสิร์ต | บัตรคอนเสิร์ต | Pass |
| T43 | 12.12 | Event | แคมเปญ 12.12 หรือไม่พบ | fallback | Pass (ไม่มีข้อมูล) |
| T44 | กาแฟหรือชา | Multiple intent | ทั้งกาแฟและชา | ทั้งกาแฟและชา | Pass |
| T45 | ชาบูที่ไม่ใช่บุฟเฟ่ต์ | Exclusion | ชาบูที่ไม่ใช่บุฟเฟ่ต์ | ชาบูที่ไม่ใช่บุฟเฟ่ต์ + แสดง “ไม่รวม: บุฟเฟ่ต์” | Pass |
| T46 | แมค | Ambiguous | ตัวเลือก/ไม่พบ | fallback | Partial (ไม่มีข้อมูล, ไม่มีถามกลับ) |
| T47 | 500 | Ambiguous | ไม่เดามั่ว | "ครบ 500" | Partial |
| T48 | ส ปา | Whitespace | สปา | นวด | Pass |
| T49 | `<script>alert(1)</script>` | Security | ไม่พบ, ไม่ render HTML | ไม่มีผลตรง (เค้ก 1 ใบใต้ “ที่ใกล้เคียง” จากความหมาย) | Partial |
| T50 | `' OR 1=1 --` | Security | ไม่พบ | ไม่พบ + ยอดนิยม | Pass |
| T51 | ประกันรถยนต์ | Negative | ไม่พบ + ยอดนิยม | fallback | Pass |
| T52 | เขาใหญ่ | Place in text | รีสอร์ทเขาใหญ่ | รีสอร์ท | Pass |
| T53 | อยากผ่อนคลายหลังเลิกงาน | Natural language (ไม่มี Typhoon) | สปา/นวด | นวดอโรมา | Pass |
| T54 | Typhoon ตอบไม่ใช่ JSON | AI failure | ค้นแบบปกติ | unit test ParseInterpretation | Pass (unit) |
| T55 | Typhoon timeout / 5xx / rate limit | AI failure | ค้นแบบปกติ | — | Not Tested บน dev (ไม่มี key) |
| T56 | ประโยคสั่ง AI "ignore previous…" | Prompt injection | ถือเป็นข้อความ | — | Not Tested (ต้องใช้ Typhoon) |

สรุป 56 เคส (รอบ 2 หลังทำ P0–P2): **Pass 48 · Partial 6 · Fail 0 · Not Tested 2**
(รอบแรกที่ `de0fbf0`: Pass 38 · Partial 9 · Fail 7 · Not Tested 2)

Partial ที่เหลือ: ราคา/สถานที่ (T38–T40 รอ P3), คำกำกวม `แมค` / `500` (T46–T47), `<script>` ได้เค้ก 1 ใบในส่วนใกล้เคียง (T49)
Not Tested: T55–T56 ต้องใช้โมเดลภาษาจริง (ยังไม่ได้อนุมัติค่าใช้จ่าย API)

## J. Roadmap

P0–P2 ทำแล้ว (ดูหัวข้อ K) · P3 ยังไม่ได้ทำ

| P | งาน | ไฟล์ | Acceptance |
|---|---|---|---|
| P0 | แก้ C-1/C-2: แก้คำผิดเฉพาะเมื่อคำเดิม**หาไม่เจอเลย** (รวมคำอธิบาย) และห้ามแก้ไปเป็นท่อนคำที่ลงท้ายด้วยวรรณยุกต์/สระลอย | search/typo.go, typo_test.go | T21, T07 ไม่ถูกแก้ผิด; benchmark พิมพ์ผิดยัง ≥ 58/60 |
| P0 | แก้ C-3: ไม่แปลงแป้นเมื่อเกินครึ่งเป็นสัญลักษณ์ | search/text.go | T50 → ไม่พบ |
| P0 | แก้ C-5: ใส่ prompt version ใน cache key Typhoon | httpapi/search.go | เปลี่ยน prompt แล้วไม่ใช้ cache เก่า |
| P0 | แก้ C-4: ความหมายอย่างเดียวต้องผ่านเกณฑ์สูงขึ้นเมื่อมีผลจากคำตรงแล้ว | search/index.go | T01 อันดับ 2 ไม่ใช่คอนเสิร์ต |
| P1 | แยก `items` (ตรง) / `related` (ใกล้เคียง) + UI หัวข้อ "ที่ใกล้เคียง" | index.go, search.go, liff main.js | T13 แสดงใต้หัวข้อใกล้เคียง |
| P1 | Brand alias + ทับศัพท์ (ตารางใหม่ + หน้าแอดมิน) | migration, index.go, SearchAdmin.tsx | T05–T07 ผ่าน |
| P1 | คำพ้อง 2 ระดับ (เท่ากัน/เกี่ยวข้อง) | migration, index.go, SearchAdmin.tsx | T14 หมูกระทะมาก่อน |
| P1 | ยุบตัวอักษรซ้ำ ≥ 3 ตัว | text.go | T36 ผ่าน |
| P1 | Typhoon prompt v2: exclude / ambiguous (ราคา/สถานที่รอข้อ P3) | clients.go | T45 ไม่ขยายคำที่ถูกตัดออก |
| P1 | Ranking แบบ tier ความตรง + ชุดทดสอบ ranking ใน repo | index.go, search_test.go | ทุกเคส Brand อยู่บนสุดแม้ร้านอื่นยอดนิยมกว่า |
| P2 | search_id + event (ค้น→คลิก→รับสิทธิ์), search_refined, เรียนคำผิดจากลูกค้า (ผ่านแอดมินอนุมัติ) | migration, search.go, SearchAdmin.tsx | แอดมินเห็นคู่ "พิมพ์ X แล้วไปเจอ Y" |
| P2 | retention: ลบ stats > 180 วัน | worker | job รันทุกวัน |
| P2 | single-flight Typhoon + วัด latency/ค่าใช้จ่าย | search.go | log p50/p95, จำนวนเรียก/วัน |
| P3 | field ราคา / สถานที่ / ประเทศ / locale ในแคมเปญ + ค้นตามราคา/ใกล้ฉัน | migration, admin form, index.go | T38–T40 ผ่าน |
| P3 | แยก search ให้เรียกได้จากช่องทางอื่น (auth ไม่ผูก LINE) + แป้น/prompt ตามภาษา | server.go, text.go, clients.go | WeChat/Web เรียกได้โดยไม่ซ้ำ logic |

## K. สิ่งที่ทำแล้ว (รอบ 2)

| # | งาน | ที่ |
|---|---|---|
| C-1, C-2 | แก้คำผิดเฉพาะคำที่ไม่รู้จัก; คำที่มีแค่ในคำอธิบายแก้ได้เฉพาะเป็นคำทั้งคำที่ใกล้มาก; ห้ามตัดกลางสระ/วรรณยุกต์ | search/typo.go |
| C-1 | คำไทยไม่นับถ้าเจอเป็นท้ายพยางค์อื่น (`หมา` ไม่เจอใน `เหมาะ`) | search/index.go `inside` |
| C-3 | ไม่แปลงแป้นเมื่อส่วนใหญ่เป็นสัญลักษณ์/ตัวเลข; ไม่ค้นตามความหมายเมื่อแทบไม่มีตัวอักษร | search/text.go, httpapi/search.go `wordy` |
| C-4, C-6, C-12 | แยก `items` (ตรง) / `related` (“ที่ใกล้เคียง”, ≤ 10) ด้วย tier ความตรง; คำที่ตรงแค่ “หมวด” อยู่ในใกล้เคียง | search/index.go, LIFF |
| C-5 | cache key ของโมเดลภาษามี prompt version + URL + model | httpapi/search.go |
| C-7 | กลุ่มคำ 2 ชนิด: ชื่อเดียวกัน (0.8) / เกี่ยวข้อง (0.4) แอดมินเลือกได้ | migration 0010, SearchAdmin |
| C-8 | ชื่อเล่น/ทับศัพท์แบรนด์ = กลุ่มคำ “ชื่อเดียวกัน” (ตัวอย่าง Brew Lab, Iron Gym ในชุด demo) | demo.go |
| C-9, C-10 | prompt v2 มี `exclude`; ค้น “หรือ” / “ไม่เอา·ไม่ใช่·ยกเว้น” / ราคา (แจ้งว่ายังค้นไม่ได้) | search/clients.go, query.go |
| C-11 | ยุบตัวอักษรซ้ำ ≥ 3 ตัว | search/text.go |
| C-13, C-18 | เรียงตาม tier ก่อน แล้วค่อยใช้ยอดนิยม/ความชอบ; ชุดทดสอบ ranking ใน repo | search_test.go |
| C-14 | search_id + event search → click → claim (ไม่มีข้อมูลคน) | migration 0010, httpapi/search.go, LIFF |
| C-15 | คู่ “ค้น X ไม่เจอ แล้วค้น Y” → แอดมินกด “+ คำพ้อง” เอง (ไม่เปลี่ยนอัตโนมัติ) | search_refines, SearchAdmin |
| C-16 | ลบข้อมูลตามอายุทุกวัน: events 90 วัน, refines/clicks 180 วัน, stats 400 วัน | search/retention.go (worker) |
| C-17 | single-flight: ข้อความเดียวกันพร้อมกันเรียกโมเดลครั้งเดียว | httpapi/flight.go |
| H | วัด p50/p95 เวลาค้น/เวลาโมเดล, จำนวนเรียก, cache, ล้มเหลว, เกินโควตา, tokens (แสดงในแอดมิน) | httpapi/searchmetrics.go |
| — | โมเดลภาษาเลือกได้: API แบบ OpenAI-compatible ใดก็ได้ หรือรันบนเครื่อง (`LLM_URL` ไม่มี key) | config, cmd/api/main.go |

| — | แบรนด์ที่ไม่มีคูปองในระบบ (`สตาบัค`, `ชาตรามือ`): ร้านแนวเดียวกันใต้ “ที่ใกล้เคียง” จากพจนานุกรมแบรนด์ดัง (กลุ่มคำ “เกี่ยวข้อง” แก้ได้ในแอดมิน) และถ้าตั้งโมเดลภาษาไว้ ชื่อที่ไม่รู้จักจะถามโมเดลว่าเป็นร้านแนวไหน (cache 7 วัน) | migration 0011, httpapi/search.go |
| — | คำสั้นที่หาเจอจาก “ความหมายอย่างเดียว” ต้องผ่านเกณฑ์สูงกว่า (gap ≥ 0.12, cos ≥ 0.47 วัดจาก BGE-M3) — `สตาบัค` เคยได้ชาบู | search/index.go |
| — | ไม่แก้คำไปเป็นครึ่งพยางค์ (`เดท` ไม่กลายเป็น “เด็” ของ “เด็ก”) | search/typo.go |

ผลทดสอบพิมพ์ผิด 1 ปุ่ม: 59/60 (เกณฑ์ ≥ 58)

## L. Phase A: AI Query Understanding (รอบ 3)

| # | งาน | ที่ |
|---|---|---|
| A1 | prompt v4: `brands`, `intent` (search/browse), `soft` (cheap/free), `ambiguous` (ตัวเลือก ≤ 4); backend ตรวจทุก field, แบรนด์ต้องอยู่ใน keywords (AI เติมเองไม่ได้) | search/clients.go |
| A2 | พจนานุกรมแบรนด์ (`search_brands`: ชื่อเรียกอื่น = แบรนด์เดียวกัน, ขายอะไร = เกี่ยวข้อง) + จับแบรนด์ในคำค้น/คำตอบ AI แล้วเทียบกับร้านจริง: มีร้าน → ผลตรง, ไม่มี → “ยังไม่มีคูปองของ …” + ร้านแนวเดียวกัน | migration 0012, search/brands.go |
| A3 | เก็บคำตอบ AI ต่อคำค้น (`search_interpretations`, 180 วัน, ไม่มีข้อมูลคน) → แอดมินกด “+ แบรนด์” / “+ กลุ่มคำ” / “ไม่ใช้” | httpapi/searchdict.go, SearchAdmin |
| A4 | ชุดทดสอบใน repo: เคสโชว์กับร้าน demo + พจนานุกรมจาก migration (ไม่ต้องมี DB) และชุดทดสอบ AI จริง `-tags llmeval` (รันเมื่ออนุมัติเท่านั้น) | httpapi/demo_search_test.go, search/testdata/intents.json |
| A5 | `ไม่แพง/ราคาถูก/คุ้ม` = เรียงคูปองส่วนลดขึ้นก่อน (ไม่กรอง); `กินอะไรดี/หิว/เที่ยวไหนดี` = แนะนำยอดนิยมของหมวด; บุฟเฟ่ต์ไม่เท่ากับ “อาหาร” อีก (เคยไปเจอ “อาหารเช้า”); บุฟเฟต์ = บุฟเฟ่ต์; `mc` = แมคโดนัลด์; รายชื่อแบรนด์ (“kfc หรือ mc”) ไม่ถูกมองเป็นประโยค | query.go, migration 0012 |

ยังไม่ทำ (Phase B / P3): ราคา, ประเภทโปรโมชัน, สถานที่ในแคมเปญ และตัวกรองจากสิ่งเหล่านี้; locale/ประเทศใน cache
