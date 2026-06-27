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

  if (!args.login && !args.install && !args.dryRun) {
    throw new Error('choose --login, --install, or --dry-run');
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
    const locator = page.getByText(label, { exact: true });
    const count = await locator.count().catch(() => 0);
    for (let i = count - 1; i >= 0; i -= 1) {
      const candidate = locator.nth(i);
      if (await candidate.isVisible().catch(() => false)) {
        await candidate.click({ timeout: Math.min(timeoutMs, 30000) });
        log(`clicked: ${label}`);
        return true;
      }
    }
  }
  return false;
}

async function readRelevantText(page) {
  const body = await page.locator('body').innerText({ timeout: 10000 }).catch(() => '');
  return body
    .split('\n')
    .filter((line) => /AiCam|Proxy|许可|接受|同意|下一步|安装|完成|成功|失败|错误|打开|停用|卸载/.test(line))
    .slice(-60)
    .join('\n');
}

async function verifyInstalledByPackageStatus(page, fpk) {
  const result = await readPackageStatus(page, fpk);
  if (result?.ok) {
    log(`verified installed package: ${result.data.name} ${result.data.installedInfo.version} (${result.data.installedInfo.status})`);
    return true;
  }
  log(`package status verification did not confirm install: ${JSON.stringify(result).slice(0, 800)}`);
  return false;
}

async function readPackageStatus(page, fpk) {
  const filename = path.basename(fpk);
  const taskID = `app-upload-${Math.random().toString(36).slice(2, 9)}`;
  const bytes = Array.from(fsSync.readFileSync(fpk));
  const result = await page.evaluate(async ({ uploadTaskID, uploadFilename, uploadBytes }) => {
    const file = new File([Uint8Array.from(uploadBytes)], uploadFilename, { type: 'application/octet-stream' });
    const form = new FormData();
    form.append('taskID', uploadTaskID);
    form.append('file', file);
    const uploadResp = await fetch('/app-center/v1/download/upload', {
      method: 'POST',
      body: form,
      credentials: 'include',
    });
    const uploadJson = await uploadResp.json().catch(() => undefined);
    if (!uploadResp.ok || uploadJson?.code !== 0) {
      return { ok: false, uploadJson };
    }
    for (let i = 0; i < 40; i += 1) {
      await new Promise((resolve) => setTimeout(resolve, 500));
      const statusResp = await fetch(`/app-center/v1/download/status?downloadTaskId=${encodeURIComponent(uploadTaskID)}`, {
        credentials: 'include',
      });
      const statusJson = await statusResp.json().catch(() => undefined);
      const data = statusJson?.data;
      if (data?.status === 3) {
        return { ok: false, statusJson };
      }
      if (data?.status === 2 && data?.installed && data?.installedInfo) {
        return {
          ok: data.installedInfo.version === data.version && data.installedInfo.canUpgrade === false,
          data,
        };
      }
      if (data?.status === 2 && data?.appName) {
        return { ok: false, data };
      }
    }
    return { ok: false };
  }, { uploadTaskID: taskID, uploadFilename: filename, uploadBytes: bytes });
  return result;
}

async function installFpkByApi(page, fpk, timeoutMs) {
  const status = await readPackageStatus(page, fpk);
  const data = status?.data;
  if (!data?.appName) {
    throw new Error(`could not read package status: ${JSON.stringify(status).slice(0, 800)}`);
  }
  if (status.ok) {
    log(`already installed package: ${data.name} ${data.version}`);
    return;
  }
  if (!data.installed || !data.installedInfo?.canUpgrade) {
    throw new Error(`API fallback only supports upgrading an installed package: ${JSON.stringify(data).slice(0, 800)}`);
  }

  const query = new URLSearchParams({
    updateVersion: data.version,
    appName: data.appName,
    packageType: data.packageType || 'local',
  });
  const updateInfo = await page.evaluate(async (url) => {
    const response = await fetch(url, { credentials: 'include' });
    return response.json();
  }, `/app-center/v1/update/info?${query.toString()}`);
  const wizardInfo = updateInfo?.data?.wizardInfo;
  if (updateInfo?.code !== 0 || !wizardInfo) {
    throw new Error(`could not read update info: ${JSON.stringify(updateInfo).slice(0, 800)}`);
  }

  const installedVolumeID = wizardInfo.installedVolumeID || 1;
  const startBody = {
    appName: data.appName,
    packageType: data.packageType || 'local',
    updateVersion: data.version,
    systemParameters: {
      agreedToProtocol: true,
      installVolumeID: wizardInfo.installType === 'root' ? 0 : installedVolumeID,
      dataVolumeId: installedVolumeID,
      immediateStart: true,
    },
    customParameters: [],
  };
  const started = await page.evaluate(async (body) => {
    const response = await fetch('/app-center/v1/update/task', {
      method: 'POST',
      credentials: 'include',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify(body),
    });
    return response.json();
  }, startBody);
  const taskId = started?.data?.taskId;
  if (started?.code !== 0 || !taskId) {
    throw new Error(`could not start update task: ${JSON.stringify(started).slice(0, 800)}`);
  }

  const deadline = Date.now() + timeoutMs;
  let lastStatus;
  while (Date.now() < deadline) {
    lastStatus = await page.evaluate(async (id) => {
      const response = await fetch('/app-center/v1/update/status', {
        method: 'POST',
        credentials: 'include',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ taskId: id }),
      });
      return response.json();
    }, taskId);
    if (lastStatus?.data?.status === 2) {
      log(`installed FPK by API fallback: ${fpk}`);
      return;
    }
    if (lastStatus?.data?.status === 3 || lastStatus?.code !== 0) {
      break;
    }
    await page.waitForTimeout(1000);
  }
  throw new Error(`API fallback update failed: ${JSON.stringify(lastStatus).slice(0, 800)}`);
}

