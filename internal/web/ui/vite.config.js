import { defineConfig } from 'vite'

// Built files are committed (../dist) and embedded with go:embed, so names
// carry no hash: a rebuild with the same lockfile gives the same files, and
// CI can check that dist is up to date.
export default defineConfig({
  base: './',
  build: {
    outDir: '../dist',
    emptyOutDir: true,
    assetsDir: 'assets',
    modulePreload: { polyfill: false },
    // Older versions can't read light-dark() and fail quietly
    target: ['chrome123', 'firefox120', 'safari17.5'],
    rollupOptions: {
      output: {
        entryFileNames: 'assets/shipcase.js',
        chunkFileNames: 'assets/[name].js',
        assetFileNames: 'assets/[name][extname]',
      },
    },
  },
  server: {
    // `npm run dev` beside `shipcase configure` on 4080. The server checks where a
    // request comes from, so the proxy has to speak as the server's own page.
    proxy: {
      '^/api/': {
        target: 'http://localhost:4080',
        changeOrigin: true,
        configure: (p) => p.on('proxyReq', (r) => { r.setHeader('Origin', 'http://localhost:4080'); r.removeHeader('Sec-Fetch-Site') }),
      },
    },
  },
})
