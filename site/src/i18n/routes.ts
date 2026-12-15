// Shared by the static site and the Pages Function, without a dependency on Astro.
export const LOCALES = ['en', 'es', 'eu'] as const;
export type Locale = (typeof LOCALES)[number];
export const PLATFORMS = ['linux', 'mac', 'win'] as const;
export type Platform = (typeof PLATFORMS)[number];
export const GUIDE_KEYS = ['freeGit', 'alternatives', 'githubDesktop', 'sourcetree', 'comparison', 'worktrees', 'recovery', ...PLATFORMS] as const;
export type GuideKey = (typeof GUIDE_KEYS)[number];
export type PageKey = 'home' | 'agents' | 'terminal' | 'roadmap' | 'design' | GuideKey;
export const ROUTES: Record<PageKey, Record<Locale, string>> = {
  home: { en: '', es: 'es', eu: 'eu' },
  agents: { en: 'agents', es: 'es/agentes', eu: 'eu/agenteak' },
  linux: { en: 'git-gui-for-linux', es: 'es/interfaz-git-para-linux', eu: 'eu/git-interfazea-linuxerako' },
  mac: { en: 'git-client-for-mac', es: 'es/cliente-git-para-mac', eu: 'eu/git-bezeroa-macerako' },
  win: { en: 'git-gui-for-windows', es: 'es/interfaz-git-para-windows', eu: 'eu/git-interfazea-windowserako' },
  alternatives: { en: 'git-client-alternatives', es: 'es/alternativas-clientes-git', eu: 'eu/git-bezeroen-alternatibak' },
  githubDesktop: { en: 'github-desktop-alternative', es: 'es/alternativa-a-github-desktop', eu: 'eu/github-desktopen-alternatiba' },
  sourcetree: { en: 'sourcetree-alternative', es: 'es/alternativa-a-sourcetree', eu: 'eu/sourcetreeren-alternatiba' },
  freeGit: { en: 'free-git-client', es: 'es/cliente-git-gratis', eu: 'eu/doako-git-bezeroa' },
  comparison: { en: 'gitkraken-alternative', es: 'es/alternativa-a-gitkraken', eu: 'eu/gitkrakenen-alternatiba' },
  worktrees: { en: 'git-worktrees', es: 'es/worktrees-de-git', eu: 'eu/git-worktreeak' },
  recovery: { en: 'recover-lost-commits', es: 'es/recuperar-commits-perdidos', eu: 'eu/berreskuratu-galdutako-commitak' },
  // Running Claude Code and Codex in Adar's terminal: the products' names stay, the word between them is each language's.
  terminal: { en: 'claude-code-and-codex', es: 'es/claude-code-y-codex', eu: 'eu/claude-code-eta-codex' },
  roadmap: { en: 'roadmap', es: 'es/hoja-de-ruta', eu: 'eu/bide-orria' },
  design: { en: 'design', es: 'es/diseno', eu: 'eu/diseinua' },
};
