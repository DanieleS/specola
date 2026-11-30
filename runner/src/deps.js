// The dependency cache: the npm packages a version's manifest lists under
// "dependencies", installed with pnpm for this runner's platform and Node
// (docs/page-backends.md, "Dependencies"). The build leaves them out of the
// bundle, so the worker resolves them here.
//
//   deps/.store/                  pnpm's content-addressed store, shared
//   deps/.home/                   HOME, cache and state of pnpm itself
//   deps/{key}/package.json       {"dependencies": {...exact versions}}
//   deps/{key}/node_modules/…
//   deps/{key}/.used              when the install was last used (ms since epoch)
//
// key = sha256 of the dependencies, the platform and the Node ABI: pages
// with the same dependencies share an install, and a runner on a new Node
// installs again rather than load addons built for another ABI. Like the
// code cache, a directory is only ever created whole (installed aside,
// then renamed into place), so one that exists is complete.
//
// Installs happen when a version is published (POST /prepare, from
// specola), and again on demand when a call finds its install gone: one
// that no version used for the retention period is removed (collect()),
// and pnpm's store is pruned of what no install links any more.

import { spawn } from 'node:child_process';
import { createHash, randomBytes } from 'node:crypto';
import fs from 'node:fs/promises';
import path from 'node:path';
import { RunnerError } from './errors.js';

const FAILURE_MEMORY_MS = 10 * 60_000;
// How often an install in use records it (a worker uses it on every call).
const TOUCH_EVERY_MS = 60 * 60_000;
const DAY_MS = 24 * 60 * 60_000;
const KEY = /^[0-9a-f]{64}$/;
const OUTPUT_TAIL = 8 * 1024;

// What of the runner's environment reaches pnpm and the packages' install
// scripts: how to reach the registry, never the runner's token.
const PASS_ENV = /^(PATH|HTTPS?_PROXY|https?_proxy|NO_PROXY|no_proxy|NODE_EXTRA_CA_CERTS|SSL_CERT_FILE|SSL_CERT_DIR|npm_config_.*|NPM_CONFIG_.*)$/;

/** The dependencies a version's code declares, from its backend.json: {} when none. */
export async function dependenciesOf(codeDir) {
  try {
    const m = JSON.parse(await fs.readFile(path.join(codeDir, 'backend.json'), 'utf8'));
    const d = m?.dependencies;
    if (d && typeof d === 'object' && !Array.isArray(d)) {
      return Object.fromEntries(Object.entries(d).filter(([, v]) => typeof v === 'string'));
    }
  } catch {
    // entryOf says what is wrong with a missing or broken manifest
  }
  return {};
}

/** The platform installs are for: os, arch, libc and Node ABI. */
export function platformOf() {
  const glibc = process.report?.getReport?.().header?.glibcVersionRuntime;
  const libc = process.platform === 'linux' ? (glibc ? 'glibc' : 'musl') : '';
  return {
    id: [process.platform, process.arch, libc].filter(Boolean).join('-'),
    node: process.versions.node,
    abi: process.versions.modules,
  };
}

export class DepsCache {
  #inflight = new Map(); // key → Promise<dir>
  #failed = new Map(); // key → {at, err}
  #touched = new Map(); // key → when .used was last written

  /**
   * @param {{dataDir: string, enabled?: boolean, pnpm?: string, registry?: string,
   *   timeoutMs?: number, retentionDays?: number, env?: NodeJS.ProcessEnv, now?: () => number}} opts
   */
  constructor({ dataDir, enabled = true, pnpm = 'pnpm', registry = '', timeoutMs = 300_000, retentionDays = 30, env = process.env, now = Date.now }) {
    this.root = path.join(dataDir, 'deps');
    Object.assign(this, { enabled, pnpm, registry, timeoutMs, retentionDays, env, now });
    this.platform = platformOf();
  }

  keyOf(deps) {
    const sorted = Object.keys(deps).sort().map((n) => [n, deps[n]]);
    return createHash('sha256').update(JSON.stringify({ deps: sorted, platform: this.platform.id, abi: this.platform.abi })).digest('hex');
  }

