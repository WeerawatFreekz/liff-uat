# Checklist งานที่เหลือ

🔴 ทำก่อน · 🟡 ก่อนเปิดใช้จริง · 🟢 ทำภายหลัง

อัปเดตล่าสุด: 2026-12-04 (load test บน server จริง 20k คน, เปลี่ยน SMS เป็น BoostSMS, เพิ่มกฎของ LINE)

ทุกงานที่เกี่ยวกับ LINE / LIFF / MINI App ให้อ่าน https://github.com/line/line-developers-docs-source ก่อน (ดูกลุ่ม 6)

## 1. ความปลอดภัยของ UAT ที่เปิดอยู่ตอนนี้

- [ ] 🔴 ลบ `.env.bak.*` แล้วรัน `chmod 600 .env` บน server
- [ ] 🔴 กด **Issue** Channel secret ใหม่ใน LINE Console เพราะเคยวางในแชทไปแล้ว (ถ้ายังไม่ได้ทำ)
- [ ] 🔴 สำรอง `DATA_KEY` ไว้นอก server เช่นใน password manager (ถ้าหาย จะอ่านเบอร์ที่เข้ารหัสไม่ได้อีก)
- [ ] 🔴 ตั้ง backup Postgres อัตโนมัติ และลอง restore จริงสักครั้ง (สคริปต์พร้อมแล้ว: ตั้ง cron ตาม docs/deploy-vps.md)
- [ ] 🔴 ทดสอบ OTP ผ่าน **BoostSMS** กับเบอร์คนอื่นบน UAT (ตั้ง `.env` แล้ว รอซื้อเครดิต / ลองจริง)
- [ ] 🟡 เพิ่มเพดาน OTP ต่อนาทีในหน้า **SMS OTP** ของ BoostSMS (ค่าเริ่มต้น 5 ครั้ง/นาที/บัญชี) ก่อนเปิดแคมเปญใหญ่
- [ ] 🟡 ตั้งเพดานจำนวน SMS ต่อวันของทั้งระบบ และแจ้งเตือนเมื่อเครดิต BoostSMS ใกล้หมด (`GET /api/v1/balance`) เพื่อกันคนใช้หลายบัญชี LINE ยิง OTP ผลาญเครดิต
- [ ] 🟡 ปุ่ม "ล้างเบอร์" ในหน้า Admin (ช่วยลูกค้าที่เปลี่ยนเบอร์) — ตอนนี้ต้องแก้ในฐานข้อมูล
- [ ] 🟡 จำกัดจำนวน request ต่อ IP สำหรับ `/v1/auth/line` (`/v1/auth/otp` จำกัดต่อ IP แล้ว: 30 ครั้ง/ชม.)
- [x] 🔴 เชิญบัญชี Admin ของตัวเองบน server (`-admin-invite`) และเข้าระบบด้วย Authenticator ได้แล้ว
- [ ] 🟡 ลบ `ADMIN_TOKEN` ออกจาก `.env` ถ้าไม่ได้ใช้สคริปต์ / load test
- [ ] 🟢 (ทางเลือก) จำกัด IP ที่เข้า `ADMIN_DOMAIN` ได้ ที่ nginx

## 2. หน้า Admin (เจ้าของ platform)

