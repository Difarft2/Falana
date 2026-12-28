import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import fs from 'fs';
import path from 'path';
import {defineConfig} from 'vite';

import type {IncomingMessage, ServerResponse} from 'http';

const MIME_TYPES: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'application/javascript; charset=utf-8',
  '.mjs': 'application/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.ico': 'image/x-icon',
  '.woff2': 'font/woff2',
  '.woff': 'font/woff',
  '.txt': 'text/plain; charset=utf-8',
};

// AI STUDIO SANDBOX PREVIEW ONLY:
// Serves the generated static Nuxt 3 dashboard (apps/dashboard/.output/public) on port 3000
// without mixing any React code into apps/dashboard/. Safe to remove root sandbox files before Git push.
function createNuxtStaticPreviewMiddleware(publicDir: string) {
  return (req: IncomingMessage, res: ServerResponse, next: () => void) => {
    const indexHtml = path.join(publicDir, 'index.html');
    if (!fs.existsSync(indexHtml)) {
      next();
      return;
    }

    const method = req.method ?? 'GET';
    if (method !== 'GET' && method !== 'HEAD') {
      next();
      return;
    }

    const rawUrl = (req.url ?? '/').split('?')[0];
    if (rawUrl.startsWith('/api/')) {
      next();
      return;
    }

    const decodedPath = decodeURIComponent(rawUrl);
    const normalizedRel = path.normalize(decodedPath).replace(/^(\.\.(\/|\\|$))+/, '');
    const candidatePath = path.join(publicDir, normalizedRel);

    let fileToServe = indexHtml;
    if (
      normalizedRel !== '/' &&
      candidatePath.startsWith(publicDir) &&
      fs.existsSync(candidatePath) &&
      fs.statSync(candidatePath).isFile()
    ) {
      fileToServe = candidatePath;
    } else if (path.extname(normalizedRel) && !normalizedRel.endsWith('.html')) {
      res.statusCode = 404;
      res.end('Not Found');
      return;
    }

    const ext = path.extname(fileToServe).toLowerCase();
    res.setHeader('Content-Type', MIME_TYPES[ext] ?? 'application/octet-stream');
    res.setHeader('Cache-Control', ext === '.html' ? 'no-cache' : 'public, max-age=3600');
    res.statusCode = 200;
    if (method === 'HEAD') {
      res.end();
      return;
    }
    fs.createReadStream(fileToServe).pipe(res);
  };
}

export default defineConfig(() => {
  const nuxtStaticPublicDir = path.resolve(__dirname, 'apps/dashboard/.output/public');

  return {
    plugins: [
      {
        name: 'serve-fala-nuxt-dashboard-sandbox-only',
        configureServer(server) {
          server.middlewares.use(createNuxtStaticPreviewMiddleware(nuxtStaticPublicDir));
        },
        configurePreviewServer(server) {
          server.middlewares.use(createNuxtStaticPreviewMiddleware(nuxtStaticPublicDir));
        },
      },
      react(),
      tailwindcss(),
      // Copies src/assets into dist/ so root-relative URLs like
      // "/src/assets/images/..." (e.g. generate_image output) still resolve
      // in production builds. Do not remove.
      {
        name: 'copy-unbundled-src-assets',
        apply: 'build',
        closeBundle(error?: Error): void {
          if (error) {
            return;
          }
          const distDir = path.resolve(__dirname, 'dist');
          const srcAssets = path.resolve(__dirname, 'src/assets');
          const distAssets = path.resolve(distDir, 'src/assets');
          if (fs.existsSync(distDir) && fs.existsSync(srcAssets)) {
            fs.cpSync(srcAssets, distAssets, {recursive: true, force: true});
          }
        },
      },
    ],
    // Pre-bundle pre-installed React hook libraries at boot so lazy discovery
    // with HMR disabled cannot split React across mismatched .vite/deps hashes.
    optimizeDeps: {
      include: ['react', 'react-dom', 'react-dom/client', 'lucide-react'],
    },
    resolve: {
      dedupe: ['react', 'react-dom'],
      alias: {
        '@': path.resolve(__dirname, '.'),
      },
    },
    server: {
      // HMR is disabled in AI Studio via DISABLE_HMR env var.
      // Do not modify—file watching is disabled to prevent flickering during agent edits.
      hmr: process.env.DISABLE_HMR !== 'true',
      // Disable file watching when DISABLE_HMR is true to save CPU during agent edits.
      watch: process.env.DISABLE_HMR === 'true' ? null : {},
    },
  };
});
