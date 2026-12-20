// Production only. Keep Electron and Node built-ins external. Compile the renderer
// bridge for the target OS so the other native window implementation drops out.
import { build } from 'vite'
import { writeFile, mkdir } from 'node:fs/promises'

const target = process.argv[2] || process.platform
if (!['win32', 'darwin'].includes(target)) throw new Error(`Unsupported Desktop target: ${target}`)
const result = await build({
  configFile: false,
  publicDir: false,
  define: { 'process.platform': JSON.stringify(target) },
  build: {
    ssr: 'electron/main.ts', target: 'node22', write: false, minify: true,
    rollupOptions: { external: ['electron'], output: { format: 'es' } },
  },
})
const chunks = result.output
if (chunks.length !== 1 || chunks[0].type !== 'chunk') throw new Error('Expected a single Electron main bundle')
const sources = Object.entries(chunks[0].modules).filter(([, mod]) => mod.renderedLength > 0)
  .map(([id]) => id.replaceAll('\\', '/').split('/').at(-1))
const mac = target === 'darwin'
if (sources.includes('native-player-window.ts') === mac || sources.includes('native-player-macos.ts') !== mac ||
    sources.includes('mac-subtitle-fonts.ts') !== mac) {
  throw new Error(`Unexpected ${target} playback modules: ${sources.join(', ')}`)
}
const output = process.argv[3] || 'electron-dist'
await mkdir(output, { recursive: true })
await writeFile(`${output}/main.js`, chunks[0].code)
console.log(`Desktop ${target}: ${Buffer.byteLength(chunks[0].code)} bytes`)