- [x] 🔴 สร้าง/แก้/ปิดคูปองด้วยฟอร์ม เลือกเวลาไทยได้ และมีปุ่มคัดลอกลิงก์ LINE
- [x] 🔴 Dashboard ต่อคูปอง: รับไปแล้ว / เหลือ / ยาวคิว และรายชื่อผู้ได้สิทธิ์ (ปิดบังเบอร์บางส่วน)
- [x] 🟡 Login แบบจริงแทน token: อีเมล + รหัสผ่าน + รหัส 6 หลักจากแอป Authenticator, recovery codes, audit log
- [ ] 🟡 ค้นหาคูปองใน LIFF (โค้ดเสร็จ รอ deploy UAT)
  - [x] ค้นแบบตัวอักษร: พิมพ์ผิดเล็กน้อย / ลืมเปลี่ยนภาษาแป้นพิมพ์ / คำพ้อง / แท็กคูปอง / ปุ่มกรองหมวดหมู่ / คำแนะนำระหว่างพิมพ์ / ค้นล่าสุด / ไม่พบ → แสดงยอดนิยม
  - [x] จัดอันดับตามความชอบของลูกค้า ยอดนิยม และการกดดูผลค้นหาที่ผ่านมา
  - [x] ค้นตามความหมาย (BGE-M3 บนเครื่องเรา ไม่บังคับ) · Typhoon อ่านประโยคยาว (ตอบเป็น JSON ตัวกรอง ไม่ให้ AI เขียน SQL; ไม่บังคับ)
  - [x] Admin: หน้า "การค้นหา" (คำพ้อง, คำค้นยอดนิยม, ค้นแล้วไม่พบ) · ช่องแท็กในคูปอง
  - [ ] บน UAT: deploy → (ถ้า RAM พอ) เปิด embed → ใส่ Typhoon key ด้วย `read -rsp` (ดู deploy-vps.md "ค้นหาคูปอง")
  - [ ] นโยบายความเป็นส่วนตัว: เขียนว่าข้อความค้นหาส่งให้ Typhoon (SCB 10X) ประมวลผล
  - [ ] ถัดไป: ผู้ช่วย AI แนะนำคูปอง (RAG บนผลค้นหา)
- [ ] 🟡 อัปโหลดรูปเองได้ (โค้ดเสร็จ รอตั้งค่าบน UAT)
  - [x] สร้าง R2 bucket `sluxpop-img-uat` (APAC) · Prod ใช้ `sluxpop-img` แยก bucket (token ของ R2 จำกัดได้แค่ระดับ bucket)
  - [x] ย้าย DNS `sluxpop.com` จาก GoDaddy ไป Cloudflare (2026-12-04, ทุก record DNS only; โดเมนไม่มี MX, ไม่มี DNSSEC; ต่ออายุโดเมนยังทำที่ GoDaddy)
  - [x] ผูก `img-uat.sluxpop.com` กับ bucket (ไม่เปิด `r2.dev`) · Minimum TLS 1.2
  - [x] API `POST /v1/admin/images`: ตรวจชนิด / ขนาด → เข้ารหัสใหม่ (ลบ EXIF) → ย่อ 1600 px → เก็บ R2 ชื่อไฟล์เป็น hash; รับเฉพาะรูปจากโดเมนรูปของเรา · `-images-import` ย้ายรูปเก่า
  - [x] Admin: ปุ่มอัปโหลดในฟอร์มคูปองและแบนเนอร์ (ย่อในเบราว์เซอร์ก่อนส่ง)
  - [ ] บน UAT: สร้าง R2 API token (Object Read & Write เฉพาะ bucket) ใส่ .env ด้วย `read -rsp` → deploy → `-images-import` → `IMG_SRC` (ดู deploy-vps.md "รูปภาพ")

## 3. Onboarding ร้านค้า / SaaS

- [ ] 🟡 ร้านสมัครเอง → เลือก Type → เลือกวิธี Redeem (ใช้ระบบเรา หรือต่อ Partner API)
- [ ] 🟡 สมาชิกในร้านและสิทธิ์: เจ้าของ / พนักงาน และการเชิญทีมงาน
- [ ] 🟡 แพ็กเกจและการเก็บเงิน (Omise / 2C2P) พร้อมกำหนดเพดานตามแพ็กเกจ: จำนวนคูปอง สิทธิ์ และ SMS
- [ ] 🟢 ใส่แบรนด์ของแต่ละร้าน (สี, โลโก้) ทำได้ง่ายเพราะสีทั้งหมดอยู่ใน CSS variables แล้ว
- [ ] 🟢 หน้าแรกของร้าน (`?w=<ร้าน>`) แสดงคูปองทั้งหมดของร้านนั้น

## 4. Redeem

หลักการ: ใครเป็นเจ้าของแต้ม คนนั้นเป็นคน Redeem — ระบบของเราเป็นแกนกลาง
ร้านที่ไม่มีระบบใช้ของเรา แบรนด์ที่มี CRM ต่อผ่าน Partner API มาตรฐานของเรา

**ระบบของเรา (Native)**

