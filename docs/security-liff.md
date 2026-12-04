# ตรวจความปลอดภัยฝั่ง LIFF

ตรวจครั้งล่าสุด: 2026-12-04 กับ `https://liff-uat.sluxpop.com` (สแกนแบบ passive เท่านั้น ไม่ได้ยิง attack)
อ้างอิงกฎของ LINE: `docs/en/docs/liff/development-guidelines`, `using-user-profile`, `developing-liff-apps` (initializing notes)

## ผลรวม

| ตรวจ | เครื่องมือ | ผล |
|---|---|---|
| Library ที่มีช่องโหว่ (CVE) | `npm audit` | 0 รายการ |
| โค้ด LIFF | อ่านเอง (DOM, token, URL, storage) | ไม่พบปัญหา |
| Header, CSP, cookie, ไฟล์ที่ไม่ควรเปิด | OWASP ZAP baseline (`zap-baseline.py`, passive) | **FAIL 0**, WARN 9, PASS 59 |
| HTTPS | `openssl s_client` | TLS 1.2 / 1.3 เท่านั้น, ใบรับรอง Let's Encrypt หมดอายุ มี.ค. 2027, http → https 301 |
| CORS / สิทธิ์ | `curl` | ไม่เปิด CORS ให้โดเมนอื่น, endpoint ที่ต้อง login ตอบ 401 |

## สิ่งที่ผ่าน (ตามกฎของ LINE)

- ตัวตนผู้ใช้: LIFF ส่งแค่ ID token ไปให้ API ตรวจเอง ไม่ส่งข้อมูลจาก `liff.getProfile()` / `getDecodedIDToken()` ไปเชื่อที่ server
- ทุกหน้าสร้างด้วย DOM + `textContent` ไม่มี `innerHTML` / `eval` ในโค้ดของเรา ข้อความแคมเปญจึงฝัง script ไม่ได้
- token ของระบบเก็บในหน่วยความจำเท่านั้น (ไม่อยู่ใน localStorage / cookie), ปิดแอปแล้วหาย
- อ่าน `?c=` หลัง `liff.init()` เสร็จ (LINE ลบ access token ออกจาก URL แล้ว), ใช้ `encodeURIComponent` ทุกครั้งที่ต่อ path
- ไม่มี analytics / script ภายนอก นอกจาก Cloudflare Turnstile
- CSP: script ได้เฉพาะของเราและ Turnstile, `frame-ancestors 'none'`, `base-uri` / `form-action 'self'`
- HSTS 1 ปี, `nosniff`, `Referrer-Policy: strict-origin-when-cross-origin` (รูปจากเว็บอื่นไม่เห็น path / query ของหน้า)
- ไม่มี source map บน production, `/.env` `/.git/config` ได้หน้า index.html ไม่ใช่ไฟล์จริง

## คำเตือนจาก ZAP และสิ่งที่ทำ

| คำเตือน | ประเมิน | ทำอะไร |
|---|---|---|
| Server เปิดเผยเวอร์ชัน `nginx/1.24.0 (Ubuntu)` และ "nginx version with known vulnerabilities" | Ubuntu backport แพตช์โดยไม่เปลี่ยนเลขเวอร์ชัน จึงมักเป็น false positive แต่ไม่ควรบอกเวอร์ชัน | **ทำบน server:** `server_tokens off;` ใน nginx ของเครื่อง และ `apt upgrade` เป็นประจำ |
| CSP `img-src https:` (wildcard) | ตั้งใจ: รูปแคมเปญเป็น URL ที่ Admin ใส่ | ปิดได้เมื่อมีระบบอัปโหลดรูปเอง (checklist กลุ่ม 2) |
| CSP `style-src 'unsafe-inline'` | ความเสี่ยงต่ำ เพราะไม่มีช่องให้ฝัง markup; Turnstile อาจต้องใช้ | ยอมรับไว้ ทดสอบเอาออกพร้อมการทดสอบใน LINE จริงได้ภายหลัง |
| Dangerous JS Functions (`eval(`) | อยู่ใน LIFF SDK ของ LINE เอง (`iframe.contentWindow.eval`) ไม่ใช่โค้ดเรา CSP ของเราไม่อนุญาต `eval` | **ทดสอบใน LINE จริง:** ดูว่า console ไม่มี CSP error และทุกฟีเจอร์ LIFF ทำงาน |
| Cross-Origin-Embedder-Policy ไม่มี | ไม่ใช้ (ถ้าเปิดจะบล็อกรูปจากเว็บอื่นและ Turnstile) | ไม่ทำ |
| Cache-control / Storable content / Timestamp / Modern web app | ข้อมูลประกอบ: index.html `no-cache`, ไฟล์ assets มี hash ใน `immutable` ถูกต้องแล้ว | ไม่ทำ |

## วิธีรันซ้ำ

```bash
# ในโฟลเดอร์ apps/liff
npm audit
# จากเครื่องไหนก็ได้ที่มี Docker (passive, ยิงไม่กี่สิบ request)
docker run --rm -v "$PWD":/zap/wrk ghcr.io/zaproxy/zaproxy:stable \
  zap-baseline.py -t https://liff-uat.sluxpop.com/ -m 2 -r liff-zap.html -I
```

ห้ามใช้ ZAP แบบ active scan (`zap-full-scan.py`) กับ UAT: เครื่องนี้มี Apices อยู่ด้วย ให้สแกนกับชุดทดสอบชั่วคราวแทน
