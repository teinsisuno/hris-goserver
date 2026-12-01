import { defineConfig } from 'vite'
import { fileURLToPath, URL } from 'node:url'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  plugins: [vue(), tailwindcss()],
  resolve: {
    // Satu salinan saja untuk paket runtime. Rolldown/Vite 8 dapat memasukkan
    // pinia dua kali (dua `activePinia`), sehingga store yang dibuat di entry
    // tidak terlihat oleh chunk lain — useAuthStore() lalu crash pada `_s`.
    dedupe: ['pinia', 'vue', 'vue-router'],
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    // Vite 8/Rolldown can inline a shared dependency into the entry chunk while
    // other chunks import the split copy. With Pinia that yields two module
    // instances: app.use(createPinia()) marks one active, while stores created
    // from the other see no active Pinia and the admin pages render blank.
    // Pinning the runtime deps to one vendor chunk keeps a single instance.
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.includes('node_modules/pinia') || id.includes('node_modules/@vue') || id.includes('node_modules/vue')) {
            return 'vendor'
          }
        },
      },
    },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://127.0.0.1:8090',
      '/storage': 'http://127.0.0.1:8090',
    },
  },
})