- [x] 🔴 ใช้สิทธิ์ในหน้า "สิทธิ์ของฉัน": พนักงานกดยืนยันบนมือถือลูกค้าด้วยรหัสร้าน → ขึ้น stamp "ใช้แล้ว" พร้อมเวลาและนาฬิกาเดิน
- [x] 🔴 บันทึกการใช้ เวลา และกันการใช้ซ้ำ, Admin ตรวจสอบ / เปลี่ยนกลับเป็น "ยังไม่ใช้" ได้ พร้อมประวัติทุกครั้ง
- [x] 🟡 วันหมดอายุคูปอง (ตั้งเป็นจำนวนวันหลังได้สิทธิ์ต่อคูปอง)
- [ ] 🟡 รหัสต่อสาขา (ตอนนี้รหัสเดียวต่อร้าน) เมื่อมีระบบสาขา
- [ ] 🟢 โหมดสแกน QR สำหรับร้านใหญ่ / เชน (ถ้าร้านต้องการ)
- [ ] 🟢 ระบบแต้มของเราเอง สำหรับร้านที่ต้องการ

**Partner API** (partner ทุกเจ้าทำตามมาตรฐานเดียวกัน — ไม่ทำตามแบบของแต่ละเจ้า)

- [x] 🔴 เขียนเอกสาร **Partner API Standard v1** (ร่าง): [partner-api/v1.md](partner-api/v1.md) + [openapi.yaml](partner-api/openapi.yaml)
  — HMAC + timestamp, idempotency ด้วย `redemptionId`, ตอบภายใน 5 วินาที, sandbox บังคับ, ตาราง error code
  ยังเหลือตัดสินใจ 4 ข้อท้ายเอกสาร (ข้อ 10) ก่อนประกาศใช้จริง
- [ ] 🟡 Mock partner server และชุดทดสอบให้ partner รันเอง
- [ ] 🟡 Redeem worker: retry, idempotency, คุมจำนวน request ต่อ partner, ถามสถานะเมื่อ timeout, ยกเลิก/คืนแต้ม
- [ ] 🟡 ตาราง `member_links` สำหรับผูกเบอร์กับ member id ของ partner

**เรื่องที่ต้องตัดสินใจ**

- [ ] 🟡 Redeem ไม่สำเร็จ: คืนที่นั่งให้คิวถัดไป หรือให้เสียสิทธิ์?
- [ ] 🟡 ไม่พบ member: ให้ไปสมัครก่อน หรือให้ระบบสมัครให้อัตโนมัติ?
- [ ] 🟡 คูปองที่ต้องตัดแต้ม: เช็กแต้มก่อนให้เข้าคิวไหม?
- [ ] 🟢 นโยบาย custom adapter (คิดค่าบริการ) และนโยบายเวอร์ชันของมาตรฐาน (v1 → v2)
- [ ] 🟢 Export/Import สำรอง สำหรับคูปองที่ไม่ต้องตัดแต้มเท่านั้น

## 5. ความสามารถของคูปอง

- [x] 🔴 **Cache หน้าคูปอง** (cache ในหน่วยความจำ 1 วินาทีต่อ API): ตอนนี้ทุกครั้งที่มีคนเปิดหน้าคูปอง ระบบจะอ่านฐานข้อมูลตรง
  ถ้าคนรอเปิดพร้อมกันเป็นหมื่น ฐานข้อมูลจะรับไม่ไหว ต้องทำก่อนมีแคมเปญใหญ่
