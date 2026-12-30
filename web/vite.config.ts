import { fileURLToPath, URL } from 'node:url'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

// Explicit loopback IPs: "localhost" may resolve differently in Node (via
// /etc/hosts) than in browsers, which always map it to 127.0.0.1 / ::1.
// 8081 is DEV_PORT in the Makefile.
const backend = 'http://127.0.0.1:8081'

export default defineConfig({
  // <search> is HTML (https://html.spec.whatwg.org/#the-search-element) but not yet in Vue's tag list.
  plugins: [vue({ template: { compilerOptions: { isCustomElement: (tag) => tag === 'search' } } })],
  // vue-i18n esm-bundler feature flags (see node_modules/vue-i18n/README.md).
  define: {
    __VUE_I18N_FULL_INSTALL__: true,
    __VUE_I18N_LEGACY_API__: false,
    __INTLIFY_PROD_DEVTOOLS__: false,
    __INTLIFY_DROP_MESSAGE_COMPILER__: false,
  },
  build: {
    // Embedded into the Go binary by internal/web.
    outDir: fileURLToPath(new URL('../internal/web/dist', import.meta.url)),
    emptyOutDir: true,
  },
  server: {
    // All interfaces, so phones on the LAN can test the dev build.
    host: true,
    // Object form: the string shorthand sets changeOrigin, which rewrites Host and makes the
    // API's cross-origin check reject LAN browsers (no Sec-Fetch-Site over plain HTTP).
    proxy: {
      '/api': { target: backend },
      '/healthz': { target: backend },
      '/images': { target: backend },
    },
  },
})
