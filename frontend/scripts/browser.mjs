// The browser the end-to-end scripts run in (NFR-7: current Chrome and Firefox; slice 29.4).
// E2E_BROWSER picks it: chrome (default) is the installed Google Chrome, or E2E_CHROME's binary;
// firefox is Playwright's Firefox build, installed once with `npx playwright-core install firefox`
// (a browser download, not an npm package), or E2E_FIREFOX's binary.

import { chromium, firefox } from "playwright-core";

export const browserName = (process.env.E2E_BROWSER ?? "chrome").toLowerCase();

export async function launchBrowser() {
  if (browserName === "chrome") {
    const executablePath = process.env.E2E_CHROME;
    return chromium.launch(executablePath ? { executablePath } : { channel: "chrome" });
  }
  if (browserName === "firefox") {
    const executablePath = process.env.E2E_FIREFOX;
    try {
      return await firefox.launch(executablePath ? { executablePath } : {});
    } catch (err) {
      throw new Error(`cannot start Firefox (run: npx playwright-core install firefox): ${err.message}`);
    }
  }
  throw new Error(`E2E_BROWSER must be chrome or firefox, not ${browserName}`);
}
