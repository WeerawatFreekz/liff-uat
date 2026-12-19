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
- ทุกหน้าสร้างด้วย DOM + `textContent` ไม่มี `innerHTML` / `eval` ในโค้ดของเรา ข้อความคูปองจึงฝัง script ไม่ได้
- token ของระบบ: ใน LINE เก็บใน localStorage อายุสูงสุด 60 วัน (ปรับได้ใน Admin) เพื่อไม่ต้องล็อกอินใหม่ทุกครั้งที่เปิด ยกเลิกได้จาก Redis ทันที (ออกจากระบบ, Admin สั่งออก, ระงับบัญชี); เว็บแอปใช้ cookie `__Host-sid` แบบ HttpOnly ที่ JavaScript อ่านไม่ได้
- อ่าน `?c=` หลัง `liff.init()` เสร็จ (LINE ลบ access token ออกจาก URL แล้ว), ใช้ `encodeURIComponent` ทุกครั้งที่ต่อ path
- ไม่มี analytics / script ภายนอก นอกจาก Cloudflare Turnstile
- CSP: script ได้เฉพาะของเราและ Turnstile, `frame-ancestors 'none'`, `base-uri` / `form-action 'self'`
- HSTS 1 ปี, `nosniff`, `Referrer-Policy: strict-origin-when-cross-origin` (รูปจากเว็บอื่นไม่เห็น path / query ของหน้า)
- ไม่มี source map บน production, `/.env` `/.git/config` ได้หน้า index.html ไม่ใช่ไฟล์จริง

## คำเตือนจาก ZAP และสิ่งที่ทำ

| คำเตือน | ประเมิน | ทำอะไร |
|---|---|---|
| Server เปิดเผยเวอร์ชัน `nginx/1.24.0 (Ubuntu)` และ "nginx version with known vulnerabilities" | Ubuntu backport แพตช์โดยไม่เปลี่ยนเลขเวอร์ชัน จึงมักเป็น false positive แต่ไม่ควรบอกเวอร์ชัน | **ทำบน server:** `server_tokens off;` ใน nginx ของเครื่อง และ `apt upgrade` เป็นประจำ |
| CSP `img-src https:` (wildcard) | ตั้งใจ: รูปคูปองเป็น URL ที่ Admin ใส่ | ปิดได้เมื่อมีระบบอัปโหลดรูปเอง (checklist กลุ่ม 2) |
| CSP `style-src 'unsafe-inline'` | ความเสี่ยงต่ำ เพราะไม่มีช่องให้ฝัง markup; Turnstile อาจต้องใช้ | ยอมรับไว้ ทดสอบเอาออกพร้อมการทดสอบใน LINE จริงได้ภายหลัง |
| Dangerous JS Functions (`eval(`) | อยู่ใน LIFF SDK ของ LINE เอง (`iframe.contentWindow.eval`) ไม่ใช่โค้ดเรา CSP ของเราไม่อนุญาต `eval` | **ทดสอบใน LINE จริง:** ดูว่า console ไม่มี CSP error และทุกฟีเจอร์ LIFF ทำงาน |
| Cross-Origin-Embedder-Policy ไม่มี | ไม่ใช้ (ถ้าเปิดจะบล็อกรูปจากเว็บอื่นและ Turnstile) | ไม่ทำ |
| Cache-control / Storable content / Timestamp / Modern web app | ข้อมูลประกอบ: index.html `no-cache`, ไฟล์ assets มี hash ใน `immutable` ถูกต้องแล้ว | ไม่ทำ |

## แก้เพิ่ม 2026-12-19

| เรื่อง | ทำอะไร |
|---|---|
| หน้าทดสอบ `otp-test.html` ค้างอยู่บนเว็บ | ลบแล้ว |
| `/readyz` บอกข้างนอกว่า DB / Redis เป็นอย่างไร | Caddy ตอบ 404 ดูจากในเครื่องแทน (`docs/deploy-vps.md`); `/healthz` ยังเปิด |
| Admin ทุกคนอัปโหลดรูปได้ | ต้องมีสิทธิ์แก้คูปอง หน้า Homepage หรือข้อความในแอป อย่างใดอย่างหนึ่ง |
| คำสั่งแก้ข้อมูลด้วย cookie ที่ไม่บอกว่ามาจากหน้าไหน | ต้องมี `Origin` หรือ `Referer` ของเว็บเราเอง ไม่มีทั้งคู่ = 403 |
| ข้อความตอนบัญชี Admin ถูกล็อก บอกได้ว่าอีเมลไหนมีจริง | ตอบเหมือนรหัสผ่านผิดทุกกรณี |
| บันทึกเหตุการณ์ | เพิ่ม: บัญชีถูกล็อก, ลองเข้าระหว่างล็อก, ลองจาก IP เดียวมากเกินไป (Activity log); ต้นทางคำสั่งไม่ถูกต้อง, token Admin ผิด (System log) อีเมลที่ไม่มีในระบบปิดบังก่อนบันทึก |
| รหัสตัวอย่าง `change-me…` ใน `.env` | `.env.example` เว้นว่าง และ compose ไม่ยอมเริ่มถ้าไม่ใส่; เครื่องที่ยังใช้ค่าเก่าใน production จะเห็น error ใน log ของ api ทุกครั้งที่เริ่ม |
| `SESSION_SECRET` ไม่ได้ใช้แล้ว | เอาออก (ค่าเก่าใน `.env` ลบได้) |
| Docker เปิด port 80/443 ทุก network | ค่าเริ่มต้นเปิดเฉพาะในเครื่อง (`CADDY_BIND`) |

ความเสี่ยงที่รับไว้: token ใน localStorage ของ LIFF ถูกอ่านได้ถ้ามี script แปลกปลอมรันในหน้าเรา ป้องกันด้วย CSP และการไม่ใช้ `innerHTML` ถ้าต้องการลดอายุ ตั้งได้ที่ Admin > การเข้าสู่ระบบ

## วิธีรันซ้ำ

```bash
# ในโฟลเดอร์ apps/liff
npm audit
# จากเครื่องไหนก็ได้ที่มี Docker (passive, ยิงไม่กี่สิบ request)
docker run --rm -v "$PWD":/zap/wrk ghcr.io/zaproxy/zaproxy:stable \
  zap-baseline.py -t https://liff-uat.sluxpop.com/ -m 2 -r liff-zap.html -I
```

ห้ามใช้ ZAP แบบ active scan (`zap-full-scan.py`) กับ UAT: เครื่องนี้มี Apices อยู่ด้วย ให้สแกนกับชุดทดสอบชั่วคราวแทน
