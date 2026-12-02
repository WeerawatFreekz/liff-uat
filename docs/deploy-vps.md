# Deploy บน VPS เครื่องเดียว

ทุก service แยก container กัน แต่รันบนเครื่องเดียวด้วย Docker Compose
ตอน traffic โตขึ้นค่อยย้ายแต่ละ container ออกไปทีละตัวโดยไม่ต้องแก้โค้ด

## Container ในระบบ

| Container | หน้าที่ | เปิดออกอินเทอร์เน็ต |
|---|---|---|
| `caddy` | Reverse proxy, HTTPS อัตโนมัติ (Let's Encrypt), security headers | ✅ port 80/443 เท่านั้น |
| `api` | Go API (ไม่เก็บ state เพิ่มจำนวนได้) | ❌ |
| `worker` | Go worker ประมวลผลงานจากคิว (Redis Streams) | ❌ |
| `admin` | หน้าเว็บ Admin (React) | ❌ |
| `liff` | หน้าเว็บ LIFF | ❌ |
| `pgbouncer` | Connection pool หน้า Postgres | ❌ (network ภายในเท่านั้น) |
| `postgres` | ฐานข้อมูล (Row-Level Security แยกข้อมูลแต่ละร้าน) | ❌ (network ภายในเท่านั้น) |
| `redis` | Cache + คิว (Valkey) | ❌ (network ภายในเท่านั้น) |

`postgres`, `pgbouncer`, `redis` อยู่ใน network `backend` ที่ตั้งเป็น `internal`
คือออกอินเทอร์เน็ตไม่ได้และไม่มีใครจากข้างนอกเข้าถึงได้

## สเปก VPS แนะนำ

- เริ่มต้น: 4 vCPU / 8 GB RAM / SSD 80 GB ขึ้นไป, Ubuntu 24.04 LTS
- ผลรวม memory limit ของทุก container ใน `compose.yaml` ประมาณ 4 GB เหลือที่ให้ OS และ page cache ของ Postgres

## ขั้นตอน

### 1. เตรียมเครื่อง

```bash
# ติดตั้ง Docker (official script)
curl -fsSL https://get.docker.com | sh
sudo usermod -aG docker $USER   # logout/login ใหม่หลังคำสั่งนี้

# Firewall: เปิดแค่ SSH, HTTP, HTTPS
sudo ufw allow OpenSSH
sudo ufw allow 80/tcp
sudo ufw allow 443/tcp
sudo ufw allow 443/udp
sudo ufw enable
```

> Docker เขียน iptables เองและข้าม ufw ได้ ใน `compose.yaml` จึงให้แค่ `caddy` เปิด port
> อย่าเพิ่ม `ports:` ให้ postgres หรือ redis

### 2. DNS

ชี้ A record ทั้ง 3 ชื่อมาที่ IP ของ VPS เช่น

```
api.example.com    → <VPS IP>
admin.example.com  → <VPS IP>
liff.example.com   → <VPS IP>
```

### 3. ตั้งค่าและรัน

```bash
git clone https://github.com/WeerawatFreekz/liff-uat.git platform
cd platform
cp .env.example .env
nano .env          # ใส่โดเมนจริง, รหัสผ่าน (สุ่มใหม่ทุกตัว), VITE_LIFF_ID
chmod 600 .env

docker compose up -d --build
docker compose ps
```

Caddy จะขอ certificate จาก Let's Encrypt ให้อัตโนมัติในครั้งแรก

### 4. ตรวจสอบ

```bash
curl https://api.example.com/healthz     # {"status":"ok"}
curl https://api.example.com/readyz      # {"db":"ok","redis":"ok"}
docker compose logs -f api
```

## อัปเดตเวอร์ชัน

```bash
git pull
docker compose up -d --build
docker image prune -f
```

## Backup ฐานข้อมูล

ตั้ง cron ทุกคืน (เก็บไว้นอกเครื่องด้วย เช่น S3 / R2 / Backblaze)

```bash
# /etc/cron.d/pg-backup
0 2 * * * deploy cd /home/deploy/platform && docker compose exec -T postgres pg_dump -U postgres -Fc platform > /backup/platform-$(date +\%F).dump
```

ทดสอบ restore อย่างน้อยเดือนละครั้ง backup ที่ไม่เคยทดสอบ restore ถือว่ายังไม่มี

## เพิ่มกำลังบนเครื่องเดิม

```bash
docker compose up -d --scale worker=3    # worker เพิ่มได้ทันที
```

`api` เพิ่มจำนวนได้เช่นกัน (ไม่เก็บ state) แต่ต้องแก้ Caddy ให้กระจายโหลด
ส่วนมากเครื่องเดียวจะตันที่ Postgres ก่อน ให้ดูขั้นตอนถัดไป

## ย้ายออกจากเครื่องเดียว (ตอน traffic โต)

ทำทีละขั้นตามจุดที่ตันก่อน แต่ละขั้นแก้แค่ `.env` หรือ `compose.yaml`

1. **Postgres → Managed DB** (AWS RDS / Cloud SQL) เปลี่ยน `DB_HOST` ของ pgbouncer
2. **Redis → Managed** (ElastiCache / Memorystore) เปลี่ยน `REDIS_ADDR`
3. **admin / liff → CDN** (Cloudflare Pages / S3 + CloudFront) เอา static build ไปวาง
4. **api / worker → หลายเครื่อง** หลัง load balancer (ECS Fargate / Cloud Run / Kubernetes)

## Checklist ความปลอดภัยก่อนเปิดจริง

- [ ] รหัสผ่านใน `.env` สุ่มใหม่ทั้งหมด, `.env` เป็น `chmod 600`
- [ ] SSH ใช้ key เท่านั้น ปิด password login และ root login
- [ ] เปิด unattended-upgrades ให้ OS อัปเดต security patch เอง
- [ ] ทดสอบ CSP ของ LIFF ในแอป LINE จริง (ดู `infra/caddy/Caddyfile`)
- [ ] Backup อัตโนมัติ + ทดสอบ restore
- [ ] Monitoring อย่างน้อย uptime check ที่ `/readyz`