  /** Removes installs a previous process left half done. */
  async sweep() {
    let names = [];
    try {
      names = await fs.readdir(this.root);
    } catch (err) {
      if (err.code !== 'ENOENT') throw err;
    }
    for (const n of names) {
      if (n.startsWith('.tmp-')) await fs.rm(path.join(this.root, n), { recursive: true, force: true });
    }
  }

  /** Whether deps are installed already (no install starts). */
  async ready(deps) {
    return exists(path.join(this.root, this.keyOf(deps)));
  }

  /**
   * The directory holding deps installed, installing them first if need be.
   * log(level, text) gets what the install does, for the page's backend log.
   * Throws a RunnerError when they can't be installed.
   */
  async ensure(deps, log = () => {}, { retry = false } = {}) {
    if (!this.enabled) {
      throw new RunnerError(500, 'backend-error', `This runner does not install backend dependencies (RUNNER_DEPS=off), and this backend needs ${list(deps)}.`);
    }
    const key = this.keyOf(deps);
    const dir = path.join(this.root, key);
    if (await exists(dir)) {
      await this.#touch(key, dir);
      return dir;
    }
    const failed = this.#failed.get(key);
    if (failed && !retry && this.now() - failed.at < FAILURE_MEMORY_MS) throw failed.err;
    let p = this.#inflight.get(key);
    if (!p) {
      p = this.#install(deps, dir, log)
        .then(
          async (d) => {
            this.#failed.delete(key);
            await this.#touch(key, d, true);
            return d;
          },
          (err) => {
            this.#failed.set(key, { at: this.now(), err });
            throw err;
          },
        )
        .finally(() => this.#inflight.delete(key));
      this.#inflight.set(key, p);
    }
    return p;
  }

  /**
   * Where an install of deps is: {status: "ready" | "installing" |
   * "failed", message?}, after waiting up to waitMs for one in progress
   * (or started by this call: the install is ensured first). A publish
   * tries again at once after a failure: it may be a new attempt at a
   * transient one.
   */
  async prepare(deps, log, waitMs = 0) {
    const install = this.ensure(deps, log, { retry: true });
    install.catch(() => {});
    let timer;
    const late = new Promise((resolve) => {
      timer = setTimeout(resolve, waitMs, null);
    });
    try {
      const dir = await Promise.race([install, late]);
      return dir === null ? { status: 'installing' } : { status: 'ready' };
    } catch (err) {
      return { status: 'failed', message: err.message };
    } finally {
      clearTimeout(timer);
    }
  }

  // Records that an install is in use, at most once an hour (unless force).
  async #touch(key, dir, force = false) {
    const t = this.now();
    if (!force && t - (this.#touched.get(key) ?? 0) < TOUCH_EVERY_MS) return;
    this.#touched.set(key, t);
    await fs.writeFile(path.join(dir, '.used'), String(t)).catch(() => {});
  }

  /**
   * Removes the installs not used for retentionDays (an install in use is
   * touched at least hourly, so none a worker runs on), then prunes pnpm's
   * store of the packages no install links any more. Returns the keys
   * removed. log(text) says what it did.
   */
  async collect(log = () => {}) {
    let names = [];
    try {
      names = await fs.readdir(this.root);
    } catch (err) {
      if (err.code !== 'ENOENT') throw err;
    }
    const cutoff = this.now() - this.retentionDays * DAY_MS;
    const removed = [];
    for (const key of names) {
      if (!KEY.test(key) || this.#inflight.has(key)) continue;
      const dir = path.join(this.root, key);
      let used = Number(await fs.readFile(path.join(dir, '.used'), 'utf8').catch(() => NaN));
      if (!Number.isFinite(used)) used = (await fs.stat(dir).catch(() => null))?.mtimeMs ?? 0;
      if (used >= cutoff) continue;
      await fs.rm(dir, { recursive: true, force: true });
      this.#touched.delete(key);
      removed.push(key);
    }
    if (removed.length) {
      log(`dependencies: removed ${removed.length} install(s) unused for ${this.retentionDays} days`);
      const { code, output } = await run(this.pnpm, ['store', 'prune', `--store-dir=${path.join(this.root, '.store')}`], {
        cwd: this.root,
        env: this.#env(),
        timeoutMs: this.timeoutMs,
      });
      if (code !== 0) log(`dependencies: pruning pnpm's store failed (exit ${code}): ${output.trim().split('\n').slice(-3).join(' ')}`);
    }
    return removed;
  }

  #env() {
    const home = path.join(this.root, '.home');
    const env = { HOME: home, XDG_CACHE_HOME: path.join(home, 'cache'), XDG_DATA_HOME: path.join(home, 'data'), XDG_STATE_HOME: path.join(home, 'state'), CI: '1' };
    for (const [k, v] of Object.entries(this.env)) if (PASS_ENV.test(k) && v !== undefined) env[k] = v;
    return env;
  }

  /** Forgets failed installs, so the next call tries again at once. */
  retry() {
    this.#failed.clear();
  }

  async #install(deps, dir, log) {
    const started = this.now();
    const { id, node, abi } = this.platform;
    log('info', `installing dependencies ${list(deps)} for ${id}, Node ${node} (ABI ${abi})…`);
    const tmp = path.join(this.root, `.tmp-${randomBytes(8).toString('hex')}`);
    const home = path.join(this.root, '.home');
    await fs.mkdir(tmp, { recursive: true });
    await fs.mkdir(home, { recursive: true });
    try {
      await fs.writeFile(path.join(tmp, 'package.json'), JSON.stringify({ name: 'specola-backend-deps', private: true, dependencies: deps }, null, 2) + '\n');
      const args = [
        'install',
        '--prod',
        '--ignore-workspace',
        '--reporter=append-only',
        `--store-dir=${path.join(this.root, '.store')}`,
        // Native packages build or fetch their binary in an install script.
        '--config.dangerously-allow-all-builds=true',
        '--config.package-import-method=hardlink',
        '--config.confirm-modules-purge=false',
        '--config.update-notifier=false',
      ];
      if (this.registry) args.push(`--registry=${this.registry}`);
      const env = this.#env();
      const { code, output, timedOut } = await run(this.pnpm, args, { cwd: tmp, env, timeoutMs: this.timeoutMs });
      await fs.writeFile(path.join(tmp, 'install.log'), output).catch(() => {});
      if (code !== 0) {
        const why = timedOut ? `did not finish within ${Math.round(this.timeoutMs / 1000)} s` : `failed (exit ${code})`;
        const tail = output.trim().split('\n').slice(-15).join('\n');
        log('error', `installing ${list(deps)} ${why}:\n${tail}`);
        throw new RunnerError(500, 'backend-error', `Installing the backend's dependencies ${why}; the backend log has pnpm's output.`);
      }
      try {
        await fs.rename(tmp, dir);
      } catch (err) {
        // An earlier process put it in place first: that one is complete.
        if (err.code !== 'EEXIST' && err.code !== 'ENOTEMPTY') throw err;
      }
      log('info', `dependencies installed in ${((this.now() - started) / 1000).toFixed(1)} s`);
      return dir;
    } finally {
      await fs.rm(tmp, { recursive: true, force: true });
    }
  }
}

function list(deps) {
  return Object.entries(deps)
    .map(([n, v]) => `${n}@${v}`)
    .join(', ');
}

function run(cmd, args, { cwd, env, timeoutMs }) {
  return new Promise((resolve) => {
    let output = '';
    let timedOut = false;
    const keep = (chunk) => {
      output = (output + chunk).slice(-OUTPUT_TAIL * 8);
    };
    let child;
    try {
      child = spawn(cmd, args, { cwd, env, stdio: ['ignore', 'pipe', 'pipe'] });
    } catch (err) {
      resolve({ code: -1, output: `cannot run ${cmd}: ${err.message}`, timedOut });
      return;
    }
    child.stdout.setEncoding('utf8').on('data', keep);
    child.stderr.setEncoding('utf8').on('data', keep);
    const timer = setTimeout(() => {
      timedOut = true;
      child.kill('SIGKILL');
    }, timeoutMs);
    child.on('error', (err) => {
      clearTimeout(timer);
      resolve({ code: -1, output: output + `\ncannot run ${cmd}: ${err.message}`, timedOut });
    });
    child.on('close', (code) => {
      clearTimeout(timer);
      resolve({ code: code ?? -1, output, timedOut });
    });
  });
}

async function exists(p) {
  try {
    await fs.access(p);
    return true;
  } catch {
    return false;
  }
}
