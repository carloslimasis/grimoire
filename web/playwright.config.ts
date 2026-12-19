import path from "node:path";
import { fileURLToPath } from "node:url";
import { defineConfig, devices } from "@playwright/test";
import { CONFIG_DIR, LIBRARY_DIR } from "./e2e/build-fixtures";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const PORT = 4173;
const BASE_URL = `http://127.0.0.1:${PORT}`;
const readerBin =
  process.env.GRIMOIRE_READER_BIN ?? path.join(__dirname, "..", "build", "reader-dev");

export default defineConfig({
  testDir: "./e2e",
  testMatch: /.*\.spec\.ts/,
  // Tests share one running server process and its on-disk
  // reader-progress.json state (markOpened/saveProgress), so parallel
  // workers would race each other.
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  reporter: process.env.CI ? [["github"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL: BASE_URL,
    // The Interface Language follows the browser's language; pinned so the
    // suite doesn't depend on the machine running it. interface-language
    // .spec.ts overrides it per test.
    locale: "en-US",
    trace: "on-first-retry",
    screenshot: "only-on-failure",
    // This sandbox can't download its own browser (npx playwright install
    // is network-blocked), so local runs point at the pre-installed
    // Chromium via this env var. Real CI installs its own browser and
    // leaves this unset.
    launchOptions: process.env.PLAYWRIGHT_CHROMIUM_PATH
      ? { executablePath: process.env.PLAYWRIGHT_CHROMIUM_PATH }
      : {},
  },
  // WebKit is the engine the desktop Reader runs on (WKWebView on macOS,
  // WebKitGTK on Linux) and Safari's; it enforces web-platform rules Chromium
  // doesn't (an inherited CSP frame-ancestors once broke every EPUB there
  // while Chromium passed), so the suite runs on both.
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"] } },
    { name: "webkit", use: { ...devices["Desktop Safari"] } },
  ],
  webServer: {
    // The compiled `-tags embedweb` development server (make reader-dev-build):
    // the same internal/reader handler and embedded UI the desktop app
    // mounts in its webview, served over loopback so a browser can drive it.
    command: `${readerBin} --addr 127.0.0.1:${PORT}`,
    url: `${BASE_URL}/healthz`,
    reuseExistingServer: !process.env.CI,
    timeout: 15_000,
    // XDG_CONFIG_HOME only redirects os.UserConfigDir() on Linux; macOS
    // resolves it from HOME and Windows from APPDATA. Without all three, a
    // local run on macOS read and wrote the developer's real
    // reader-progress.json.
    env: {
      GRIMOIRE_LIBRARY_DIR: LIBRARY_DIR,
      XDG_CONFIG_HOME: CONFIG_DIR,
      HOME: CONFIG_DIR,
      APPDATA: CONFIG_DIR,
    },
  },
});
