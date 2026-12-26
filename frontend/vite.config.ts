import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

export default defineConfig({
  plugins: [react()],
  // Los navegadores que ya traen X25519 en Web Crypto.
  build: { target: ['chrome133', 'edge133', 'firefox130', 'safari17.5'], assetsInlineLimit: 0, sourcemap: false, chunkSizeWarningLimit: 700 },
  worker: { format: 'es' },
  server: {
    port: 5173,
    strictPort: true,
    proxy: { '/api': 'http://127.0.0.1:8080' },
  },
  test: { include: ['src/**/*.test.{ts,tsx}'], environment: 'node' },
});
