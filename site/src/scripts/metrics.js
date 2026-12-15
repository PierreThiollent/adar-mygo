import { pageUrl, ROUTES } from '../i18n/config';
import { url } from '../lib/url';
import { installers, referrerSource, sources } from '../lib/metrics.js';

// Only the public site records metrics. No browser storage, per-visitor key or third-party script.
function start() {
  const { lang, dataset: { page } } = document.documentElement;
  if (!page || location.origin !== 'https://adargit.com' || navigator.doNotTrack === '1' ||
      navigator.globalPrivacyControl || navigator.webdriver) return;

  const home = pageUrl('home', lang, 'download');
  const current = new URL(location.href);
  const ref = document.referrer ? new URL(document.referrer) : null;
  const source = referrerSource(ref, current.origin);
  const from = source === 'internal' && current.pathname + current.hash === home
    ? Object.keys(ROUTES).find((key) => pageUrl(key, lang) === ref.pathname)
    : undefined;

  // A directory can link to a guide rather than the homepage. Carry just its category
  // on the hop to the download section, then restore the clean URL immediately.
  const via = current.searchParams.get('via');
  const installerSource = from && sources.has(via) ? via : source;
  if (from && via) {
    current.searchParams.delete('via');
    history.replaceState(history.state, '', current);
  }
  function count(event, at = page, origin = source, file = '-') {
    fetch(url('metrics'), {
      method: 'POST', credentials: 'omit', keepalive: true, referrerPolicy: 'origin',
      headers: { 'X-Adar-Metric': [event, at, lang, origin, file].join(',') },
    }).catch(() => {}); // Navigation and downloads work even if metrics are blocked.
  }

  count('view');

  // A scroll threshold describes the viewport, not proof someone read the text.
  const guide = document.querySelector('.guide-lab');
  if (guide) {
    const start = document.querySelector('main h1');
    const end = document.querySelector('.learn-cta, .ag-cta');
    if (start && end) {
      function progress() {
        const top = start.getBoundingClientRect().top;
        const height = end.getBoundingClientRect().top - top;
        if (height <= 0 || innerHeight - top < height * .75) return;
        window.removeEventListener('scroll', progress);
        count('scroll75');
      }
      window.addEventListener('scroll', progress, { passive: true });
    }
    function interact(e) {
      if (!e.isTrusted || !e.target.closest('.guide-demo, .guide-auth, .learn-practice')) return;
      if (e.type === 'click' && !e.target.closest('button, summary, input[type=checkbox], input[type=radio]')) return;
      guide.removeEventListener('click', interact);
      guide.removeEventListener('input', interact);
      count('demo');
    }
    guide.addEventListener('click', interact);
    guide.addEventListener('input', interact);
    document.addEventListener('guide:copy', () => count('command_copy'));
    document.addEventListener('guide:complete', () => count('exercise'), { once: true });
  }
  function follow(e) {
    if (!e.isTrusted || e.defaultPrevented || (e.type === 'auxclick' && e.button !== 1)) return;
    const link = e.target.closest?.('a[href]');
    if (!link) return;
    const file = link.dataset.installer;
    if (installers.has(file)) {
      count('download', from || page, installerSource, file);
    } else if (link.origin === current.origin && link.pathname + link.hash === home) {
      count('cta');
      if (page !== 'home' && source !== 'internal') {
        const original = link.getAttribute('href');
        const target = new URL(link.href);
        target.searchParams.set('via', source);
        link.search = target.search;
        setTimeout(() => link.setAttribute('href', original), 0);
      }
    }
  }
  document.addEventListener('click', follow);
  document.addEventListener('auxclick', follow);
}

if (document.prerendering) document.addEventListener('prerenderingchange', start, { once: true });
else start();
