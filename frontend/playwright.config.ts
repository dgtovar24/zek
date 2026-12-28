import { defineConfig, devices } from '@playwright/test';

// Necesita un Zek recién creado: lo arranca «make e2e» (deploy/e2e.sh).
export default defineConfig({
  testDir: 'tests',
  workers: 1, // todas las pruebas comparten el mismo servidor
  timeout: 60_000,
  expect: { timeout: 10_000 },
  forbidOnly: !!process.env.CI,
  reporter: [['list'], ['html', { open: 'never' }]],
  use: {
    ...devices['Desktop Chrome'],
    baseURL: process.env.ZEK_E2E_URL,
    channel: process.env.ZEK_E2E_CHANNEL,
    locale: 'es-ES',
    actionTimeout: 10_000,
  },
  projects: [
    { name: 'arranque', testMatch: 'arranque.setup.ts' },
    // Con ZEK_E2E_FROM, deploy/e2e.sh arranca en una versión anterior.
    { name: 'chrome', testMatch: process.env.ZEK_E2E_FROM ? 'actualizar.ts' : '*.spec.ts', dependencies: ['arranque'] },
  ],
});
