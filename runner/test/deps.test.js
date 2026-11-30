// Backend dependencies (deps.js, docs/page-backends.md "Dependencies"):
// installed per (dependencies, platform, ABI), resolved by name from the
// bundle, and only the versions that have some may load addons. A fake
// pnpm (fixtures/fake-pnpm.mjs) keeps these tests off the network; the last
// one runs the real pnpm with better-sqlite3 when RUNNER_TEST_PNPM=1.

import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import { after, before, describe, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import os from 'node:os';
import { DepsCache } from '../src/deps.js';
import { TOKEN, backendWith, logText, startRunner, until } from './helpers.js';

const FAKE_PNPM = fileURLToPath(new URL('./fixtures/fake-pnpm.mjs', import.meta.url));

const SOURCE = `
import a from 'dep-a';
import sub from 'dep-a/sub';
import scoped from '@scope/dep-b';
import { writeFileSync, readFileSync } from 'node:fs';
import path from 'node:path';
export default {
  async fetch(request, ctx) {
    const file = path.join(ctx.dataDir, 'note.txt');
    writeFileSync(file, 'hi');
    return Response.json({ a, sub, scoped, note: readFileSync(file, 'utf8'), dataDir: ctx.dataDir, addons: process.execArgv.includes('--allow-addons') });
  },
};`;

const PLAIN = `export default { fetch: () => Response.json({ addons: process.execArgv.includes('--allow-addons') }) };`;

const DEPS = { 'dep-a': '1.0.0', '@scope/dep-b': '2.0.0-rc.1' };

function prepare(r, v, wait = 0, page = 'page-1') {
  return fetch(`${r.url}/prepare?wait=${wait}`, {
    method: 'POST',
    headers: { authorization: `Bearer ${TOKEN}`, 'content-type': 'application/json' },
    body: JSON.stringify({ page: { id: page, version: 1, title: 'T' }, ...v }),
  }).then(async (res) => ({ status: res.status, body: await res.json() }));
}

async function installs(r) {
  try {
    const text = await fs.readFile(path.join(r.dataDir ?? r, 'deps', 'installs.log'), 'utf8');
    return text.trim().split('\n').map((l) => JSON.parse(l)).filter((l) => l.dependencies);
  } catch {
    return [];
  }
}

describe('dependencies with a fake pnpm', () => {
  let r;
  const env = { PATH: process.env.PATH, SPECOLA_RUNNER_TOKEN: TOKEN };
  before(async () => {
    r = await startRunner({ firstByteMs: 1500 }, { deps: { pnpm: FAKE_PNPM, env } });
  });
  after(() => r.close());

  test('are installed once, resolved by name, and the worker may load addons', async () => {
    const v = r.publish(backendWith({ dependencies: DEPS }, SOURCE));
    const [res1, res2] = await Promise.all([r.invoke({ page: 'p1', ...v }), r.invoke({ page: 'p1', ...v })]);
    assert.equal(res1.status, 200, await res1.clone().text());
    assert.equal(res2.status, 200);
    const body = await res1.json();
    assert.deepEqual(body.a, { name: 'dep-a', version: '1.0.0' });
    assert.equal(body.sub, 'sub of dep-a');
    assert.deepEqual(body.scoped, { name: '@scope/dep-b', version: '2.0.0-rc.1' });
    assert.equal(body.note, 'hi');
    assert.equal(body.dataDir, path.join(r.dataDir, 'pages', 'p1', 'data'));
    assert.equal(body.addons, true);

    // Another page with the same dependencies shares the install.
    const v2 = r.publish(backendWith({ dependencies: { '@scope/dep-b': '2.0.0-rc.1', 'dep-a': '1.0.0' } }, SOURCE));
    assert.equal((await r.invoke({ page: 'p2', ...v2 })).status, 200);
    const runs = await installs(r);
    assert.equal(runs.length, 1);
    assert.deepEqual(runs[0].dependencies, DEPS);
    assert.ok(runs[0].args.includes('--config.dangerously-allow-all-builds=true'));
    assert.equal(runs[0].token, null, 'the runner token never reaches pnpm');
    assert.equal(runs[0].home, path.join(r.dataDir, 'deps', '.home'));
    assert.match(await logText(r, 'p1'), /installing dependencies dep-a@1\.0\.0, @scope\/dep-b@2\.0\.0-rc\.1 for [a-z0-9-]+, Node .* \(ABI \d+\)…[\s\S]*dependencies installed in/);
  });

  test('a backend without dependencies keeps addons off', async () => {
    const v = r.publish(backendWith({}, PLAIN));
    const res = await r.invoke({ page: 'p3', ...v });
    assert.deepEqual(await res.json(), { addons: false });
  });

  test('a long install answers 503 and goes on for the next call', async () => {
    env.npm_config_fake_delay_ms = '2500';
    try {
      const v = r.publish(backendWith({ dependencies: { 'dep-slow': '1.0.0' } }, `import s from 'dep-slow'; export default { fetch: () => Response.json(s) };`));
      const res = await r.invoke({ page: 'p4', ...v });
      assert.equal(res.status, 503);
      assert.equal(res.headers.get('x-specola-error'), 'backend-unavailable');
      assert.match((await res.json()).message, /dependencies are being installed/);
      await until(async () => (await logText(r, 'p4')).includes('dependencies installed'));
      const ok = await r.invoke({ page: 'p4', ...v });
      assert.deepEqual(await ok.json(), { name: 'dep-slow', version: '1.0.0' });
    } finally {
      delete env.npm_config_fake_delay_ms;
    }
  });

  test('a failed install is reported and remembered', async () => {
    env.npm_config_fake_fail = '1';
    try {
      const v = r.publish(backendWith({ dependencies: { 'dep-missing': '9.9.9' } }, PLAIN));
      const res = await r.invoke({ page: 'p5', ...v });
      assert.equal(res.status, 500);
      assert.match((await res.json()).message, /Installing the backend's dependencies failed \(exit 1\)/);
      assert.match(await logText(r, 'p5'), /installing dep-missing@9\.9\.9 failed \(exit 1\):\nERR_PNPM_FETCH_404/);
      delete env.npm_config_fake_fail;
      // Not tried again at once: no install storm from a page that fails.
      assert.equal((await r.invoke({ page: 'p5', ...v })).status, 500);
      assert.equal((await installs(r)).filter((i) => i.dependencies['dep-missing']).length, 0);
    } finally {
      delete env.npm_config_fake_fail;
    }
  });

  test('prepare installs at publish time, so the first call finds them', async () => {
    const v = r.publish(backendWith({ dependencies: { 'dep-pre': '1.0.0' } }, `import d from 'dep-pre'; export default { fetch: () => Response.json(d) };`));
    const res = await prepare(r, v, 5000, 'p6');
    assert.equal(res.status, 200);
    assert.equal(res.body.status, 'ready');
    assert.deepEqual(res.body.dependencies, { 'dep-pre': '1.0.0' });
    assert.match(res.body.platform, /^[a-z0-9]+-/);
    const before = (await installs(r)).length;
    const call = await r.invoke({ page: 'p6', ...v });
    assert.deepEqual(await call.json(), { name: 'dep-pre', version: '1.0.0' });
    assert.equal((await installs(r)).length, before, 'no install at the first call');
    assert.match(await logText(r, 'p6'), /dependencies installed/);

    // Without dependencies there is nothing to prepare.
    assert.deepEqual((await prepare(r, r.publish(backendWith({}, PLAIN)))).body, { status: 'none' });
  });

  test('prepare answers installing when it does not wait long enough, and failed with the reason', async () => {
    env.npm_config_fake_delay_ms = '800';
    try {
      const v = r.publish(backendWith({ dependencies: { 'dep-later': '1.0.0' } }, PLAIN));
      assert.equal((await prepare(r, v, 50)).body.status, 'installing');
      assert.equal((await prepare(r, v, 5000)).body.status, 'ready');
    } finally {
      delete env.npm_config_fake_delay_ms;
    }
    env.npm_config_fake_fail = '1';
    try {
      const bad = r.publish(backendWith({ dependencies: { 'dep-nope': '1.0.0' } }, PLAIN));
      const res = await prepare(r, bad, 5000, 'p7');
      assert.equal(res.body.status, 'failed');
      assert.match(res.body.message, /failed \(exit 1\)/);
      assert.match(await logText(r, 'p7'), /ERR_PNPM_FETCH_404/);
      // A call within the next 10 minutes doesn't try again; publishing again does.
      delete env.npm_config_fake_fail;
      assert.equal((await r.invoke({ page: 'p7', ...bad })).status, 500);
      assert.equal((await prepare(r, bad, 5000, 'p7')).body.status, 'ready');
    } finally {
      delete env.npm_config_fake_fail;
    }
  });

  test('prepare checks its body', async () => {
    const res = await fetch(`${r.url}/prepare`, { method: 'POST', headers: { authorization: `Bearer ${TOKEN}` }, body: JSON.stringify({ page: { id: 'p' }, versionId: 'v', codeHash: 'x' }) });
    assert.equal(res.status, 400);
    assert.equal((await fetch(`${r.url}/prepare`, { headers: { authorization: `Bearer ${TOKEN}` } })).status, 405);
  });

  test('health says how dependencies are installed', async () => {
    const res = await fetch(`${r.url}/health`, { headers: { authorization: `Bearer ${TOKEN}` } });
    const { dependencies } = await res.json();
    assert.equal(dependencies.enabled, true);
    assert.equal(dependencies.abi, process.versions.modules);
    assert.match(dependencies.platform, new RegExp(`^${process.platform}-${process.arch}`));
  });
});

test('installs unused for the retention period are removed, the store pruned, and installed again when needed', async () => {
  const dataDir = await fs.mkdtemp(path.join(os.tmpdir(), 'specola-deps-'));
  let t = Date.parse('2026-11-01T00:00:00Z');
  const cache = new DepsCache({ dataDir, pnpm: FAKE_PNPM, retentionDays: 30, env: { PATH: process.env.PATH }, now: () => t });
  try {
    const old = await cache.ensure({ 'dep-old': '1.0.0' });
    t += 20 * 86_400_000;
    const recent = await cache.ensure({ 'dep-recent': '1.0.0' });
    t += 5 * 86_400_000;
    await cache.ensure({ 'dep-old': '1.0.0' }); // used on day 25
    t += 6 * 86_400_000; // day 31: dep-old used 6 days ago, dep-recent 11
    assert.deepEqual(await cache.collect(), []);
    t += 19 * 86_400_000;
    await cache.ensure({ 'dep-recent': '1.0.0' }); // used on day 50
    t += 6 * 86_400_000; // day 56: dep-old unused for 31 days, dep-recent for 6
    const lines = [];
    const removed = await cache.collect((l) => lines.push(l));
    assert.deepEqual(removed, [path.basename(old)]);
    await assert.rejects(fs.access(old));
    await fs.access(recent);
    assert.match(lines.join('\n'), /removed 1 install\(s\) unused for 30 days/);
    const log = (await fs.readFile(path.join(dataDir, 'deps', 'installs.log'), 'utf8')).trim().split('\n').map((l) => JSON.parse(l));
    assert.deepEqual(log.at(-1).args.slice(0, 2), ['store', 'prune']);
    // Needed again: installed again.
    assert.equal(await cache.ensure({ 'dep-old': '1.0.0' }), old);
    assert.equal((await installs(dataDir)).filter((i) => i.dependencies['dep-old']).length, 2);
  } finally {
    await fs.rm(dataDir, { recursive: true, force: true });
  }
});

test('with RUNNER_DEPS=off a backend with dependencies answers an error', async () => {
  const r = await startRunner({}, { deps: { enabled: false } });
  try {
    const v = r.publish(backendWith({ dependencies: DEPS }, SOURCE));
    const res = await r.invoke(v);
    assert.equal(res.status, 500);
    assert.match((await res.json()).message, /does not install backend dependencies \(RUNNER_DEPS=off\)/);
  } finally {
    await r.close();
  }
});

test('the real pnpm installs better-sqlite3, which the backend loads', { skip: process.env.RUNNER_TEST_PNPM !== '1' && 'set RUNNER_TEST_PNPM=1 (needs pnpm and the npm registry)' }, async () => {
  const r = await startRunner({ firstByteMs: 120_000, requestMs: 180_000 }, { deps: { env: process.env } });
  try {
    const v = r.publish(
      backendWith(
        { dependencies: { 'better-sqlite3': '12.4.1' } },
        `import Database from 'better-sqlite3';
         import path from 'node:path';
         export default {
           fetch(request, ctx) {
             const db = new Database(path.join(ctx.dataDir, 'app.db'));
             db.exec('CREATE TABLE IF NOT EXISTS t (n INTEGER)');
             db.prepare('INSERT INTO t VALUES (?)').run(1);
             const row = db.prepare('SELECT count(*) AS n, sqlite_version() AS v FROM t').get();
             db.close();
             return Response.json(row);
           },
         };`,
      ),
    );
    // Installed at publish time, as specola asks at commit.
    const prep = await prepare(r, v, 120_000);
    assert.equal(prep.body.status, 'ready', `${JSON.stringify(prep.body)}\n${await logText(r)}`);
    const res = await r.invoke(v);
    const text = await res.text();
    assert.equal(res.status, 200, `${text}\n${await logText(r)}`);
    assert.equal((await logText(r)).match(/installing dependencies/g).length, 1);
    assert.equal(JSON.parse(text).n, 1);
    assert.equal((await (await r.invoke(v)).json()).n, 2);
  } finally {
    await r.close();
  }
});
