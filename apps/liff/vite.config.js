import https from 'node:https';
import { defineConfig } from 'vite';

// `npm run dev` talks to the API through this proxy, so the page and the
// API share one origin just like behind Caddy. Point it elsewhere with
// API_PROXY=https://api-uat.example.com npm run dev
const apiTarget = process.env.API_PROXY || 'https://api.localhost';
const local = new URL(apiTarget).hostname.endsWith('.localhost');

// *.localhost is always this machine, but not every OS resolver knows that.
const localAgent = new https.Agent({
  lookup: (host, opts, cb) => (opts?.all ? cb(null, [{ address: '127.0.0.1', family: 4 }]) : cb(null, '127.0.0.1', 4)),
});

export default defineConfig({
  server: {
    host: true,
    fs: { allow: ['.', '../api/internal/apptexts'] }, // the list of texts
    port: 5173,
    // อนุญาตให้เปิดผ่าน tunnel (เช่น ngrok) ตอนทดสอบใน LINE
    allowedHosts: true,
    proxy: {
      '/v1': {
        target: apiTarget,
        changeOrigin: true,
        // Caddy's local certificates are self-signed; only skip checks for *.localhost.
        secure: !local,
        agent: local ? localAgent : undefined,
      },
    },
  },
});
