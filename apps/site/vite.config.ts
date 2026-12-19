import https from 'node:https';
import { resolve } from 'node:path';
import { defineConfig, type Plugin } from 'vite';
import { layout, type Links } from './build/layout';

// The public website (sluxpop.com): plain HTML pages, one folder each, with
// shared parts filled in at build time (build/layout.ts).
// Addresses come from the build (compose.yaml passes them per server).
const links: Links = {
  site: (process.env.VITE_SITE_URL || 'https://sluxpop.com').replace(/\/$/, ''),
  app: (process.env.VITE_APP_URL || 'https://app.sluxpop.com').replace(/\/$/, ''),
  account: (process.env.VITE_ACCOUNT_URL || 'https://account.sluxpop.com').replace(/\/$/, ''),
  contactEmail: process.env.VITE_CONTACT_EMAIL || '',
  contactLine: (process.env.VITE_CONTACT_LINE || '').startsWith('https://') ? process.env.VITE_CONTACT_LINE! : '',
};

// index.html is for customers (coupons); the rest is for businesses.
const pages = ['index.html', 'business/index.html', 'solutions/index.html', 'pricing/index.html', 'enterprise/index.html', 'partners/index.html', 'about/index.html', 'apply/index.html'];
// Drafts until a lawyer has checked them: built, marked noindex, left out of the sitemap.
const legal = ['terms', 'billing', 'privacy', 'partner'].map((p) => `legal/${p}/index.html`);
const inputs = [...pages, ...legal, '404.html']; // 404 is built but not listed in the sitemap

const site = (): Plugin => ({
  name: 'site-layout',
  transformIndexHtml: { order: 'pre', handler: (html, ctx) => layout(html, ctx.path, links) },
  // sitemap.xml lists the pages with the real address of this build.
  generateBundle() {
    const urls = pages.map((p) => `  <url><loc>${links.site}/${p.replace(/index\.html$/, '')}</loc></url>`).join('\n');
    this.emitFile({
      type: 'asset',
      fileName: 'sitemap.xml',
      source: `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${urls}\n</urlset>\n`,
    });
    this.emitFile({ type: 'asset', fileName: 'robots.txt', source: `User-agent: *\nAllow: /\nSitemap: ${links.site}/sitemap.xml\n` });
  },
});

// The first page and /apply ask the API on the same address, as behind Caddy (see apps/vendor).
const apiTarget = process.env.API_PROXY || 'https://api.localhost';
const local = new URL(apiTarget).hostname.endsWith('.localhost');
const proxy = {
  '^/v1/(apply|site)': {
    target: apiTarget,
    changeOrigin: true,
    secure: !local, // Caddy's local certificates are self-signed
    agent: local
      ? new https.Agent({
          lookup: (_host, opts, cb) =>
            (opts as { all?: boolean })?.all ? cb(null, [{ address: '127.0.0.1', family: 4 }] as never, 4) : cb(null, '127.0.0.1', 4),
        })
      : undefined,
  },
};

export default defineConfig({
  plugins: [site()],
  build: {
    assetsInlineLimit: 0, // small fonts stay files: the CSP (font-src 'self') blocks data: ones
    rollupOptions: {
      input: Object.fromEntries(inputs.map((p) => [p.replace(/\/?index\.html$|\.html$/, '').replace(/\//g, '-') || 'home', resolve(__dirname, p)])),
    },
  },
  server: { port: 5178, proxy },
  preview: { proxy },
});
