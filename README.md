# liff-uat

LIFF app สำหรับทดสอบ (UAT) สร้างด้วย [Vite](https://vite.dev) + [LINE LIFF SDK](https://developers.line.biz/en/docs/liff/)

หน้าเว็บแสดงข้อมูลโปรไฟล์ผู้ใช้, ข้อมูล environment ของ LIFF และปุ่มทดสอบ API หลัก ๆ
(login/logout, sendMessages, shareTargetPicker, scanCodeV2, closeWindow)

## เริ่มต้น

1. สร้าง LIFF app ใน [LINE Developers Console](https://developers.line.biz/console/)
   (Provider → LINE Login channel → แท็บ LIFF → Add)
   - Endpoint URL: URL ที่ deploy ไว้ (ต้องเป็น HTTPS)
   - Scopes: `profile`, `openid` (และ `chat_message.write` ถ้าจะทดสอบ sendMessages)
2. ตั้งค่า LIFF ID

   ```powershell
   Copy-Item .env.example .env
   ```

   แล้วแก้ `VITE_LIFF_ID` ใน `.env`
3. ติดตั้งและรัน

   ```powershell
   npm install
   ```

   ```powershell
   npm run dev
   ```

## ทดสอบในแอป LINE

LIFF ต้องเปิดผ่าน HTTPS ถ้าจะทดสอบจากเครื่องตัวเอง ใช้ tunnel เช่น ngrok:

```powershell
ngrok http 5173
```

แล้วตั้ง Endpoint URL ของ LIFF app เป็น URL ของ ngrok จากนั้นเปิด `https://liff.line.me/<LIFF_ID>` ในแชท LINE

## Build / Deploy

```powershell
npm run build
```

ผลลัพธ์อยู่ในโฟลเดอร์ `dist/` นำไป deploy บน static hosting ที่เป็น HTTPS (Netlify, Vercel, Firebase Hosting, GitHub Pages ฯลฯ)
โดยตั้ง environment variable `VITE_LIFF_ID` ตอน build

## โครงสร้าง

```
index.html        หน้าหลัก
src/main.js       logic ของ LIFF (init, profile, actions)
src/style.css     สไตล์
vite.config.js    ตั้งค่า dev server
.env.example      ตัวอย่างตัวแปร environment
```