- [ ] 🟡 ประเภทคูปอง: "แย่งคิว" (มีแล้ว) กับ "เก็บคูปองเข้า Wallet" (ไม่จำกัด ได้ทันที)
- [x] 🟡 **หน้า Homepage** หลังยืนยันเบอร์: แบนเนอร์ + Shelf (เลือกเอง / อัตโนมัติ) + สถิติผู้ชม/แตะรายวัน + แถบล่าง หน้าแรก / สิทธิ์ของฉัน
- [ ] 🟡 Homepage ตาม **Tier** สมาชิก — พักไว้ รอรายละเอียด Tier (ที่มาของ Tier, กี่ระดับ, ใครเห็นอะไร)
- [x] 🟢 Homepage **ยอดนิยม** (คนกดรับมากสุด 3 วัน) และ **แนะนำสำหรับคุณ** (ประวัติการดู: ดูคู่กัน, หมวดหมู่, ร้าน) + หมวดหมู่คูปอง
- [ ] 🟡 เพิ่ม "เก็บประวัติการดูเพื่อแนะนำคูปอง" ใน **นโยบายความเป็นส่วนตัว** ก่อนยื่นตรวจ MINI App
- [ ] 🟢 วัดผล "แนะนำสำหรับคุณ" (CTR เทียบกับ Shelf อื่นในหน้าสถิติ) แล้วค่อยปรับน้ำหนักคะแนน
- [ ] 🟡 ขายตำแหน่งแบนเนอร์/Shelf ให้ร้าน: รอคำตอบ LINE ข้อ 6 ใน `line-mini-app-policy.md` ก่อนเก็บเงิน
- [ ] 🟡 เงื่อนไขผู้มีสิทธิ์: เฉพาะสมาชิกใหม่, แต้มขั้นต่ำ, ต้องเป็นเพื่อน LINE OA
- [ ] 🟢 แจ้งผลการรับสิทธิ์ด้วย **Service message** ของ MINI App (ใช้ได้เฉพาะ Verified MINI App, เฉพาะตอบกลับสิ่งที่ผู้ใช้ทำ เช่นผลการรับสิทธิ์ ไม่เกิน 5 ข้อความต่อครั้ง, **ห้ามโฆษณา/โปรโมชัน/คูปอง**)
- [ ] 🟢 ข่าวโปรโมชันส่งผ่าน LINE OA (Messaging API) เท่านั้น — ผู้ใช้ต้องเป็นเพื่อน OA และมีโควตาข้อความตามแพ็กเกจ OA
- [ ] 🟢 หน้าห้องรอ (waiting room) ก่อนเวลาเปิด สำหรับแคมเปญที่คนเยอะมาก

## 6. LINE / LIFF / MINI App (ตามเอกสารของ LINE)

ที่มา: `docs/en/docs/liff/development-guidelines`, `line-mini-app/development-guidelines`,
`line-login/development-guidelines`, `line-mini-app/submit/submission-guide`, `reference/line-login` (rate limits)

**ข้อจำกัดที่กระทบระบบเรา**

- [x] 🔴 **ตรวจ ID token เองในเครื่อง** (ES256 + กุญแจจาก `https://api.line.me/oauth2/v2.1/certs` แคช 12 ชม.) แทนการเรียก
  `/oauth2/v2.1/verify` ทุกครั้งที่มีคน login — LINE ไม่เปิดเผยเพดาน rate limit ของ LINE Login API
  (ถ้าโหลดกุญแจไม่ได้จะใช้ `/verify` แทนและเขียน warning ใน log) — **ยังต้องทดสอบ login จริงผ่าน LINE บน UAT**
- [ ] 🔴 **ห้าม load test ผ่าน LINE** (เปิด `miniapp.line.me/...` / `liff.line.me/...` จำนวนมาก หรือยิง LIFF API / LINE Login API)
  — load test ต้องใช้สภาพแวดล้อมทดสอบที่ไม่เรียก LINE (เราใช้ `AUTH_DEV_BYPASS` บนเครื่องทดสอบเท่านั้น ห้ามเปิดบน production)
- [ ] 🟡 เก็บ log การเรียก LINE API: เวลา, endpoint, status code และ `x-line-request-id` (LINE แนะนำ และไม่ให้ log ย้อนหลังเมื่อมีปัญหา)
- [ ] 🟡 เมื่อมีฟีเจอร์ "ลบบัญชี" ต้องเรียก **Deauthorize** endpoint ของ LINE Login แทนผู้ใช้ และเขียนในข้อกำหนดว่าจะแจ้ง LY Corporation ให้ยกเลิกการเชื่อมต่อ
- [ ] 🟡 ไม่ใช้ cookie / localStorage ติดตามผู้ใช้ หรือผูกข้อมูล LINE กับ session ภายนอกโดยไม่ขอความยินยอม (ตอนนี้ใช้ localStorage แค่ตอน dev)
- [x] 🟢 LIFF เป็น https ทั้งหมด, ใช้ query string ไม่ใช้ hash routing, SDK v2.32 (≥ 2.13 ที่ Channel consent simplification ต้องการ)

