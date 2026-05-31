// HealthOps Demo Video Recorder
// Uses Playwright to navigate the app and record a deterministic browser demo.
//
// Usage:
//   HEALTHOPS_DEMO_URL=http://localhost:18080 node record-demo.mjs
//
// Output:
//   ./recordings/*.webm
//   ./public/healthops-raw.webm

import { chromium } from 'playwright';
import { access, copyFile, mkdir } from 'fs/promises';

const BASE = (process.env.HEALTHOPS_DEMO_URL || process.env.HEALTHOPS_URL || 'http://localhost:18080').replace(/\/$/, '');
const USERNAME = process.env.HEALTHOPS_USERNAME || 'admin';
const PASSWORD = process.env.HEALTHOPS_PASSWORD || 'healthops-demo-admin';
const VIEWPORT = { width: 1440, height: 900 };
const RECORDING_DIR = 'recordings';
const PUBLIC_DIR = 'public';
const RAW_VIDEO_PATH = `${PUBLIC_DIR}/healthops-raw.webm`;
const HEADLESS = process.env.HEADED !== '1';
const MIN_RECORDING_MS = Number(process.env.DEMO_RECORDING_MS || 60000);

const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function loginForToken() {
  const response = await fetch(`${BASE}/api/v1/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username: USERNAME, password: PASSWORD }),
  });

  const body = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(body?.error?.message || `Login failed with HTTP ${response.status}`);
  }
  if (!body?.data?.token || !body?.data?.user) {
    throw new Error('Login response did not include token and user');
  }

  return body.data;
}

async function findChromeExecutable() {
  if (process.env.PLAYWRIGHT_CHROME_PATH) {
    return process.env.PLAYWRIGHT_CHROME_PATH;
  }

  const candidates = [
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
    '/Applications/Chromium.app/Contents/MacOS/Chromium',
    '/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge',
  ];

  for (const candidate of candidates) {
    try {
      await access(candidate);
      return candidate;
    } catch {
      // Keep searching.
    }
  }

  return undefined;
}

async function isVisible(locator, timeout = 1500) {
  try {
    await locator.first().waitFor({ state: 'visible', timeout });
    return true;
  } catch {
    return false;
  }
}

function extractItems(payload) {
  if (Array.isArray(payload)) return payload;
  if (Array.isArray(payload?.data)) return payload.data;
  if (Array.isArray(payload?.data?.items)) return payload.data.items;
  if (Array.isArray(payload?.data?.checks)) return payload.data.checks;
  if (Array.isArray(payload?.data?.incidents)) return payload.data.incidents;
  if (Array.isArray(payload?.items)) return payload.items;
  if (Array.isArray(payload?.checks)) return payload.checks;
  if (Array.isArray(payload?.incidents)) return payload.incidents;
  return [];
}

async function run() {
  await mkdir(RECORDING_DIR, { recursive: true });
  await mkdir(PUBLIC_DIR, { recursive: true });

  console.log(`Authenticating against ${BASE}`);
  const authState = await loginForToken();

  const executablePath = await findChromeExecutable();
  const browser = await chromium.launch({
    headless: HEADLESS,
    executablePath,
    args: ['--window-size=1440,900'],
  });

  const context = await browser.newContext({
    viewport: VIEWPORT,
    recordVideo: {
      dir: `${RECORDING_DIR}/`,
      size: VIEWPORT,
    },
    colorScheme: 'light',
  });
  await context.addInitScript(({ token, user }) => {
    localStorage.setItem('healthops_token', token);
    localStorage.setItem('healthops_user', JSON.stringify(user));
  }, authState);

  const page = await context.newPage();
  const recordingStartedAt = Date.now();
  const consoleErrors = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') consoleErrors.push(msg.text());
  });
  page.on('pageerror', (err) => {
    consoleErrors.push(err.message);
  });

  const smoothScroll = async (y, duration = 700) => {
    await page.evaluate(
      ([scrollY, dur]) =>
        new Promise((resolve) => {
          const scroller = document.querySelector('main') || document.scrollingElement || document.documentElement;
          const start = scroller.scrollTop;
          const distance = scrollY - start;
          const startTime = performance.now();

          function step(currentTime) {
            const elapsed = currentTime - startTime;
            const progress = Math.min(elapsed / dur, 1);
            const ease = progress < 0.5
              ? 4 * progress * progress * progress
              : 1 - Math.pow(-2 * progress + 2, 3) / 2;
            scroller.scrollTo(0, start + distance * ease);
            if (progress < 1) requestAnimationFrame(step);
            else resolve();
          }

          requestAnimationFrame(step);
        }),
      [y, duration],
    );
  };

  const apiGet = async (path) => page.evaluate(async (apiPath) => {
    const token = localStorage.getItem('healthops_token');
    const response = await fetch(apiPath, {
      credentials: 'include',
      headers: token ? { Authorization: `Bearer ${token}` } : undefined,
    });
    if (!response.ok) {
      throw new Error(`${apiPath} returned ${response.status}`);
    }
    return response.json();
  }, path);

  const gotoApp = async (path, heading, dwell = 1500) => {
    await page.goto(`${BASE}${path}`, { waitUntil: 'domcontentloaded', timeout: 60000 });
    await page.waitForLoadState('domcontentloaded', { timeout: 15000 }).catch(() => {});
    if (heading) {
      await page.getByRole('heading', { name: heading }).first().waitFor({ state: 'visible', timeout: 20000 });
    }
    await wait(dwell);
  };

  console.log(`Recording HealthOps demo from ${BASE}`);

  console.log('  -> Dashboard');
  await gotoApp('/', /dashboard/i, 1500);
  await smoothScroll(320);
  await wait(1400);
  await smoothScroll(760);
  await wait(1200);
  await smoothScroll(0);
  await wait(600);

  console.log('  -> Run Now');
  const runNow = page.getByRole('button', { name: /run now|running/i });
  if (await isVisible(runNow, 2500)) {
    await runNow.click();
    await wait(3500);
  }

  console.log('  -> Checks');
  await gotoApp('/checks', /^checks$/i, 1600);
  const checks = extractItems(await apiGet('/api/v1/checks').catch(() => null));
  const firstCheck = checks.find((check) => check?.id);
  if (firstCheck) {
    console.log(`  -> Check detail (${firstCheck.name || firstCheck.id})`);
    await gotoApp(`/checks/${encodeURIComponent(firstCheck.id)}`, null, 1800);
    await page.getByText('Recent Results').first().waitFor({ state: 'visible', timeout: 15000 }).catch(() => {});
    await smoothScroll(420);
    await wait(1200);
    await smoothScroll(0);
    await wait(500);
  }

  console.log('  -> Servers');
  await gotoApp('/servers', /servers/i, 3200);

  console.log('  -> Incidents');
  await gotoApp('/incidents', /incidents/i, 1500);
  const incidents = extractItems(await apiGet('/api/v1/incidents').catch(() => null));
  const firstIncident = incidents.find((incident) => incident?.id);
  if (firstIncident) {
    console.log(`  -> Incident detail (${firstIncident.id})`);
    await gotoApp(`/incidents/${encodeURIComponent(firstIncident.id)}`, null, 1500);
    await page.getByText('Incident lifecycle').first().waitFor({ state: 'visible', timeout: 15000 }).catch(() => {});
    const aiInvestigation = page.locator('details').filter({ hasText: 'AI-assisted investigation' }).first();
    if (await isVisible(aiInvestigation, 2500)) {
      const isOpen = await aiInvestigation.evaluate((el) => el.open).catch(() => false);
      if (!isOpen) {
        await aiInvestigation.locator('summary').first().click();
        await wait(700);
      }
    }
    await smoothScroll(760);
    await wait(600);
    const runRca = page.getByRole('button', { name: /run rca|analyzing/i });
    if (await isVisible(runRca, 2500)) {
      await runRca.click();
      await wait(4500);
    }
    await smoothScroll(520);
    await wait(1400);
    await smoothScroll(0);
    await wait(500);
  }

  console.log('  -> Root Cause');
  await gotoApp('/rca', /root cause analysis/i, 1700);

  console.log('  -> Log Events');
  await gotoApp('/logs', /log events/i, 1700);
  await smoothScroll(360);
  await wait(900);
  await smoothScroll(0);

  console.log('  -> AI Results');
  await gotoApp('/ai', /ai results/i, 2600);

  console.log('  -> MySQL');
  await gotoApp('/mysql', /mysql/i, 1600);
  await smoothScroll(360);
  await wait(900);
  await gotoApp('/mysql/queries', /queries/i, 1500);

  console.log('  -> Automation');
  await gotoApp('/automation', /remediation suggestions/i, 1600);

  console.log('  -> Settings');
  await gotoApp('/settings', /settings/i, 1500);
  await smoothScroll(720);
  await wait(1200);
  await smoothScroll(0);
  await wait(2500);

  const remainingMs = MIN_RECORDING_MS - (Date.now() - recordingStartedAt);
  if (remainingMs > 0) {
    console.log(`  -> Holding final frame for ${Math.ceil(remainingMs / 1000)}s`);
    await wait(remainingMs);
  }

  const video = page.video();
  await context.close();
  await browser.close();

  const videoPath = await video.path();
  await copyFile(videoPath, RAW_VIDEO_PATH);

  if (consoleErrors.length > 0) {
    const uniqueErrors = [...new Set(consoleErrors)].slice(0, 8);
    console.warn('Browser console errors observed during recording:');
    for (const err of uniqueErrors) console.warn(`  - ${err}`);
    if (process.env.FAIL_ON_CONSOLE_ERROR === '1') {
      process.exitCode = 1;
    }
  }

  console.log(`Recorded raw browser video: ${videoPath}`);
  console.log(`Copied Remotion source video: ${RAW_VIDEO_PATH}`);
}

run().catch((err) => {
  console.error('Recording failed:', err);
  process.exit(1);
});
