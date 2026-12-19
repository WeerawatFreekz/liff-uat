# ตรวจความปลอดภัยฝั่ง API และ Admin

ตรวจครั้งล่าสุด: 2026-12-04 · ฝั่ง LIFF ดู [security-liff.md](security-liff.md)

## ผลรวม

| ตรวจ | เครื่องมือ | ผล |
|---|---|---|
| ช่องโหว่ใน Go และ library | `govulncheck` ด้วย Go ตัวที่ server ใช้ build (`golang:1.26.12-alpine`, ตรวจซ้ำ 2026-12-19) | **ไม่พบ** |
| โค้ด Go | `gosec` | 12 รายการ: แก้ 2, ที่เหลือเป็นสัญญาณผิด (ด้านล่าง) |
| Library ของ Admin | `npm audit` | 0 รายการ |
| Docker image | Trivy (HIGH / CRITICAL ที่มีแพตช์แล้ว) | API 0, LIFF / Admin 71 → **0**, Caddy 44 → 8 (ด้านล่าง) |
| เว็บที่รันอยู่ | OWASP ZAP baseline (passive) กับ `admin-uat`, `api-uat` | **FAIL 0** ทั้งสอง (WARN 6 / 1) |
| Login ของ Admin | อ่านโค้ด + ทดสอบ end-to-end ในเครื่อง | ผ่าน 11/11 |

## สิ่งที่แก้

1. **Logout ของ Admin:** ถ้ายกเลิก session ในฐานข้อมูลไม่สำเร็จ เดิมยังตอบว่าออกจากระบบแล้ว (cookie ที่ถูกขโมยไปยังใช้ได้ต่อ) ตอนนี้ตอบ error แทน
2. **ตอนตั้งค่า Admin ใหม่:** secret ของ Authenticator ที่พักไว้ใน Redis ระหว่างรอสแกน QR เดิมเป็นข้อความธรรมดา ตอนนี้เข้ารหัสด้วย `DATA_KEY` เหมือนตัวที่เก็บถาวร (ลิงก์ตั้งค่าที่เปิดค้างไว้ก่อนอัปเดตต้องเริ่มใหม่)
3. **Image ของ LIFF / Admin:** `apk upgrade` ตอน build (image nginx-unprivileged ตามแพตช์ Alpine ไม่ทัน) ยังรันเป็น user `nginx` (101) เหมือนเดิม
4. **Caddy 2.10 → 2.11** (2.10 build ด้วย Go 1.24.6 ที่มีช่องโหว่ TLS) ตรวจ Caddyfile แล้วผ่านทั้งโหมดปกติและหลัง nginx

## gosec ที่ไม่ใช่ปัญหา

| รายการ | เหตุผล |
|---|---|
| `crypto/sha1` | TOTP (RFC 6238) กำหนดให้ใช้ HMAC-SHA1 แอป Authenticator ต้องการแบบนี้ |
| แปลงตัวเลข int → uint32 / int64 → uint64 | ความยาว hash (32) และเวลา Unix / 30 ไม่มีทางล้น |
| SSRF ใน `probe()` | เป็น healthcheck เรียก `127.0.0.1` ของตัวเอง |
| ไม่ตรวจ error (5 จุด) | อัปเดตเวลาใช้งาน / นับ recovery code: พลาดได้โดยไม่กระทบความปลอดภัย (session ที่หมดเวลายังถูกปฏิเสธทุกครั้ง) |

## Login ของ Admin (ผ่าน)

- Cookie `HttpOnly` + `Secure` + `SameSite=Strict` + จำกัด path `/v1/admin`
- รหัสผ่าน Argon2id, Authenticator (TOTP) บังคับ, recovery codes, ล็อกบัญชีเมื่อใส่ผิดหลายครั้ง, จำกัดต่อ IP
- เช็ค Origin + `Content-Type: application/json` กัน CSRF
- อีเมลที่ไม่มีอยู่ใช้เวลาตอบเท่ากับรหัสผ่านผิด (ไม่บอกว่ามีบัญชีไหนบ้าง)
- ทดสอบ: ตั้งค่า → secret ใน Redis เข้ารหัสแล้ว → login + MFA → logout → cookie เดิมได้ 401

## ที่ยังเหลือ (ยอมรับไว้ก่อน)

| รายการ | ทำไม | ทำเมื่อ |
|---|---|---|
| Caddy 2.11: 7 HIGH ใน busybox / OpenSSL (QUIC DoS) + 1 ใน x/net/html | ยังไม่มี image ใหม่ที่แก้, ไม่ได้เปิด QUIC (อยู่หลัง nginx) | `docker compose pull` เมื่อมี 2.11.x ใหม่ |
| pgbouncer / Postgres / Valkey: HIGH ใน library ของ OS | image ทางการยังไม่ rebuild, ทั้งสามไม่เปิดออกนอกเครื่อง | `docker compose pull` ทุกเดือน |
| ZAP: CSP `img-src https:`, ไม่มี COEP | ตั้งใจ (รูปจาก URL ที่ Admin ใส่) | เมื่อมีระบบอัปโหลดรูปเอง |
| Go บนเครื่อง dev เป็น 1.26.0 (govulncheck เจอ 31 รายการใน standard library) | ไม่กระทบ server ที่ build ด้วย 1.26.12 | อัปเดต Go บนเครื่อง dev |

## ดูแลต่อ

- Build ใหม่บน server ด้วย `--pull` เป็นประจำ เพื่อให้ได้ Go และ Alpine ตัวล่าสุด:
  `docker compose build --pull && docker compose up -d`
- รันซ้ำ: `govulncheck ./...` และ `gosec ./...` ใน `apps/api`, `npm audit` ใน `apps/admin` และ `apps/liff`,
  Trivy: `docker run --rm -v /var/run/docker.sock:/var/run/docker.sock aquasec/trivy image --severity HIGH,CRITICAL --ignore-unfixed <image>`
- ห้าม ZAP แบบ active scan กับ UAT (มี Apices อยู่เครื่องเดียวกัน) ให้ใช้ชุดทดสอบชั่วคราว
