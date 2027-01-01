import { createHash } from 'node:crypto'
import { readFileSync, readdirSync } from 'node:fs'
import { fileURLToPath, URL } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import { cn } from 'cn/vite'
import react from '@vitejs/plugin-react'
import { defineConfig, loadEnv, type ProxyOptions } from 'vite'

function frameVersions() {
  const root = new URL('../../static/frames/', import.meta.url)
  return Object.fromEntries(readdirSync(root, { recursive: true, encoding: 'utf8' })
    .filter(file => /\.(svg|webp)$/.test(file))
    .map(file => {
      const path = file.replace(/\\/g, '/')
      const version = createHash('sha256').update(readFileSync(new URL(path, root))).digest('hex').slice(0, 12)
      return [`/static/frames/${path}`, version]
    }))
}

function pagePayloadProxy(backendOrigin: string, backendProxy: ProxyOptions): ProxyOptions {
  return {
    ...backendProxy,
    headers: {
      Accept: 'application/json',
      'X-Goose-Page': 'true',
    },
    rewrite: (requestPath) => requestPath.replace(/^\/__goose_page/, '') || '/',
    configure(proxy) {
      proxy.on('proxyRes', (response) => {
        const locationHeader = response.headers.location
        const location = Array.isArray(locationHeader) ? locationHeader[0] : locationHeader
        if (!location) return

        const redirect = new URL(location, backendOrigin)
        const backend = new URL(backendOrigin)
        const isLoopback = redirect.hostname === 'localhost' ||
          redirect.hostname === '127.0.0.1' ||
          redirect.hostname === '::1'
        if (redirect.origin !== backend.origin && !isLoopback) return

        response.headers.location = `/__goose_page${redirect.pathname}${redirect.search}${redirect.hash}`
      })
    },
  }
}

export default defineConfig(({ command, mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const backendOrigin = env.GOOSE_DEV_ORIGIN || 'http://127.0.0.1:5234'
  const backendProxy: ProxyOptions = {
    target: backendOrigin,
    changeOrigin: true,
  }

  return {
    define: { __FRAME_VERSIONS__: JSON.stringify(frameVersions()) },
    plugins: [
      react(),
      tailwindcss(),
      command === 'build' && cn({
        cwd: fileURLToPath(new URL('../../', import.meta.url)),
        content: ['apps/web/src/**/*.{ts,tsx}', 'packages/*/src/**/*.{ts,tsx}'],
        out: 'apps/web/node_modules/.tmp/cn-tables.mjs',
      }),
    ],
    // Translation loaders only read the default dictionary, never individual keys.
    json: { namedExports: false },
    // Go may serve these chunks from a CDN with its own path prefix.
    base: command === 'build' ? './' : '/',
    resolve: {
      alias: [
        { find: '@', replacement: fileURLToPath(new URL('./src', import.meta.url)) },
        // Use the same merge engine with only the class groups in this build.
        ...(command === 'build' ? [
          { find: /^cn$/, replacement: fileURLToPath(new URL('./cn.mjs', import.meta.url)) },
        ] : []),
        // Serve workspace source so rebuilding client/dist does not trigger reloads.
        ...(command === 'serve' ? [
          {
            find: /^@gooseforum\/client$/,
            replacement: fileURLToPath(new URL('../../packages/client/src/index.ts', import.meta.url)),
          },
          {
            find: /^@gooseforum\/client\//,
            replacement: fileURLToPath(new URL('../../packages/client/src/', import.meta.url)),
          },
        ] : []),
      ],
    },
    optimizeDeps: {
      include: [
        'lucide-react',
        '@dnd-kit/core',
        '@dnd-kit/sortable',
        '@dnd-kit/utilities',
        '@gooseforum/theme-default > cropperjs',
        '@gooseforum/theme-default > simple-icons',
        '@gooseforum/ui > mermaid',
        '@gooseforum/theme-default > qrcode.react',
        '@gooseforum/theme-default > @hcaptcha/react-hcaptcha',
        '@gooseforum/theme-default > react-google-recaptcha',
        '@gooseforum/theme-default > react-google-recaptcha-v3',
      ],
    },
    build: {
      manifest: true,
      // Hundreds of import paths recur in the preload maps. Keep the source
      // names in the manifest and use content hashes for their public URLs.
      rolldownOptions: { output: { chunkFileNames: 'assets/[hash].js' } },
      outDir: mode === 'theme' ? '../../dist/theme' : '../../static/dist/react',
      emptyOutDir: true,
    },
    server: {
      port: 3011,
      strictPort: true,
      watch: {
        ignored: ['**/packages/client/dist/**', '**/static/dist/**'],
      },
      proxy: {
        '/__goose_page': pagePayloadProxy(backendOrigin, backendProxy),
        '^/(terms|privacy)/?(?:\\?|$)': backendProxy,
        '/api': backendProxy,
        '/file': backendProxy,
        '/oauth2': backendProxy,
        '/site-theme.css': backendProxy,
        '/static': backendProxy,
      },
    },
  }
})
