// The only referrer information allowed across the network is a fixed category.
// In particular, never send a search query, a repository path, or a private hostname.
const domains = new Map([
  ['google.com', 'google'], ['google.es', 'google'], ['google.fr', 'google'], ['google.co.uk', 'google'],
  ['bing.com', 'bing'], ['duckduckgo.com', 'duckduckgo'], ['github.com', 'github'],
  ['git.github.io', 'git-rev-news'], ['git-scm.com', 'git-scm'], ['appimage.github.io', 'appimage'],
  ['libhunt.com', 'libhunt'], ['practicalpicks.guide', 'practical-picks'], ['console.dev', 'console'],
  ['macsoftpark.net', 'macsoftpark'], ['linuxstans.com', 'linux-stans'], ['genbeta.com', 'genbeta'],
  ['blog.desdelinux.net', 'desdelinux'], ['openmac.dev', 'openmac'], ['alternativeto.net', 'alternativeto'],
  ['saashub.com', 'saashub'], ['openalternative.co', 'openalternative'], ['macupdate.com', 'macupdate'],
  ['ossalternatives.org', 'oss-alternatives'], ['devhunt.org', 'devhunt'], ['macnative.io', 'macnative'],
  ['producthunt.com', 'product-hunt'], ['peerlist.io', 'peerlist'], ['news.ycombinator.com', 'hacker-news'],
  ['reddit.com', 'reddit'], ['x.com', 'x'], ['t.co', 'x'], ['chatgpt.com', 'chatgpt'],
  ['claude.ai', 'claude'], ['perplexity.ai', 'perplexity'], ['gemini.google.com', 'gemini'],
  ['copilot.microsoft.com', 'copilot'],
]);

export const sources = new Set(['direct', 'internal', 'other', ...domains.values()]);
export const installers = new Map([
  ['dmg', 'macos'], ['zip', 'macos'], ['exe', 'windows'], ['appimage', 'linux'], ['deb', 'linux'],
]);

export function referrerSource(referrer, origin) {
  if (!referrer) return 'direct';
  if (referrer.origin === origin) return 'internal';
  return domains.get(referrer.hostname.replace(/^www\./, '')) ?? 'other';
}
