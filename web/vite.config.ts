import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  resolve: { tsconfigPaths: true },
  plugins: [
    react(),
    {
      name: 'telegram-bridge',
      generateBundle(_, bundle) {
        for (const chunk of Object.values(bundle)) {
          if (chunk.type === 'chunk' && chunk.moduleIds.some(id => id.endsWith('/wallet/api/demo.ts'))) {
            this.error('The production bundle must exclude demo wallets')
          }
        }
      },
      // Keep local browser development independent of Telegram's CDN.
      transformIndexHtml: {
        order: 'pre',
        handler(_, context) {
          if (context.server) return []
          return [{
            tag: 'script',
            attrs: { src: 'https://telegram.org/js/telegram-web-app.js?65' },
            injectTo: 'head-prepend',
          }]
        },
      },
    },
  ],
})
