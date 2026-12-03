# ยืนยันเบอร์โทร + แคมเปญรับสิทธิ์ (คิว)

## Flow ผู้ใช้ (LIFF)

1. เปิด LIFF → login LINE อัตโนมัติ (API ตรวจ ID token กับ LINE เอง ไม่เชื่อ userId จาก browser)
2. ครั้งแรก: กรอกเบอร์มือถือ + ติ๊กยินยอม (PDPA) → รับ OTP ทาง SMS → ยืนยัน
   - 1 เบอร์ ผูกได้ 1 บัญชี LINE, ขอ OTP ได้ 1 ครั้ง/นาที, 5 ครั้ง/วัน, กรอกผิดได้ 5 ครั้ง
   - เบอร์เก็บแบบเข้ารหัส (AES-GCM) + hash สำหรับตรวจซ้ำ ใช้กุญแจ `DATA_KEY`
3. หน้าแคมเปญ (`?c=<campaignId>`): รูป, รายละเอียด, สิทธิ์คงเหลือ, นับถอยหลังตามเวลา server
4. กด **รับสิทธิ์** → ได้เลขคิวทันที (Redis) → หน้าคิวอัปเดตทุก ~1.5 วิ
5. Worker ไล่คิวตามลำดับ ให้สิทธิ์จนเต็ม แล้วปิดรับ → ผล **รับสิทธิ์สำเร็จ** / **สิทธิ์เต็มแล้ว**
6. **สิทธิ์ของฉัน**: สิทธิ์ที่ได้ทุกร้าน (ต่อไปจะเปิดดู/ใช้ในแอป)

ลิงก์ที่ส่งให้ลูกค้า: `https://miniapp.line.me/<LIFF_ID>?c=<campaignId>`

## ตั้ง SMS (ThaiBulkSMS)

ThaiBulkSMS มี 2 แบบ เลือกตามกุญแจที่มี (ใส่ใน `.env` บน server เท่านั้น ห้ามใส่ในโค้ด/แชท):

| แบบ | ได้กุญแจจาก | `.env` |
|---|---|---|
| **OTP Manager** (แนะนำ: ThaiBulkSMS สร้าง+ตรวจรหัสให้) | otp-manager.thaibulksms.com → App → **App Key / App Secret** | `OTP_PROVIDER=thaibulksms-otp` |
| SMS API (ระบบสร้างรหัสเอง) | dashboard → API Key → **API Key / API Secret** + ชื่อผู้ส่งที่อนุมัติแล้ว | `OTP_PROVIDER=thaibulksms-sms`, `THAIBULKSMS_SENDER=...` |

```env
OTP_PROVIDER=thaibulksms-otp
THAIBULKSMS_KEY=<App Key>
THAIBULKSMS_SECRET=<App Secret>
```

ข้อความ SMS / ความยาวรหัส / อายุรหัส ของ OTP Manager ตั้งในหน้า App ของ ThaiBulkSMS
(ฝั่งเราก็หมดอายุ 5 นาทีเช่นกัน). `OTP_PROVIDER=console` จะไม่ส่ง SMS แค่เขียนรหัสลง log (ทดสอบเท่านั้น
และ server ไม่ยอมรันถ้า `APP_ENV=production`).

## จัดการแคมเปญ (หน้า Admin)

เปิด `https://<ADMIN_DOMAIN>` แล้วใส่ `ADMIN_TOKEN` จาก `.env` (token อยู่แค่ในแท็บนั้น ปิดแท็บก็ออกจากระบบ)

- **สร้างแคมเปญ**: เลือกร้าน (หรือสร้างร้านใหม่), ชื่อ, รายละเอียด, ลิงก์รูป `https://` (16:9),
  จำนวนสิทธิ์, เวลาเปิด–ปิดเป็นเวลาไทย แล้วกด **เผยแพร่** หรือ **บันทึกฉบับร่าง** (ลูกค้ายังมองไม่เห็น)
- **คัดลอกลิงก์**: ได้ลิงก์ `https://miniapp.line.me/<LIFF_ID>?c=<id>` ส่งให้ลูกค้าได้เลย
- **ผู้ได้สิทธิ์**: รายชื่อ LINE, คิว, เบอร์แบบปิดบางส่วน, เวลา และดาวน์โหลด CSV
- **แก้ไข / ปิด / เปิดอีกครั้ง**: แก้ข้อความ รูป และเวลาปิดได้ตลอด
  แต่ **จำนวนสิทธิ์และเวลาเปิดแก้ไม่ได้เมื่อมีคนเข้าคิวแล้ว** (เพื่อไม่ให้คิวที่มีอยู่เสียความยุติธรรม)
- ตัวเลขในหน้ารายการอัปเดตเองทุก 10 วินาที

ยังสร้างผ่าน API ตรงได้ (เช่นทำเป็นสคริปต์):

```bash
curl -X POST https://api-uat.sluxpop.com/v1/admin/campaigns \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H 'Content-Type: application/json; charset=utf-8' \
  --data-binary @campaign.json      # ไฟล์ UTF-8, เวลาเป็น UTC (10:00 ไทย = 03:00:00Z)
```

## ทำไมรับคนเยอะได้

- หน้าแคมเปญอ่านฐานข้อมูลไม่เกินวินาทีละครั้งต่อ API 1 ตัว (cache ในหน่วยความจำ คนเปิดพร้อมกันกี่คนก็รวมเป็น query เดียว)
- ปุ่มรับสิทธิ์แตะแค่ Redis (Lua script เดียว: กันกดซ้ำ, แจกเลขคิว, ต่อท้าย stream) ไม่แตะฐานข้อมูล
- คนที่มาหลังคิวเกิน `2 × จำนวนสิทธิ์ + 50` ได้คำตอบ "เต็ม" ทันที
- Worker ตัดสินทีละ batch (200) ใน transaction เดียว, ล็อกแถวแคมเปญ, มี UNIQUE (campaign, user) กันได้ซ้ำ
- เพิ่ม worker ได้ (`--scale worker=3`): 1 แคมเปญมี worker ทำงานได้ทีละตัว (Redis lock) จึงไม่แซงคิว

ทดสอบบนเครื่อง (Docker Desktop, Windows): 3,000 คนแย่ง 100 สิทธิ์พร้อมกัน → ได้ 100 คนพอดี
คิวที่ 1–100, ไม่มีใครได้ซ้ำ, ทุกคนรู้ผลภายใน 1.4 วินาที

```bash
# ต้องรัน API ที่ AUTH_DEV_BYPASS=true และ OTP_FIXED_CODE=123456 (เครื่องตัวเองเท่านั้น)
cd apps/api && go run ./cmd/loadtest -admin $ADMIN_TOKEN -users 3000 -capacity 100
```
