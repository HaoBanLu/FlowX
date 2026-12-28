/// <reference types="vitest/config" />
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import AutoImport from 'unplugin-auto-import/vite'
import Components from 'unplugin-vue-components/vite'
import ElementPlus from 'unplugin-element-plus/vite'
import { ElementPlusResolver } from 'unplugin-vue-components/resolvers'
import { existsSync, readdirSync } from 'node:fs'

// Element Plus exports map points globs at .d.ts files, so optimizeDeps globs cannot find the style entries.
function elementPlusStyles() {
  const root = new URL('./node_modules/element-plus/es/components/', import.meta.url)
  if (!existsSync(root)) return []
  return readdirSync(root)
    .filter((name) => existsSync(new URL(`${name}/style/css.mjs`, root)))
    .map((name) => `element-plus/es/components/${name}/style/css`)
}

export default defineConfig(({ command }) => ({
  test: { include: ['src/**/*.test.ts'] },
  plugins: [
    vue(),
    // Only the dev server regenerates declarations; a build running beside it must not rewrite the same files.
    AutoImport({ resolvers: [ElementPlusResolver()], dts: command === 'serve' && 'src/auto-imports.d.ts' }),
    Components({ resolvers: [ElementPlusResolver()], dts: command === 'serve' && 'src/components.d.ts' }),
    ElementPlus({})
  ],
  optimizeDeps: {
    // Element Plus styles are imported on demand; discovering them page by page forces full dev reloads.
    include: [
      'element-plus/es',
      ...elementPlusStyles(),
      'echarts/core',
      'echarts/charts',
      'echarts/components',
      'echarts/renderers'
    ]
  },
  build: {
    chunkSizeWarningLimit: 600,
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            { name: 'vue', test: /[\\/]node_modules[\\/](\.pnpm[\\/])?(vue|@vue|vue-router|pinia)[@\\/]/ },
            { name: 'charts', test: /[\\/]node_modules[\\/](\.pnpm[\\/])?(echarts|zrender)[@\\/]/ }
          ]
        }
      }
    }
  },
  server: {
    allowedHosts: ['admin-web', 'localhost'],
    hmr: { clientPort: Number(process.env.FLOWX_HTTP_PORT || 8080) },
    warmup: { clientFiles: ['./src/main.ts', './src/views/**/*.vue'] },
    // Bind mounts from a Windows drive do not deliver inotify events to the container.
    watch:
      process.env.FLOWX_VITE_POLLING === '1'
        ? {
            usePolling: true,
            interval: 300,
            // Polling stats every watched file; large generated trees starve the dev server's file I/O.
            ignored: ['**/.pnpm-store/**', '**/dist/**', '**/test-results/**', '**/playwright-report/**']
          }
        : undefined,
    proxy: {
      '/api': 'http://control-api:8080'
    }
  }
}))
