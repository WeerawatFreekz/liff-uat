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

```powershell
docker compose up -d --build
```

แล้วเปิด https://admin.localhost และ https://liff.localhost (Caddy ใช้ certificate ภายในเครื่อง
browser จะเตือนครั้งแรก) API อยู่ที่ https://api.localhost/readyz

## รันแยกตอนพัฒนา (ไม่ใช้ Docker)

```powershell
cd apps/liff; npm install; npm run dev
```

```powershell
cd apps/admin; npm install; npm run dev
```

API ต้องมี Postgres และ Redis: ใช้ `docker compose up -d postgres pgbouncer redis` แล้วรัน `go run ./cmd/api` ใน `apps/api`
โดยตั้ง `DATABASE_URL` และ `REDIS_ADDR` ให้ชี้มาที่เครื่องตัวเอง

## Deploy

ดู [docs/deploy-vps.md](docs/deploy-vps.md)

## LIFF

1. สร้าง LIFF app ใน [LINE Developers Console](https://developers.line.biz/console/)
   (scopes: `profile`, `openid` และ `chat_message.write` ถ้าทดสอบ sendMessages)
2. ใส่ LIFF ID ใน `VITE_LIFF_ID` ของ `.env` (root) หรือ `apps/liff/.env` ตอนรันแยก
3. ตั้ง Endpoint URL เป็น `https://<LIFF_DOMAIN>`
