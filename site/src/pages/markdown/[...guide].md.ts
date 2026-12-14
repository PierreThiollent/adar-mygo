// Static, readable alternatives to the visual guides. Only the HTML URLs go into the sitemap.
import { absoluteUrl, downloadUrl, GUIDE_KEYS, LOCALES, ROUTES, type GuideKey, type Locale } from '../../i18n/config';
import { examples, guides, guideUI, plainText } from '../../i18n/guides';
import { home } from '../../i18n/home';
import { SITE_URL } from '../../lib/url';

interface Props { page: GuideKey; lang: Locale }

export function getStaticPaths() {
  return GUIDE_KEYS.flatMap((page) => LOCALES.map((lang) => ({
    params: { guide: ROUTES[page][lang] }, props: { page, lang },
  })));
}

// Guide copy contains only trusted inline emphasis, serif spans and code.
const inline = (s: string) => plainText(s.replace(/<\/?code>/g, '`').replace(/<\/?i>/g, '*'));

export function GET({ props: { page, lang } }: { props: Props }) {
  const t = guides[page][lang];
  const parts = [`# [${plainText(t.heading)}](${absoluteUrl(page, lang)})`, t.intro, t.caption];

  if ('table' in t) {
    const { title, product, rows, checked, sources } = t.table;
    parts.push('## ' + plainText(title));
    for (const [feature, adar, other] of rows) {
      parts.push(`### ${feature}`, `- Adar: ${adar}\n- ${product}: ${other}`);
    }
    parts.push(checked, sources.map(([label, href]) => `- [${label}](${href})`).join('\n'));
  }

  parts.push('## ' + plainText(t.stepsTitle),
    t.steps.map(([title, text], i) => `${i + 1}. **${title}** ${inline(text)}`).join('\n'));

  if (page === 'worktrees' || page === 'recovery') {
    const { terminal } = guides[page][lang];
    const { commands, doc } = examples[page];
    parts.push('## ' + plainText(terminal.title), inline(terminal.text),
      ['```sh', ...commands, '```'].join('\n'), `[${terminal.docs}](https://git-scm.com/docs/${doc})`);
  }

  parts.push('## ' + guideUI[lang].questions);
  for (const [question, answer] of t.questions) parts.push('### ' + question, inline(answer));
  parts.push(`[${t.related[1]}](${absoluteUrl(t.related[0], lang)})`,
    `[${home[lang].hero.download}](${new URL(downloadUrl(page, lang), SITE_URL).href})`);

  return new Response(parts.join('\n\n') + '\n', { headers: { 'Content-Type': 'text/markdown; charset=utf-8' } });
}
