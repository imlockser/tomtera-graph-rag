import { readFileSync, readdirSync } from 'node:fs'
import { fileURLToPath, URL } from 'node:url'
import ui from '@nuxt/ui/vite'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// https://vite.dev/config/
export default defineConfig({
  plugins: [
    vue(),
    {
      name: 'pdfjs-assets',
      apply: 'build',
      buildStart() {
        for (const directory of ['cmaps', 'standard_fonts', 'wasm', 'iccs']) {
          const source = new URL(`./node_modules/pdfjs-dist/${directory}/`, import.meta.url)
          for (const file of readdirSync(source)) {
            this.emitFile({
              type: 'asset',
              fileName: `pdfjs/${directory}/${file}`,
              source: readFileSync(new URL(file, source)),
            })
          }
        }
      },
    },
    ui({
      prose: true,
      icon: { clientBundle: { scan: true } },
      ui: {
        colors: {
          primary: 'indigo',
          neutral: 'zinc',
        },
        button: {
          defaultVariants: {
            variant: 'outline',
          },
        },
        badge: {
          defaultVariants: {
            variant: 'outline',
          },
        },
      },
    }),
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
})
