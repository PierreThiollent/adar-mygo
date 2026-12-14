// The same rules apply to traditional and AI search crawlers. Skip the POST-only collector.
import { SITE_URL } from '../lib/url';

export const GET = () => new Response(`User-agent: *\nAllow: /\nDisallow: ${new URL('metrics', SITE_URL).pathname}\n\nSitemap: ${SITE_URL}sitemap.xml\n`, {
  headers: { 'Content-Type': 'text/plain; charset=utf-8' },
});
