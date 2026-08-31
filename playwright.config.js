"use strict";

const { defineConfig, devices } = require("@playwright/test");

const rawPort = process.env.BACKLOG_E2E_PORT || "14783";
if (!/^\d+$/.test(rawPort)) {
  throw new Error(`BACKLOG_E2E_PORT must be a positive port number: ${JSON.stringify(rawPort)}`);
}
const port = Number(rawPort);
if (!Number.isInteger(port) || port < 1 || port > 65_535) {
  throw new Error(`BACKLOG_E2E_PORT must be between 1 and 65535: ${JSON.stringify(rawPort)}`);
}
const baseURL = `http://127.0.0.1:${port}`;

module.exports = defineConfig({
  testDir: "./e2e",
  testMatch: "**/*.spec.js",
  fullyParallel: false,
  workers: 1,
  retries: 0,
  timeout: 30_000,
  forbidOnly: true,
  outputDir: "test-results",
  reporter: [
    ["line"],
    ["html", { outputFolder: "playwright-report", open: "never" }],
  ],
  use: {
    baseURL,
    headless: true,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    video: "retain-on-failure",
  },
  projects: [
    {
      name: "chromium",
      use: { ...devices["Desktop Chrome"], browserName: "chromium" },
    },
  ],
});
