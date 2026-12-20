import path from 'node:path'
import { renameSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'

// Build both local pages together. Their relative ../assets/ references remain
// valid under the paths expected by the Electron main process and preloads.
const root = fileURLToPath(new URL('./src/', import.meta.url))
const outDir = path.resolve(root, '../electron-dist')
export default defineConfig({
  root, base: './', publicDir: false,
  define: { __INTLIFY_JIT_COMPILATION__: true },
  resolve: { alias: { '@': root } },
  plugins: [vue(), tailwindcss(), {
    name: 'desktop-page-paths',
    writeBundle() {
      renameSync(path.join(outDir, 'desktop-connection'), path.join(outDir, 'launcher'))
      renameSync(path.join(outDir, 'desktop-player'), path.join(outDir, 'player'))
    },
  }],
  build: {
    outDir, emptyOutDir: true,
    rollupOptions: {
      input: ['desktop-connection', 'desktop-player'].map(page => path.join(root, page, 'index.html')),
      // Windows cannot preserve trailing dots on extensionless font licenses.
      output: { assetFileNames: asset => asset.names.includes('LICENSE') ? 'assets/LICENSE-[hash].txt' : 'assets/[name]-[hash][extname]' },
    },
  },
})