async function openAppCenter(page, timeoutMs) {
  const appCenter = page.getByText('应用中心', { exact: false }).first();
  if (await appCenter.isVisible({ timeout: Math.min(timeoutMs, 30000) }).catch(() => false)) {
    await appCenter.click({ timeout: Math.min(timeoutMs, 30000) });
    await page.waitForTimeout(2500);
    await page.waitForLoadState('networkidle', { timeout: 10000 }).catch(() => {});
  }
}

async function uploadFpkFromComputer(page, fpk, timeoutMs) {
  await openAppCenter(page, timeoutMs);
  const opened = await clickFirstVisible(page, ['手动安装'], timeoutMs);
  if (!opened) {
    throw new Error('could not open manual install dialog');
  }
  await page.waitForTimeout(1000);
  const [chooser] = await Promise.all([
    page.waitForEvent('filechooser', { timeout: Math.min(timeoutMs, 30000) }),
    page.getByText('从电脑上传', { exact: true }).click({ timeout: Math.min(timeoutMs, 30000) }),
  ]);
  await chooser.setFiles(fpk);
  await page.waitForTimeout(2500);
}

async function waitForInstallResult(page, timeoutMs, fpk) {
  const deadline = Date.now() + timeoutMs;
  let lastText = '';
  while (Date.now() < deadline) {
    lastText = await readRelevantText(page);
    if (/安装失败|错误|失败/.test(lastText)) {
      throw new Error(`fnOS install failed:\n${lastText}`);
    }
    if (/AiCam Proxy/.test(lastText) && /(打开|停用|卸载)/.test(lastText)) {
      return;
    }
    if (await page.getByText('安装中', { exact: false }).first().isVisible({ timeout: 500 }).catch(() => false)) {
      await page.waitForTimeout(3000);
      continue;
    }
    await page.waitForTimeout(2000);
  }
  if (await verifyInstalledByPackageStatus(page, fpk).catch((error) => {
    log(`package status verification failed: ${error.message || String(error)}`);
    return false;
  })) {
    return;
  }
  throw new Error(`timed out waiting for install result:\n${lastText}`);
}

async function installFpk(page, fpk, timeoutMs) {
  if (!fpk || !fsSync.existsSync(fpk)) {
    throw new Error(`FPK not found: ${fpk}`);
  }

  try {
    await uploadFpkFromComputer(page, fpk, timeoutMs);
  } catch (error) {
    log(`manual install UI unavailable, using API fallback: ${error.message || String(error)}`);
    await installFpkByApi(page, fpk, timeoutMs);
    return;
  }
  if (await page.getByText('同意', { exact: true }).isVisible({ timeout: Math.min(timeoutMs, 30000) }).catch(() => false)) {
    await clickFirstVisible(page, ['同意'], timeoutMs);
    await page.waitForTimeout(3000);
  }

  for (let i = 0; i < 12; i += 1) {
    const text = await readRelevantText(page);
    log(`install step ${i}:\n${text}`);
    const license = page.getByText('我接受许可协议的条款', { exact: true });
    if (await license.isVisible({ timeout: 500 }).catch(() => false)) {
      await license.click({ timeout: Math.min(timeoutMs, 30000) });
      log('accepted license');
      await page.waitForTimeout(800);
    }

    if (await clickFirstVisible(page, ['下一步', '安装', '确定', '完成'], timeoutMs)) {
      await page.waitForTimeout(5000);
      await page.waitForLoadState('networkidle', { timeout: 10000 }).catch(() => {});
      if (await page.getByText('安装中', { exact: false }).first().isVisible({ timeout: 500 }).catch(() => false)) {
        await waitForInstallResult(page, timeoutMs, fpk);
        log(`installed FPK: ${fpk}`);
        return;
      }
      continue;
    }

    if (/安装中/.test(text)) {
      await waitForInstallResult(page, timeoutMs, fpk);
      log(`installed FPK: ${fpk}`);
      return;
    }
    if (/安装失败|错误|失败/.test(text)) {
      throw new Error(`fnOS install failed:\n${text}`);
    }
    await page.waitForTimeout(1500);
  }

  await waitForInstallResult(page, timeoutMs, fpk);
  log(`installed FPK: ${fpk}`);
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
