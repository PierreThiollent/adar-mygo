// Shared by the static site and the Pages Function, without a dependency on Astro.
export const LOCALES = ['en', 'es', 'eu'] as const;
export type Locale = (typeof LOCALES)[number];
export const GUIDE_KEYS = ['freeGit', 'githubDesktop', 'sourcetree', 'comparison', 'worktrees', 'recovery'] as const;
export type GuideKey = (typeof GUIDE_KEYS)[number];
export type PageKey = 'home' | 'agents' | 'terminal' | 'roadmap' | 'design' | GuideKey;
export const ROUTES: Record<PageKey, Record<Locale, string>> = {
  home: { en: '', es: 'es', eu: 'eu' },
  agents: { en: 'agents', es: 'es/agentes', eu: 'eu/agenteak' },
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
