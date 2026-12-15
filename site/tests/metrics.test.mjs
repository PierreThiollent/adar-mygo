import { test } from 'node:test';
import assert from 'node:assert/strict';
import { onRequest } from '../functions/metrics.js';
import { referrerSource } from '../src/lib/metrics.js';

const site = 'https://adargit.com';
function send(metric, headers = {}, method = 'POST', host = site) {
  const request = new Request(host + '/metrics', {
    method, headers: { Origin: site, 'X-Adar-Metric': metric, ...headers },
  });
  const points = [];
  const env = { SITE_METRICS: { writeDataPoint(point) { points.push(point); } } };
  const response = onRequest({ request, env });
  assert.equal(response.headers.has('Set-Cookie'), false);
  return [response.status, points];
}

test('referrers reduce to a fixed source, even with sensitive paths or misleading hosts', () => {
  assert.equal(referrerSource(null, site), 'direct');
  assert.equal(referrerSource(new URL(site + '/es'), site), 'internal');
  assert.equal(referrerSource(new URL('https://www.google.es/search?q=private'), site), 'google');
  assert.equal(referrerSource(new URL('https://www.libhunt.com/r/test'), site), 'libhunt');
  assert.equal(referrerSource(new URL('https://github.com.invalid/secret'), site), 'other');
});

test('AI referrals record only the service name, never a conversation path or query', () => {
  for (const [host, source] of [
    ['chatgpt.com', 'chatgpt'], ['claude.ai', 'claude'], ['www.perplexity.ai', 'perplexity'],
    ['gemini.google.com', 'gemini'], ['copilot.microsoft.com', 'copilot'],
  ]) {
    const referrer = new URL('https://' + host + '/chat/private?question=private');
    assert.equal(referrerSource(referrer, site), source);
    const [status, [point]] = send('view,linux,eu,' + source + ',-', { Referer: referrer.href });
    assert.equal(status, 204);
    assert.deepEqual(point.blobs, ['view', 'linux', 'eu', source, '-', '-']);
    assert.equal(referrerSource(new URL('https://' + host + '.example.org'), site), 'other');
  }
});

test('one normalized point for each view, call to action and installer click', () => {
  for (const [file, system] of Object.entries({ dmg: 'macos', zip: 'macos', exe: 'windows', deb: 'linux', appimage: 'linux' })) {
    const data = ['download', 'githubDesktop', 'es', 'libhunt', file];
    assert.deepEqual(send(data.join(','), { Referer: site + '/?secret', Cookie: 'private=ignored' }),
      [204, [{ indexes: ['githubDesktop'], blobs: [...data, system] }]]);
  }
  assert.equal(send('view,sourcetree,eu,internal,-')[1].length, 1);
  assert.equal(send('cta,freeGit,en,direct,-')[1].length, 1);
  assert.deepEqual(send('download,alternatives,eu,chatgpt,appimage')[1][0].blobs,
    ['download', 'alternatives', 'eu', 'chatgpt', 'appimage', 'linux']);
});

test('rejects unknown values, other origins and mismatched metrics', () => {
  for (const input of ['view,home,en,example.com,-', 'view,home,en,direct,exe', 'download,freeGit,es,bing,-',
    'view,constructor,eu,bing,-', 'other,home,eu,google,-', 'view,home,fr,bing,-', 'view,home,en,direct,-,extra']) {
    assert.deepEqual(send(input), [400, []]);
  }
  const input = 'view,home,en,google,-';
  assert.deepEqual(send(input, { Origin: 'https://example.org' }), [403, []]);
  assert.deepEqual(send(input, { 'Sec-Fetch-Site': 'cross-site' }), [403, []]);
  assert.deepEqual(send(input, {}, 'GET'), [405, []]);
  assert.deepEqual(send(input, {}, 'POST', 'https://preview.pages.dev'), [403, []]);
  for (const signal of ['DNT', 'Sec-GPC']) assert.deepEqual(send(input, { [signal]: '1' }), [204, []]);
});
