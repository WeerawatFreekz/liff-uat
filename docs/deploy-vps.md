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

## เลือกโหมด

| โหมด | ใช้เมื่อ | ทำตาม |
|---|---|---|
| **Direct** | เครื่องว่าง ไม่มีโปรแกรมอื่นใช้ port 80/443 | ขั้นตอนด้านล่างตั้งแต่ข้อ 1 |
| **Behind nginx** | เครื่องมี nginx (เว็บอื่น) ใช้ port 80/443 อยู่แล้ว เช่นเครื่อง playground | [หัวข้อ "รันหลัง nginx ที่มีอยู่"](#รันหลัง-nginx-ที่มีอยู่) |

เช็กว่า port ว่างไหม: `ss -ltnp | grep -E ':(80|443)\s' || echo free`

## ขั้นตอน (โหมด Direct)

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
app.example.com    → <VPS IP>   # แอปลูกค้าบนเว็บ (WEB_DOMAIN)
vendor.example.com → <VPS IP>   # หลังบ้านร้าน (VENDOR_DOMAIN)
account.example.com → <VPS IP>  # บัญชีร้าน แพ็กและบิล (ACCOUNT_DOMAIN)
example.com        → <VPS IP>   # เว็บไซต์หลัก (SITE_DOMAIN)
```

เพิ่มชื่อ `VENDOR_DOMAIN` และ `ACCOUNT_DOMAIN` ใน Turnstile widget (Cloudflare > Turnstile > Hostnames) และใน `TURNSTILE_HOSTNAME` ถ้าตั้งไว้ ไม่อย่างนั้นหน้าเข้าระบบของร้านจะส่ง OTP ไม่ได้

ทำแบบเดียวกันกับ `SITE_DOMAIN` (และ `www.` ถ้าใช้) สำหรับใบสมัครที่ `/apply` ไม่อย่างนั้นจะส่งใบสมัครไม่ได้

### 3. ตั้งค่าและรัน

```bash
git clone https://github.com/WeerawatFreekz/liff-uat.git platform
cd platform
cp .env.example .env
nano .env          # ใส่โดเมนจริง, รหัสผ่าน (สุ่มใหม่ทุกตัว), VITE_LIFF_ID, CADDY_BIND=0.0.0.0
chmod 600 .env

docker compose up -d --build
docker compose ps
```

Caddy จะขอ certificate จาก Let's Encrypt ให้อัตโนมัติในครั้งแรก

### 4. ตรวจสอบ

```bash
curl https://api.example.com/healthz     # {"status":"ok"}
docker compose exec caddy wget -qO- http://api:8080/readyz   # {"db":"ok","redis":"ok"} (เปิดจากข้างนอกไม่ได้)
docker compose logs -f api
```

### Log (container `logs`)

- ทุก request มีรหัสอ้างอิง `R-XXXXXXXX` (header `X-Request-Id` และ `ref` ใน error) ค้นใน log ได้ทันที
  ```bash
  docker compose logs api --since 2h | grep R-7F3K2Q9M
  ```
- Activity log (ใครทำอะไร) และสำเนา System log ของทุก container อยู่ใน volume `platform_logs_data`
  - `activity/YYYY/MM/DD.jsonl` ไฟล์ต่อ hash: ตรวจว่าไม่มีใครแก้ด้วย
    `docker compose exec logs /app/logkeeper -verify`
  - `system/<service>/YYYY/MM/DD.jsonl`
- container `logs` อ่านไฟล์ log ของ Docker จาก `/var/lib/docker/containers` แบบอ่านอย่างเดียว ถ้าเครื่องตั้ง Docker data-root ไว้ที่อื่น ต้องแก้ path ใน `compose.yaml`
- ยังไม่ส่งขึ้น R2 และยังไม่ลบไฟล์เก่า: ดูพื้นที่ด้วย `docker system df -v | grep logs_data`

## รันหลัง nginx ที่มีอยู่

nginx เดิมยังเป็นทางเข้าหลัก (port 80/443 และ HTTPS ด้วย certbot) แล้วส่งต่อ
เฉพาะ 3 โดเมนของ platform ไปที่ Caddy ที่ `127.0.0.1:8081` เว็บอื่นบน nginx ไม่ถูกแตะ
และเพดาน RAM ของ container ลดลงให้พอดีเครื่อง 4 GB (รวม ~2.2 GB)

```
อินเทอร์เน็ต → nginx (80/443) ─┬─ เว็บเดิม
                               └─ api/admin/liff.<domain> → 127.0.0.1:8081 → Caddy → containers
```

ก่อนเริ่ม: DNS ทั้ง 3 ชื่อชี้มาที่ IP ของเครื่องแล้ว และเช็กว่าชื่อไม่ซ้ำกับเว็บเดิม
(`nginx -T 2>/dev/null | grep server_name`)

```bash
# 1. โค้ด + .env
cd /opt
git clone https://github.com/WeerawatFreekz/liff-uat.git platform
cd platform
cp .env.example .env
for k in POSTGRES_PASSWORD APP_DB_PASSWORD REDIS_PASSWORD; do
  sed -i "s|^$k=.*|$k=$(openssl rand -base64 32 | tr -d '/+=')|" .env
done
sed -i 's|^# COMPOSE_FILE=|COMPOSE_FILE=|; s|^# CADDY_HTTP_PORT=|CADDY_HTTP_PORT=|' .env
chmod 600 .env
nano .env    # แก้ API_DOMAIN, ADMIN_DOMAIN, LIFF_DOMAIN, VITE_LIFF_ID

# 2. รัน container (Caddy จะฟังแค่ 127.0.0.1:8081)
docker compose up -d --build
curl -s -H "Host: $(grep ^API_DOMAIN .env | cut -d= -f2)" http://127.0.0.1:8081/healthz

# 3. ตั้ง nginx: แก้ yourdomain.com เป็นโดเมนจริงก่อน
cp infra/nginx-host/platform.conf /etc/nginx/sites-available/platform.conf
nano /etc/nginx/sites-available/platform.conf
ln -s /etc/nginx/sites-available/platform.conf /etc/nginx/sites-enabled/
nginx -t && systemctl reload nginx

# 4. HTTPS (certbot แก้ไฟล์ platform.conf ให้เอง)
apt install -y certbot python3-certbot-nginx   # ถ้ายังไม่มี
certbot --nginx -d api.yourdomain.com -d admin.yourdomain.com -d liff.yourdomain.com

# 5. เช็ก
curl https://api.yourdomain.com/healthz
```

ถ้า `nginx -t` ไม่ผ่าน **อย่า reload** ให้ลบลิงก์ใน `sites-enabled` ก่อน เว็บเดิมจะไม่ได้รับผลกระทบ

เมื่อย้ายไปเครื่องใหม่ที่ไม่มี nginx: ลบ 2 บรรทัด `COMPOSE_FILE` และ `CADDY_HTTP_PORT` ใน `.env` แล้วใส่ `CADDY_BIND=0.0.0.0` ก็กลับเป็นโหมด Direct

## ปรับขนาด Redis

ค่าเริ่มต้นของ Redis (Valkey) คือ RAM 256 MB และ CPU 0.5 core ซึ่งพอสำหรับเครื่อง 2–4 GB ถ้าเครื่องใหญ่กว่านี้ ให้ใส่ใน `.env`:

| ตัวแปร | ค่าเริ่มต้น | ตัวอย่างเครื่อง 8 GB / 4 core |
|---|---|---|
| `REDIS_MEM_LIMIT` | `384M` | `2G` (RAM ที่ container ใช้ได้) |
| `REDIS_MAXMEMORY` | `256mb` | `1536mb` (ราว 75 % ของบรรทัดบน ส่วนที่เหลือเผื่อตอนเขียนไฟล์สำรอง) |
| `REDIS_CPUS` | `0.50` | `1.0` |
| `REDIS_IO_THREADS` | `1` | `1` (ใส่ 2–4 เมื่อ `REDIS_CPUS` ตั้งแต่ 2 ขึ้นไป) |

```bash
docker compose up -d redis                                   # ใช้ค่าใหม่ (คิวไม่หาย: เก็บลงดิสก์)
docker compose exec redis valkey-cli info memory | grep -E "used_memory_human|maxmemory_human"
```

- คนในคิว 1 คน ใช้ราว 0.4 KB คิวหนึ่งรับคนได้ไม่เกิน 2 เท่าของจำนวนสิทธิ์ + 50 คน
- ข้อมูลคิวของคูปองที่จบแล้ว ถูกลบเองหลังปิดรับ 7 วัน (หน้าคิวไปอ่านผลจาก Postgres แทน)
- ถ้า Redis เต็ม จะ **ไม่รับข้อมูลใหม่** (ตั้ง `noeviction` ไว้ เพื่อไม่ให้คิวหายเงียบๆ) ให้ดู `used_memory` เป็นระยะ
- ช่วงคนกดพร้อมกัน ตัวที่ตันก่อนมักเป็น CPU ของ `api` และ `caddy` มากกว่า Redis (ดูหัวข้อถัดไป)

## ปรับ CPU / RAM ของ container อื่น

ค่าเริ่มต้นเหมาะกับเครื่อง 4 core ถ้าเครื่องใหญ่กว่านี้ ใส่ใน `.env` แล้ว `docker compose up -d` (สร้าง container ใหม่เฉพาะตัวที่ค่าเปลี่ยน):

| ตัวแปร | ค่าเริ่มต้น | ตัวอย่างเครื่อง 8 core / 10 GB ที่มีเว็บอื่นอยู่ด้วย |
|---|---|---|
| `API_CPUS` / `API_MEM_LIMIT` | `1.0` / `512M` | `3.0` / `1G` |
| `CADDY_CPUS` / `CADDY_MEM_LIMIT` | `0.50` / `256M` | `3.0` / `512M` |
| `WORKER_CPUS` / `WORKER_MEM_LIMIT` | `1.0` / `512M` | `1.0` / `512M` |
| `POSTGRES_CPUS` / `POSTGRES_MEM_LIMIT` | `2.0` / `2G` | `2.0` / `2G` |

- เครื่องที่ใช้ `compose.behind-nginx.yaml` (มี nginx อยู่หน้า) ค่าเริ่มต้นจะต่ำกว่านี้ (API 256M, Worker 0.5 core, Redis 128mb / 192M, Postgres 1.5 core / 1G) แต่ตัวแปรใน `.env` ใช้ได้เหมือนกัน
- เป็น "เพดาน" ไม่ใช่การจองไว้ ตอนว่าง container ไม่ได้กิน CPU ตามนี้ แต่ถ้าตั้งรวมกันเกินจำนวน core ช่วงพีคจะแย่ง CPU กับเว็บอื่นในเครื่อง
- API (Go 1.26) ปรับจำนวน thread ตามเพดาน CPU เอง ไม่ต้องตั้งอย่างอื่นเพิ่ม
- ดูการใช้จริงช่วงทดสอบด้วย `docker stats` ถ้า `api` ชนเพดานตลอด ค่อยเพิ่มทีละ 1 core

## nginx บนเครื่อง (โหมดหลัง nginx): รับคนพร้อมกันเยอะ

ค่าตั้งต้นของ Ubuntu (`worker_connections 768`) รับคนพร้อมกันได้ราว 3,000 คน (ทุกคนใช้ 2 connection: ฝั่งมือถือและฝั่ง Caddy) เกินจากนั้นได้ error แทนหน้า "เต็มแล้ว" ตั้งไว้ก่อนเปิดแคมเปญใหญ่:

```bash
cp /etc/nginx/nginx.conf /etc/nginx/nginx.conf.bak.$(date +%F)
sed -i 's/worker_connections 768;/worker_connections 16384;/' /etc/nginx/nginx.conf
sed -i 's/^worker_processes auto;/worker_processes auto;
worker_rlimit_nofile 65535;/' /etc/nginx/nginx.conf
nginx -t && systemctl reload nginx
# ทุก worker ของ nginx เครื่องนี้ต้องได้ 65535 (pgrep -f อาจเจอ nginx ใน container อื่น)
for p in $(pgrep -P $(cat /run/nginx.pid)); do grep 'open files' /proc/$p/limits; done
```

## Load test

`scripts/loadtest-uat.sh [คน] [ที่นั่ง] [กดพร้อมกัน]` รันบนเครื่อง server สร้างชุดระบบชั่วคราว (project `loadtest`, ฐานข้อมูลใหม่, เปิดได้แค่ 127.0.0.1:8091, ไม่ผ่าน LINE ไม่ส่ง SMS) ใช้ขนาด CPU / RAM จาก `.env` เดียวกัน แล้วลบทิ้งเมื่อจบ รันช่วงคนใช้น้อย เพราะแย่ง CPU กับเว็บอื่นในเครื่อง

ผลบน UAT (8 core, 4 ธ.ค. 2026, ตัวยิงอยู่เครื่องเดียวกัน, ไม่รวม HTTPS ของ nginx):

| คน / ที่นั่ง | Caddy | claims/s | p99 | ทุกคนรู้ผลใน | ผล |
|---|---|---|---|---|---|
| 2,000 / 100 | 1 core | 2,007 | 0.96 s | 1.3 s | PASS |
| 5,000 / 200 | 1 core | 1,957 | 2.48 s | 3.2 s | PASS |
| 5,000 / 200 | 2 core | 3,464 | 1.40 s | 1.9 s | PASS |
| 10,000 / 500 | 2 core | 3,731 | 2.48 s | 3.8 s | PASS |
| 20,000 / 1,000 | 2 core, 512M | 1,997 | 9.14 s | 12.4 s | PASS |
| 20,000 / 1,000 | 3 core, 512M | 2,914 | 4.50 s | 9.3 s | PASS |

คอขวดคือ Caddy (Redis ~50%, worker ~3%, การกดรับสิทธิ์ไม่แตะ Postgres) ทุกรอบ 0 error ผู้ชนะครบตามที่นั่ง
- Caddy ที่ 256M ชนเพดาน RAM เมื่อมีคนกดพร้อมกันเกิน ~1,000 connection (รอบ 20k รอบแรกได้ 502 ไป 1,427 ครั้ง) ใช้ 512M
- ที่ 20k เครื่องเหลือ CPU ว่างไม่ถึง 10% ถ้าต้องการเร็วกว่านี้ ทางถัดไปคือให้ nginx ส่งตรงไป API (ไม่ผ่าน Caddy) หรือเครื่องใหญ่ขึ้น

## รูปภาพ (Cloudflare R2)

Admin อัปโหลดรูปคูปอง / แบนเนอร์ได้เอง รูปเก็บใน R2 และส่งให้ผู้ใช้ผ่าน CDN ของ Cloudflare (ไม่ผ่าน Caddy ของเครื่องนี้)

- API แปลงทุกรูปใหม่ก่อนเก็บ: รับ JPG / PNG / GIF / WebP ไม่เกิน 8 MB, ย่อด้านยาวไม่เกิน 1600 px, ลบ EXIF / GPS, เป็น JPEG (PNG ถ้ามีพื้นใส)
- ชื่อไฟล์เป็น hash ของเนื้อรูป (`/i/<hash>.jpg`) ตั้ง cache 1 ปี รูปเดิมอัปซ้ำได้ที่อยู่เดิม
- เมื่อเปิดใช้แล้ว API รับเฉพาะรูปจากโดเมนรูปของเรา (ลิงก์เว็บอื่นถูกปฏิเสธ)

**ตั้งค่า (ครั้งเดียว)**

1. Cloudflare > R2 > สร้าง bucket (UAT `sluxpop-img-uat`, Prod `sluxpop-img` แยกกัน) location hint APAC, ไม่เปิด `r2.dev`
2. Bucket > Settings > Custom Domains: ผูก `img-uat.sluxpop.com` (ระเบียนนี้เป็นเมฆสีส้มได้ ตัวอื่นเป็น DNS only)
3. R2 > Manage API tokens > Create: **Object Read & Write**, เลือกเฉพาะ bucket นี้ จด Access Key ID / Secret (แสดงครั้งเดียว)
4. ใส่ใน `.env` บน server (secret ห้ามส่งในแชท / commit):
   ```bash
   cd /opt/platform
   read -rsp "R2 Access Key ID: " A; echo; read -rsp "R2 Secret: " S; echo
   sed -i '/^R2_ACCESS_KEY_ID=/d;/^R2_SECRET_ACCESS_KEY=/d' .env
   printf 'R2_ACCESS_KEY_ID=%s\nR2_SECRET_ACCESS_KEY=%s\n' "$A" "$S" >> .env; unset A S
   cat >> .env <<'X'
   R2_ACCOUNT_ID=<Account ID ใน URL ของ dashboard>
   R2_BUCKET=sluxpop-img-uat
   IMAGE_PUBLIC_URL=https://img-uat.sluxpop.com
   X
   docker compose up -d --build api admin
   docker compose logs --tail 5 api | grep "image uploads"
   ```
5. ย้ายรูปเก่าที่เป็นลิงก์เว็บอื่นเข้า bucket (รันซ้ำได้ ตัวที่ย้ายแล้วจะข้าม):
   `docker compose exec api /app/api -images-import`
   รูปที่เก็บไว้ก่อนมีรูปขนาดเล็ก (การ์ดในแอป 640 px): `docker compose exec api /app/api -images-small` สร้างเฉพาะที่ขาด ไม่ลบอะไร รันซ้ำได้
6. เมื่อไม่มีลิงก์เว็บอื่นเหลือ ให้ CSP รับรูปจากโดเมนเราอย่างเดียว:
   `echo 'IMG_SRC=https://img-uat.sluxpop.com' >> .env && docker compose up -d caddy`
   (LIFF ยังรับรูปโปรไฟล์ LINE จาก `*.line-scdn.net` เสมอ)

ปิดการอัปโหลด: ลบ `R2_BUCKET` ออกจาก `.env` แล้ว `docker compose up -d api` Admin จะกลับไปใส่ลิงก์รูปเหมือนเดิม

## ค้นหาคูปอง (LIFF)

ค้นหาใช้งานได้ทันทีหลัง deploy แบบไม่ต้องตั้งค่าอะไรเพิ่ม และมีครบสามอย่างนี้:
- พิมพ์ผิดเล็กน้อยก็เจอ
- ลืมเปลี่ยนภาษาแป้นพิมพ์ก็เจอ (`o;f` = นวด)
- ค้นด้วยคำพ้องความหมายได้ (แก้คำพ้องได้ที่หน้า "การค้นหา" ใน Admin)

เปิดเพิ่มได้อีก 2 ส่วน ทั้งสองส่วนไม่บังคับ:

**1. ค้นตามความหมาย (BGE-M3 บนเครื่องเรา):** ต้องมี RAM ว่างอย่างน้อย 3 GB ก่อนเปิด ดูได้ด้วย `free -h`

```bash
cd /opt/platform
echo 'COMPOSE_PROFILES=search' >> .env          # ให้ docker compose รวม service embed ทุกครั้ง
echo 'EMBED_URL=http://embed/v1' >> .env
docker compose up -d embed                      # ครั้งแรกจะดาวน์โหลดโมเดล ~2.3 GB
docker compose logs -f embed                    # รอจนขึ้น "Ready" แล้วกด Ctrl+C
docker compose up -d api worker
docker compose logs --tail 20 worker | grep -i embed   # ต้องเห็น "campaigns embedded"
```

**2. ให้โมเดลภาษาอ่านประโยคยาว (เช่น "ชาบูที่ไม่ใช่บุฟเฟ่ต์", "กาแฟหรือชา"):**
- ใช้ได้กับ API แบบ OpenAI-compatible ทุกเจ้า หรือโมเดลที่รันบนเครื่องเอง (Ollama, vLLM, llama.cpp)
- ระบบส่งไปเฉพาะข้อความที่พิมพ์ค้น ไม่ส่งตัวตนลูกค้า
- ถ้าใช้ Typhoon: Typhoon แจ้งว่าเก็บข้อมูลการใช้งานไปปรับปรุงโมเดล ต้องเขียนเรื่องนี้ไว้ในนโยบายความเป็นส่วนตัวด้วย

แบบ API (Typhoon) ใส่แค่ key:

```bash
cd /opt/platform
read -rsp "API key: " K; echo
sed -i '/^LLM_API_KEY=/d' .env && printf 'LLM_API_KEY=%s\n' "$K" >> .env; unset K
docker compose up -d api
docker compose logs --tail 20 api | grep -i "search:"   # ต้องเห็น "long texts read by a language model"
```

เจ้าอื่น: เพิ่ม `LLM_URL=https://.../v1` และ `LLM_MODEL=...` ใน .env ด้วย

แบบรันบนเครื่องเอง (ไม่ต้องมี key): เช่น Ollama ที่ฟังพอร์ต 11434 บนเครื่องนี้ (ต้องตั้ง `OLLAMA_HOST=0.0.0.0` ให้ container เรียกถึง)

```bash
cd /opt/platform
sed -i '/^LLM_URL=/d;/^LLM_MODEL=/d;/^LLM_API_KEY=/d' .env
echo 'LLM_URL=http://host.docker.internal:11434/v1' >> .env
echo 'LLM_MODEL=qwen2.5:7b-instruct' >> .env
docker compose up -d api
```

- โมเดลบนเครื่องกิน RAM/CPU (7B ประมาณ 5 GB) เครื่องนี้ใช้ร่วมกับระบบอื่น ตรวจ `free -h` ก่อน
- คำตอบเก็บ cache 7 วันต่อข้อความ+โมเดล เปลี่ยนโมเดลแล้วจะถามใหม่เอง
- ดูจำนวนครั้งที่เรียก, tokens, เวลา, ล้มเหลว ได้ที่หน้า "การค้นหา" ใน Admin
- ชื่อเดิม `TYPHOON_API_KEY` / `TYPHOON_MODEL` ยังใช้ได้ (อ่านเมื่อไม่มีค่า `LLM_*`)

**หลายโมเดล (ตัวหลัก + ตัวสำรอง):** ตั้งได้สูงสุด 3 ตัว เรียงลำดับ ตัวแรกล่ม ช้า เกินโควตา หรือเครดิตหมด ตัวถัดไปตอบแทนในคำค้นเดียวกัน และพักตัวที่ล่มไว้ 1 นาที
- ตัวที่ 1: `LLM_URL` / `LLM_API_KEY` / `LLM_MODEL` / `LLM_REASONING_EFFORT`
- ตัวที่ 2, 3: `LLM_2_*`, `LLM_3_*` (ต้องมี URL และ MODEL ทุกตัว)
- ตัวแรกได้เวลา 70% ของ 5 วินาที (3.5 วินาที) เมื่อมีตัวสำรอง ที่เหลือเป็นของตัวถัดไป
- หน้า "การค้นหา" ใน Admin แสดงลำดับโมเดล และจำนวนครั้งที่ "ใช้ตัวสำรอง"

ตัวอย่าง: GPT-5 mini เป็นตัวหลัก, Typhoon สำรอง (ย้าย key Typhoon เดิมไปเป็นตัวที่ 2 โดยไม่แสดง key)

```bash
cd /opt/platform
cp .env .env.bak
sed -i -E '/^(LLM_URL|LLM_MODEL|LLM_2_URL|LLM_2_MODEL|LLM_2_API_KEY)=/d; s/^(LLM_API_KEY|TYPHOON_API_KEY)=/LLM_2_API_KEY=/' .env
printf 'LLM_2_URL=https://api.opentyphoon.ai/v1
LLM_2_MODEL=typhoon-v2.5-30b-a3b-instruct
' >> .env
read -rsp "OpenAI API key: " K; echo
printf 'LLM_URL=https://api.openai.com/v1
LLM_MODEL=gpt-5-mini
LLM_API_KEY=%s
' "$K" >> .env; unset K
grep -cE '^(LLM_API_KEY|LLM_2_API_KEY)=.+' .env   # ต้องได้ 2
docker compose up -d --force-recreate api
docker compose logs --tail 20 api | grep -i "search:"   # ต้องเห็น order 1 gpt-5-mini, order 2 typhoon
```

- key ของ OpenAI API ต่างจากแพ็กเกจ ChatGPT (Plus/Pro) ต้องสร้างที่ platform.openai.com และเติมเครดิต API แยก
- โมเดลตระกูล gpt-5 และ o-series เป็นแบบ "คิดก่อนตอบ" ระบบส่ง `reasoning_effort=minimal` ให้เอง เพื่อให้ตอบทันเวลา เปลี่ยนได้ด้วย `LLM_REASONING_EFFORT` (`low`, `medium`; `default` = ไม่ส่ง)
- เปลี่ยนชุดโมเดลแล้ว cache เดิมจะไม่ใช้ ถามใหม่ตามชุดใหม่

**ปิดทั้งสองส่วน:** ลบ `EMBED_URL` / `LLM_URL` / `LLM_API_KEY` / `TYPHOON_API_KEY` ออกจาก .env แล้วรัน `docker compose up -d api worker`
- การค้นหายังทำงานต่อได้ เหลือแค่การค้นแบบตัวอักษร
- ถ้าโมเดลล่ม ช้าเกิน 5 วินาที หรือเกินโควตา (ระบบจำกัดไว้ 150 ครั้ง/นาที) ระบบจะค้นแบบปกติให้อัตโนมัติ

## อัปเดตเวอร์ชัน

```bash
git pull
docker compose up -d --build
docker image prune -f
```

ถ้า `git pull` เปลี่ยน `infra/caddy/Caddyfile` ต้องสร้าง container ของ Caddy ใหม่ด้วย
(ไฟล์ถูก mount แบบไฟล์เดียว container จะยังเห็นไฟล์เก่าจนกว่าจะสร้างใหม่ และ `--build` ไม่แตะ Caddy):

```bash
docker compose up -d --force-recreate caddy
```

`migrate` รันก่อน api/worker ทุกครั้ง (ใช้ superuser แล้วจบ) ดูผลได้ที่ `docker compose logs migrate`.
ถ้าเวอร์ชันใหม่ต้องใช้ค่าใหม่ใน `.env` compose จะแจ้งชื่อค่าที่ขาดและไม่ยอมรัน

## Backup ฐานข้อมูล

สคริปต์อยู่ใน `scripts/` (เก็บไฟล์ที่ `/var/backups/platform` อ่านได้เฉพาะ root, เก็บย้อนหลัง 14 วัน)

```bash
sudo /opt/platform/scripts/db-backup.sh         # backup ตอนนี้
sudo /opt/platform/scripts/db-restore-test.sh   # ลอง restore ไฟล์ล่าสุดลงฐานข้อมูลชั่วคราว แล้วลบทิ้ง
```

ตั้งให้รันทุกคืนตี 2 และทดสอบ restore ทุกวันอาทิตย์ 03:30 ตามเวลาไทย (server ใช้เวลา UTC ซึ่งช้ากว่าไทย 7 ชั่วโมง ดูด้วย `date` ถ้าขึ้น `+07` ให้ใช้เวลาไทยตรงๆ):

```bash
cat > /etc/cron.d/platform-backup <<'CRON'
0 19 * * * root /opt/platform/scripts/db-backup.sh >> /var/log/platform-backup.log 2>&1
30 20 * * 6 root /opt/platform/scripts/db-restore-test.sh >> /var/log/platform-backup.log 2>&1
CRON
```

ไฟล์ backup มีข้อมูลส่วนบุคคล (เบอร์ถูกเข้ารหัสด้วย `DATA_KEY` แต่ชื่อ LINE ไม่ได้เข้ารหัส)
ถ้าคัดลอกออกนอกเครื่อง ให้เก็บใน storage ส่วนตัวเท่านั้น และเก็บ `DATA_KEY` แยกจากไฟล์ backup
backup ที่ไม่เคยทดสอบ restore ถือว่ายังไม่มี

ดูเวลาที่สำเร็จล่าสุดได้ใน Admin เมนู **สถานะระบบ**

## ลบ Docker build cache เก่า

การ build ทุกครั้งทิ้ง cache สะสมไว้ ตั้งให้ลบส่วนที่ไม่ได้ใช้เกิน 7 วัน ทุกวันอาทิตย์ 04:30 เวลาไทย (ไม่แตะข้อมูลหรือ container แต่มีผลกับ cache ของทุกโปรเจกต์บนเครื่อง):

```bash
cat > /etc/cron.d/docker-build-cache <<'CRON'
30 21 * * 6 root docker builder prune -f --filter until=168h >> /var/log/docker-prune.log 2>&1
CRON
chmod 644 /etc/cron.d/docker-build-cache
```

ห้ามใช้ `docker volume prune` หรือ `docker system prune --volumes` บนเครื่องนี้ เพราะอาจลบฐานข้อมูล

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
- [ ] Monitoring อย่างน้อย uptime check ที่ `/healthz` (API ยังทำงาน) และ `/v1/site/home` ของเว็บไซต์ (ฐานข้อมูลตอบ)