**ก่อนยื่นตรวจ Verified MINI App** (LY ตรวจประมาณ 1–2 สัปดาห์ ถ้าไม่ผ่านต้องแก้แล้วรอใหม่)

- [ ] 🟡 ทำหน้า **นโยบายความเป็นส่วนตัว** และ **ข้อกำหนดการใช้งาน** — บริษัทที่เก็บข้อมูลในนโยบายต้องตรงกับชื่อ Provider
- [ ] 🟡 ชื่อ Provider ต้องตรงกับ "ผู้ให้บริการ" และกรอก Channel description ให้ตรงกับบริการจริง
- [ ] 🟡 ไอคอน MINI App, loading icon และ safe area แนวนอน ตามข้อกำหนดการออกแบบ
- [ ] 🟡 ปุ่มแชร์ (custom action button / share message) ตามรูปแบบที่ LINE กำหนด
- [ ] 🟡 คะแนน **Lighthouse Performance ≥ 50** วัดบน production โดยไม่ผ่าน LINE Login
- [ ] 🟡 LIFF URL ของช่อง Review ต้องเป็นบริการเดียวกับช่อง Published (ตอนนี้ใช้ LIFF ID `2012859867-SbKaUysh`)
- [ ] 🟡 ยื่นขอ Verified แล้วย้ายจาก Developing → Review → Published
- [ ] 🟢 ผูก LINE OA เข้ากับ MINI App

**ต้องตัดสินใจ**

- [x] 🔴 **SaaS หลายร้านใน MINI App เดียว ขัดนโยบายไหม** — อ่านนโยบายแล้ว: [line-mini-app-policy.md](line-mini-app-policy.md)
  ไม่มีข้อห้ามหรือข้ออนุญาตตรงๆ ข้อเสนอ: เริ่มแบบ A (MINI App เดียวของเรา) + เปิดแบบ B (MINI App ต่อแบรนด์ แบบ partner/client) ให้แบรนด์ใหญ่
- [ ] 🔴 ส่งคำถาม 5 ข้อในเอกสารนั้นให้ **LINE Thailand** และได้คำตอบก่อนยื่น Verified (รวมถึงขออนุมัติสร้าง MINI App channel ในไทย)
- [ ] 🔴 คูปองต้องเป็น "ใครมาก่อนได้ก่อน" เท่านั้น — **ห้ามสุ่มจับรางวัล** จนกว่า LINE จะยืนยัน (นโยบายห้ามเนื้อหาเสี่ยงโชค)
- [ ] 🔴 ห้ามส่ง LINE user ID ให้ partner (Platform Terms ข้อ 6.3) — Partner API ใช้เบอร์โทรแทนแล้ว

## 7. PDPA / กฎหมาย

- [ ] 🟡 แก้ข้อความยินยอมให้ระบุการส่งเบอร์ให้ partner (เมื่อเริ่มใช้ Partner API)
- [ ] 🟡 ให้ผู้ใช้ขอดูหรือลบข้อมูลของตัวเองได้ และกำหนดระยะเวลาเก็บข้อมูล
- [ ] 🟡 ทำสัญญาประมวลผลข้อมูล (DPA) กับ BoostSMS และ partner แต่ละเจ้า

## 8. Infra / การดูแลระบบ

