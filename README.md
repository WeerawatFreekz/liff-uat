# liff-uat

Platform แบบ subscription: ลูกค้าแต่ละร้านมีพื้นที่ (workspace) ของตัวเอง
ใช้งานผ่านแอปมือถือของ platform, หน้าเว็บ Admin และ LIFF ใน LINE OA ของร้าน

## โครงสร้าง

```
apps/
  api/        Go: API (cmd/api) + background worker (cmd/worker)
  admin/      React + TypeScript: หน้าจัดการสำหรับลูกค้า
  liff/       Vite: หน้า LIFF ที่เปิดใน LINE
  mobile/     (ยังไม่สร้าง) Flutter app
infra/
  caddy/      Reverse proxy + HTTPS
  postgres/   Schema เริ่มต้น + role ที่ใช้ Row-Level Security
  web/        Dockerfile + nginx สำหรับ admin และ liff
compose.yaml  รันทุก container บนเครื่องเดียว
docs/         คู่มือ deploy
```

## รันบนเครื่องตัวเอง (Docker)

```powershell
Copy-Item .env.example .env
```

ใน `.env` ใส่ `POSTGRES_PASSWORD`, `APP_DB_PASSWORD`, `REDIS_PASSWORD`, `DATA_KEY` (คำสั่งสร้างอยู่ใน `.env.example`) แล้วเพิ่มบัญชี Admin ด้วย `docker compose exec api /app/api -admin-invite you@example.com`
และสำหรับทดสอบบนเครื่อง: `APP_ENV=development`, `AUTH_DEV_BYPASS=true`, `OTP_FIXED_CODE=123456`

```powershell
docker compose up -d --build
```

แล้วเปิด https://admin.localhost และ https://liff.localhost (Caddy ใช้ certificate ภายในเครื่อง
browser จะเตือนครั้งแรก) API อยู่ที่ https://api.localhost/healthz

## รันแยกตอนพัฒนา (ไม่ใช้ Docker)

```powershell
cd apps/liff; npm install; npm run dev
```

หน้า LIFF ที่ http://localhost:5173 ส่ง `/v1` ไป API ใน Docker ให้เอง เมื่อไม่มี `VITE_LIFF_ID`
จะ login แบบทดสอบ (`?dev=<ชื่อ>`) และเปิดคูปองด้วย `?c=<campaignId>`

```powershell
cd apps/admin; npm install; npm run dev
```

API ต้องมี Postgres และ Redis: ใช้ `docker compose up -d postgres pgbouncer redis` แล้วรัน `go run ./cmd/api` ใน `apps/api`
โดยตั้ง `DATABASE_URL` และ `REDIS_ADDR` ให้ชี้มาที่เครื่องตัวเอง

## Deploy

ดู [docs/deploy-vps.md](docs/deploy-vps.md)

## ยืนยันเบอร์ + คูปองรับสิทธิ์

ดู [docs/campaigns.md](docs/campaigns.md) (ตั้ง ThaiBulkSMS, สร้างคูปอง, load test)

## งานที่เหลือ

ดู [docs/checklist.md](docs/checklist.md)

## LIFF

1. สร้าง LIFF app ใน [LINE Developers Console](https://developers.line.biz/console/)
   (scopes: `profile`, `openid`)
2. ใส่ LIFF ID ใน `VITE_LIFF_ID` ของ `.env` (root) หรือ `apps/liff/.env` ตอนรันแยก
3. ตั้ง Endpoint URL เป็น `https://<LIFF_DOMAIN>`
4. ใส่ Channel ID ทุก stage ใน `LINE_CHANNEL_IDS` (API ใช้ตรวจ ID token)
