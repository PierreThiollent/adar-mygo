import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { LOCALES, ROUTES } from '../src/i18n/routes.ts';

const bundle = fileURLToPath(new URL('../dist/adar-lab.bundle', import.meta.url));

test('the offline practice repository reproduces the examples printed in all three languages', t => {
  const temp = mkdtempSync(join(tmpdir(), 'adar-guide-'));
  t.after(() => rmSync(temp, { recursive: true, force: true }));
  const options = {
    cwd: temp, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'],
    env: { PATH: process.env.PATH, HOME: temp, GIT_CONFIG_NOSYSTEM: '1', LC_ALL: 'C',
      GIT_AUTHOR_NAME: 'Demo', GIT_AUTHOR_EMAIL: 'demo@example.com',
      GIT_COMMITTER_NAME: 'Demo', GIT_COMMITTER_EMAIL: 'demo@example.com' },
  };
  const git = (...args) => execFileSync('git', args, options).trimEnd();
  const printed = (page, sample) => {
    for (const lang of LOCALES) {
      const file = new URL('../dist/markdown/' + ROUTES[page][lang] + '.md', import.meta.url);
      assert.ok(readFileSync(file, 'utf8').includes(sample), page + '/' + lang + ' → ' + sample);
    }
  };
  git('clone', '-b', 'main', bundle, 'adar-lab');
  options.cwd = join(temp, 'adar-lab');
  git('bundle', 'verify', bundle);
  const patches = git('range-diff', '--no-color', 'old-base..reviewed', 'new-base..current');
  printed('since', patches);
  assert.equal(git('diff', '--name-only', 'rebased', 'current'), 'src/currency.ts');
  assert.equal(git('diff', '--name-only', 'new-base', 'current'), 'src/currency.ts\nsrc/tax.ts');
  assert.equal(git('diff', '--name-only', 'reviewed', 'current'), 'README.md\nsrc/currency.ts');
  const merged = git('branch', '-r', '--merged', 'origin/main');
  assert.ok(merged.includes('origin/fix/tax') && !merged.includes('origin/feat/cart'));
  assert.equal(git('diff', '--stat', 'origin/feat/cart', 'main'), '');
  printed('cleanup', merged);
  printed('aiReview', git('diff', 'main...origin/review-demo').split('\n').slice(-3).join('\n'));
  assert.throws(() => git('merge', 'origin/holiday'), err => {
    const line = err.stdout.split('\n').find(s => s.startsWith('CONFLICT (content)'));
    if (!line) return false;
    printed('conflicts', line);
    return err.status === 1;
  });
  assert.equal(git('diff', '--name-only', '--diff-filter=U'), 'src/checkout.ts');
  git('merge', '--abort');
  git('bisect', 'start', 'v2-bad', 'v1-good');
  const run = git('bisect', 'run', 'git', 'grep', '-q', 'minNights = 1', 'HEAD', '--', 'src/rules.ts');
  const result = run.match(/[a-f0-9]{40} is the first bad commit/);
  assert.ok(result);
  printed('history', result[0]);
  git('bisect', 'reset');
  assert.equal(git('branch', '--show-current'), 'main');
  assert.equal(git('status', '--short'), '');
  assert.equal(git('log', '-SminNights', '--format=%s', '--', 'src/rules.ts'), 'Add booking rules');
  assert.equal(git('log', '-GminNights.*=', '--format=%s', '--', 'src/rules.ts'), 'Change minimum stay\nAdd booking rules');
  // Every undo choice starts at the same clean tip in the disposable clone.
  for (const action of ['soft', 'mixed', 'amend', 'revert']) {
    git('switch', '-c', 'try-' + action, 'main');
    if (action === 'amend') {
      git('commit', '--amend', '--only', '-m', 'Edited subject');
      assert.equal(git('diff', '--stat', 'main', 'HEAD'), '');
      assert.equal(git('log', '-1', '--format=%s'), 'Edited subject');
    } else if (action === 'revert') {
      git('revert', '--no-edit', 'HEAD');
      assert.equal(git('diff', '--stat', 'before-cart', 'HEAD'), '');
      assert.equal(git('rev-parse', 'HEAD~1'), git('rev-parse', 'main'));
    } else {
      git('reset', '--' + action, 'HEAD~1');
      assert.equal(git('status', '--short'), (action === 'soft' ? 'A  ' : '?? ') + 'src/cart.ts');
      git('add', 'src/cart.ts');
      git('commit', '-m', 'Check the restored file');
    }
    git('switch', 'main');
  }
});
