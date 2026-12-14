// Verify what crawlers receive, including the correspondence between visible answers and JSON-LD.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { GUIDE_KEYS, LOCALES, PLATFORMS, ROUTES } from '../src/i18n/routes.ts';

const read = (file) => readFileSync(new URL('../dist/' + file, import.meta.url), 'utf8');
const site = new URL(process.env.SITE_URL || 'https://adargit.com/').href.replace(/\/?$/, '/');
const index = read('llms.txt');
const sitemap = read('sitemap.xml');
const html = (path) => read((path || 'index') + '.html');
const schema = (page) => JSON.parse(page.match(/<script[^>]+application\/ld\+json[^>]*>(.*?)<\/script>/s)[1]);
const plain = (s) => s.replace(/<[^>]+>/g, '').replaceAll('&amp;', '&').replaceAll('&#39;', "'").replaceAll('&quot;', '"');

test('search crawlers can reach all public pages and the text index', () => {
  const robots = read('robots.txt');
  assert.match(robots, /User-agent: \*\nAllow: \/\n/);
  assert.deepEqual(robots.match(/Disallow:.+/g), ['Disallow: ' + new URL('metrics', site).pathname]);
  assert.ok(robots.includes('Sitemap: ' + site + 'sitemap.xml'));
  assert.ok(index.startsWith('# Adar\n\n> '));
  assert.doesNotMatch(index, /undefined|<[^>]+>/);
  assert.doesNotMatch(sitemap, /\.md<|llms\.txt|\/metrics</);
  const links = Array.from(index.matchAll(/\]\((https?:\/\/[^)]+)\)/g), (m) => m[1]).filter(h => h.startsWith(site));
  assert.equal(links.length, Object.keys(ROUTES).length * LOCALES.length);
  assert.equal(new Set(links).size, links.length);
  for (const [page, routes] of Object.entries(ROUTES)) {
    for (const path of Object.values(routes)) {
      const expected = GUIDE_KEYS.includes(page) ? 'markdown/' + path + '.md' : path;
      assert.ok(links.includes(site + expected), expected);
      assert.doesNotMatch(html(path), /name="robots"[^>]*noindex/);
    }
  }
});

test('each guide has matching Markdown, structured answers and one Adar identity', () => {
  for (const lang of LOCALES) {
    const app = schema(html(ROUTES.home[lang]));
    assert.equal(app['@id'], site + '#adar');
    for (const key of GUIDE_KEYS) {
      const path = ROUTES[key][lang];
      const page = html(path);
      const article = schema(page);
      const file = 'markdown/' + path + '.md';
      const md = read(file);
      assert.equal(article.about['@id'], app['@id']);
      assert.equal(article.url, site + path);
      assert.ok(page.includes('type="text/markdown" href="' + site + file + '"'), file);
      assert.ok(md.startsWith('# [' + article.headline + '](' + site + path + ')'), file);
      assert.doesNotMatch(md, /undefined|<\/?(?:span|code|i|script|div)\b/);
      const answers = [...page.matchAll(/<dt>(.*?)<\/dt>\s*<dd>(.*?)<\/dd>/gs)];
      assert.equal(article.hasPart.length, answers.length);
      for (const [i, [, question, answer]] of answers.entries()) {
        const part = article.hasPart[i];
        assert.equal(part.name, plain(question));
        assert.equal(part.acceptedAnswer.text, plain(answer));
        assert.ok(md.includes('### ' + part.name + '\n'), path);
        assert.ok(md.replace(/[`*]/g, '').includes(part.acceptedAnswer.text.replace(/[`*]/g, '')), path);
      }
    }
  }
});

test('every platform guide points to the right localized installer selector', () => {
  const anchors = { en: 'download', es: 'descarga', eu: 'deskarga' };
  for (const os of PLATFORMS) {
    for (const lang of LOCALES) {
      const path = ROUTES[os][lang];
      const href = new URL(ROUTES.home[lang] + '?os=' + os + '#' + anchors[lang], site);
      const page = html(path);
      assert.equal(page.split('href="' + href.pathname + href.search + href.hash + '"').length - 1, 5, path);
      assert.ok(read('markdown/' + path + '.md').includes('(' + href.href + ')'));
      assert.ok(html(ROUTES.home[lang]).includes('id="' + anchors[lang] + '"'));
    }
  }
});
