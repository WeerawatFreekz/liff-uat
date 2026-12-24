import https from 'node:https';
import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// `npm run dev` sends /v1 to the API (same origin, like behind Caddy).
// Elsewhere: API_PROXY=https://api-uat.example.com npm run dev
const apiTarget = process.env.API_PROXY || 'https://api.localhost';
const local = new URL(apiTarget).hostname.endsWith('.localhost');

// *.localhost is always this machine, but not every OS resolver knows that.
const localAgent = new https.Agent({
  lookup: (_host, opts, cb) =>
    (opts as { all?: boolean })?.all ? cb(null, [{ address: '127.0.0.1', family: 4 }] as never, 4) : cb(null, '127.0.0.1', 4),
});

export default defineConfig({
  plugins: [react()],
  // Two pages: the console, and the executive dashboard for TVs.
  build: { rollupOptions: { input: ['index.html', 'screen.html'] } },
  server: {
    port: 5174,
    // The customers' app's icons are drawn here too (../liff/src/icons.json).
    fs: { allow: ['.', '../liff/src/icons.json', '../liff/public/og.png', '../vendor/src/sign.ts'] },
    proxy: {
      '/v1': {
        target: apiTarget,
        changeOrigin: true,
        // Caddy's local certificates are self-signed; only skip checks for *.localhost.
        secure: !local,
        agent: local ? localAgent : undefined,
        // changeOrigin rewrites Host to the API's; match Origin so the API's
        // same-origin check (CSRF guard) sees what it would behind Caddy.
        configure: (proxy) => {
          proxy.on('proxyReq', (req) => {
            if (req.getHeader('origin')) req.setHeader('origin', new URL(apiTarget).origin);
          });
        },
      },
    },
  },
});
