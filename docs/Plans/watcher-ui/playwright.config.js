// The tests read the mockup now. The built web page sets UI_URL and must pass the same tests.
const { defineConfig } = require('@playwright/test');
const path = require('path');
const { pathToFileURL } = require('url');

module.exports = defineConfig({
  testDir: __dirname,
  testMatch: '*.spec.js',
  outputDir: process.env.PW_OUTPUT || 'test-results',
  reporter: 'list',
  use: {
    baseURL: process.env.UI_URL || pathToFileURL(path.join(__dirname, 'mockup.html')).href,
    viewport: { width: 1280, height: 800 },
  },
});