- [ ] 🟡 แจ้งเตือนเมื่อระบบล่ม: uptime check, คิวค้าง (worker ยังไม่มี healthcheck), SMS ส่งไม่ออก, disk ใกล้เต็ม
- [ ] 🟡 CI บน GitHub (รัน test + build ทุกครั้งที่ push) และสคริปต์ deploy
- [x] 🟡 Load test บน server จริง (`scripts/loadtest-uat.sh`, ชุดชั่วคราว ไม่ผ่าน LINE): 20,000 คน / 1,000 สิทธิ์ ผ่าน 0 error ~2,900 TPS รู้ผลใน ~9 วินาที (ผลทุกรอบใน docs/deploy-vps.md)
- [x] 🟡 ปรับ server ตามผล load test: Caddy 3 core / 512M, nginx `worker_connections 16384` + `worker_rlimit_nofile 65535`
- [ ] 🟢 เป้า 3,000–4,000 TPS รวม HTTPS: ให้ nginx ส่ง `api-uat` ตรงไป API ไม่ผ่าน Caddy และวัด load test ผ่าน nginx + HTTPS
- [ ] 🟢 (ถ้าต้องการ 5,000+) ตอบ "เต็มแล้ว" จากหน่วยความจำของ API โดยไม่ต้องไป Redis เมื่อคิวเต็ม
- [x] 🔴 กันบอทด้วย **Cloudflare Turnstile** ก่อนขอ OTP และกดรับสิทธิ์ (ดู docs/campaigns.md)
- [ ] 🔴 สร้าง Turnstile widget ใน Cloudflare, ใส่ key ใน `.env` บน server แล้วทดสอบใน LINE จริงทั้ง iOS และ Android
- [ ] 🟡 ระบุ Cloudflare Turnstile ในนโยบายความเป็นส่วนตัว
- [x] 🟡 Security scan ฝั่ง LIFF (npm audit, อ่านโค้ด, ZAP baseline, TLS): FAIL 0 — ผลและวิธีรันซ้ำใน [security-liff.md](security-liff.md)
- [x] 🟡 ซ่อนเวอร์ชัน nginx บน server: `server_tokens off;` ใน `/etc/nginx/nginx.conf` (ZAP เตือน)
- [ ] 🟡 ตอนทดสอบใน LINE จริง: ดู console ว่าไม่มี CSP error (LIFF SDK มี `eval` ใน iframe)
- [x] 🟡 Security scan ฝั่ง API และ Admin (govulncheck, gosec, npm audit, Trivy, ZAP baseline): แก้ 4 จุด — [security-api-admin.md](security-api-admin.md)
- [ ] 🟡 Build ใหม่บน server ด้วย `docker compose build --pull` เป็นประจำ (ได้ Go / Alpine ตัวที่แก้ช่องโหว่แล้ว) และ `docker compose pull` ทุกเดือน
- [ ] 🟡 ทำ VA scan ระดับ server / pentest ก่อนเปิดใช้จริง (แจ้ง Apices ก่อน เพราะอยู่เครื่องเดียวกัน)
- [ ] 🟢 แยก production ออกจากเครื่อง playground ที่รัน apices อยู่
- [ ] 🟢 Dependabot / อัปเดต dependency เป็นประจำ

## 9. แอปมือถือ

- [ ] 🟢 แอปใช้ LINE Login ภายใต้ Provider เดียวกัน (userId จะตรงกับใน LIFF) แสดง Wallet และ QR สำหรับ Redeem
- [ ] 🟢 ส่งแอปขึ้น App Store / Play Store

## งานค้างอื่นๆ

- [ ] Apices3: branch `feat/docker-web` รอตัดสินใจว่าจะ cutover จาก PM2 เป็น Docker เมื่อไร
- [ ] เพิ่ม test ของคิว, worker และ handler (ตอนนี้มีแค่ test ส่วนเบอร์โทร)
- [ ] ลบคูปองทดสอบบน UAT เมื่อไม่ใช้แล้ว

## ลำดับที่แนะนำ

1. ข้อ 🔴 ในกลุ่ม 1 บน server (backup, `.env`, Channel secret, `DATA_KEY`) และทดสอบ OTP ผ่าน BoostSMS
2. Deploy แล้วทดสอบ login จริงผ่าน LINE บน UAT (ID token ตรวจในเครื่องแล้ว)
3. ส่งคำถาม 5 ข้อให้ LINE Thailand (กลุ่ม 6) ก่อนเริ่ม Onboarding
4. นโยบายความเป็นส่วนตัว / ข้อกำหนด + ยื่น Verified MINI App (ใช้เวลารอ 1–2 สัปดาห์ เริ่มเร็วดี)
5. ตัดสินใจ 4 ข้อท้าย Partner API Standard แล้วทำ mock partner + redeem worker
