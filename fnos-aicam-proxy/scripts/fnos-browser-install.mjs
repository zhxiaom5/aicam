#!/usr/bin/env node
import { createRequire } from 'node:module';
import { createInterface } from 'node:readline/promises';
import { stdin as input, stdout as output } from 'node:process';
import { fileURLToPath } from 'node:url';
import fs from 'node:fs/promises';
import * as fsSync from 'node:fs';
import path from 'node:path';

const require = createRequire(import.meta.url);
const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const repoRoot = path.resolve(rootDir, '..');

function parseArgs(argv) {
  const args = {
    login: false,
    install: false,
    dryRun: false,
    headed: false,
    fpk: '',
    fnosUrl: process.env.FNOS_WEB_URL || 'http://192.168.50.247:5666',
    state: process.env.FNOS_STORAGE_STATE || path.join(rootDir, '.local', 'fnos', 'storage-state.json'),
    timeoutMs: Number(process.env.FNOS_DEPLOY_TIMEOUT_MS || 120000),
  };

  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    switch (arg) {
      case '--login':
        args.login = true;
        break;
      case '--install':
        args.install = true;
        break;
      case '--dry-run':
        args.dryRun = true;
        break;
      case '--headed':
        args.headed = true;
        break;
      case '--fpk':
        args.fpk = path.resolve(argv[++i]);
        break;
      case '--fnos-url':
        args.fnosUrl = argv[++i];
        break;
      case '--state':
        args.state = path.resolve(argv[++i]);
        break;
      default:
        throw new Error(`unknown argument: ${arg}`);
    }
  }

  if (!args.login && !args.install) {
    throw new Error('choose --login or --install');
  }
  return args;
}

function loadPlaywright() {
  const searchRoots = [
    rootDir,
    repoRoot,
    path.join(repoRoot, 'web'),
    '/Users/ted/Documents/LocalTwitter/web',
  ];
  for (const searchRoot of searchRoots) {
    try {
      const resolved = require.resolve('playwright', { paths: [searchRoot] });
      return require(resolved);
    } catch {
      // Try the next known local dependency root.
    }
  }
  throw new Error('Playwright is not installed. Run npm install in a project that provides playwright, or pass a prepared environment.');
}

function log(message) {
  console.error(`[fnos-aicam-proxy-playwright] ${message}`);
}

async function pathExists(file) {
  try {
    await fs.access(file);
    return true;
  } catch {
    return false;
  }
}

async function openFnos(page, fnosUrl, timeoutMs) {
  await page.goto(fnosUrl, { waitUntil: 'domcontentloaded', timeout: timeoutMs });
  await page.waitForLoadState('networkidle', { timeout: Math.min(timeoutMs, 30000) }).catch(() => {});
}

async function looksLoggedOut(page) {
  const passwordFields = await page.locator('input[type="password"]').count();
  if (passwordFields > 0) {
    return true;
  }
  return page.getByText(/登录|登入|Sign in|Login/i).first().isVisible({ timeout: 1500 }).catch(() => false);
}

async function waitForManualLogin(page, statePath) {
  log(`opened fnOS: ${page.url()}`);
  log('finish login in the visible browser, then return here and press Enter.');
  const rl = createInterface({ input, output });
  await rl.question('Press Enter after fnOS login is complete...');
  rl.close();
  await fs.mkdir(path.dirname(statePath), { recursive: true });
  await page.context().storageState({ path: statePath });
  log(`saved storageState: ${statePath}`);
}

async function clickFirstVisible(page, labels, timeoutMs) {
  for (const label of labels) {
    const locator = page.getByText(label, { exact: false });
    const count = await locator.count().catch(() => 0);
    for (let i = 0; i < count; i += 1) {
      const candidate = locator.nth(i);
      if (await candidate.isVisible().catch(() => false)) {
        await candidate.click({ timeout: Math.min(timeoutMs, 30000) });
        return true;
      }
    }
  }
  return false;
}

async function installFpk(page, fpk, timeoutMs) {
  if (!fpk || !fsSync.existsSync(fpk)) {
    throw new Error(`FPK not found: ${fpk}`);
  }
  await clickFirstVisible(page, [/应用中心|App Center/i, /应用|Apps/i], timeoutMs).catch(() => false);
  await clickFirstVisible(page, [/手动安装|Manual Install/i, /安装本地|Upload/i, /上传/i], timeoutMs);
  const fileInput = page.locator('input[type="file"]').first();
  await fileInput.setInputFiles(fpk, { timeout: Math.min(timeoutMs, 30000) });

  for (let i = 0; i < 8; i += 1) {
    const clicked = await clickFirstVisible(page, [/下一步|Next/i, /安装|Install/i, /升级|Upgrade/i, /确定|OK/i, /完成|Done/i], timeoutMs);
    if (!clicked) {
      await page.waitForTimeout(1000);
    }
  }
  log(`submitted FPK install flow: ${fpk}`);
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  const { chromium } = loadPlaywright();
  const storageState = await pathExists(args.state) ? args.state : undefined;
  const browser = await chromium.launch({ headless: !args.headed });
  const context = await browser.newContext(storageState ? { storageState } : {});
  const page = await context.newPage();

  try {
    await openFnos(page, args.fnosUrl, args.timeoutMs);
    if (args.login) {
      await waitForManualLogin(page, args.state);
      return;
    }
    if (await looksLoggedOut(page)) {
      throw new Error(`fnOS appears logged out. Run scripts/deploy-fnos-playwright.sh --login --headed first.`);
    }
    if (args.dryRun) {
      log(`dry run ok: fnOS reachable at ${args.fnosUrl}`);
      return;
    }
    await installFpk(page, args.fpk, args.timeoutMs);
  } finally {
    await browser.close();
  }
}

main().catch((error) => {
  console.error(error.stack || error.message || String(error));
  process.exit(1);
});
