import type { Locale } from '../i18n/routes';
import { anchor } from '../i18n/config';
import { plainText } from '../i18n/guides';

export function answerSchema(questions: string[][], canonical: string, lang: Locale) {
  return questions.map(([name, text], i) => ({
    '@type': 'Question', name, url: canonical + '#' + anchor('questions', lang) + '-' + (i + 1),
    acceptedAnswer: { '@type': 'Answer', text: plainText(text).replaceAll('`', '') },
  }));
}
