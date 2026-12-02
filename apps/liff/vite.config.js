import { defineConfig } from 'vite';

export default defineConfig({
  server: {
    host: true,
    port: 5173,
    // อนุญาตให้เปิดผ่าน tunnel (เช่น ngrok) ตอนทดสอบใน LINE
    allowedHosts: true,
  },
});
