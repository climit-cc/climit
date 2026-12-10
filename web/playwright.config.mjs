import path from 'node:path';
const root = process.cwd();
const {defineConfig} = await import(path.join(root, '.cache/web/node_modules/@playwright/test/index.mjs'));
process.env.CLI_TUI_WEB = import.meta.dirname;
export default defineConfig({
  testDir: path.resolve(process.env.CLI_TUI_TESTS), testMatch: '*.spec.js', timeout: 45000,
  outputDir: path.join(root, '.cache/web/test-results'),
  workers: 2,
  use: {baseURL: 'http://127.0.0.1:8017', viewport: {width: 1400, height: 900}},
  projects: ['chromium', 'firefox', 'webkit'].map(browserName => ({name: browserName, use: {browserName}})),
  webServer: {command: `node "${import.meta.dirname}/serve.mjs"`, cwd: root,
    env: {PORT: '8017', TEST_SUBPATH: process.env.TEST_SUBPATH}, port: 8017, reuseExistingServer: false},
});
