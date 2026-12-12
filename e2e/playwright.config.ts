import { defineConfig } from '@playwright/test';
import path from 'path';
import { CARD_DIR } from './card-dir';

export default defineConfig({
  testDir: './tests',
  timeout: 30_000,
  retries: 0,
  // The server keeps one global session (workspace, open program), so tests
  // running in parallel overwrite each other's state. Run them one at a time.
  workers: 1,
  fullyParallel: false,
  use: {
    baseURL: 'http://127.0.0.1:8080',
    trace: 'on-first-retry',
    screenshot: 'only-on-failure',
  },
  projects: [
    {
      name: 'chromium',
      // PW_CHANNEL=chrome (or msedge) uses an installed browser instead of the
      // downloaded one, for machines where `playwright install` cannot finish.
      use: { browserName: 'chromium', channel: process.env.PW_CHANNEL || undefined },
    },
  ],
  webServer: {
    command: `go run ${path.resolve(__dirname, '..', 'cmd', 'mpc_editor')}`,
    cwd: path.resolve(__dirname, '..'),
    port: 8080,
    reuseExistingServer: true,
    timeout: 30_000,
    // Get from MPC / Send to MPC use this folder as the card (card-sync.spec.ts).
    env: { MPC_CARD_DIR: CARD_DIR },
  },
});
