import { fileURLToPath, URL } from 'node:url'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

// Explicit loopback IPs: "localhost" may resolve differently in Node (via
// /etc/hosts) than in browsers, which always map it to 127.0.0.1 / ::1.
const backend = 'http://127.0.0.1:8080'

export default defineConfig({
  plugins: [vue()],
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
    host: '127.0.0.1',
    proxy: {
      '/api': backend,
      '/healthz': backend,
    },
  },
})
