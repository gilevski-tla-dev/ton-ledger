import { defineConfig } from 'steiger'
import fsd from '@feature-sliced/steiger-plugin'

export default defineConfig([
  ...fsd.configs.recommended,
  {
    // Single-use slices merit review while the app has only one page.
    rules: { 'fsd/insignificant-slice': 'warn' },
  },
])
