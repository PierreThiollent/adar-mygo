# Portage d'Adar vers MyGo (UI native)

Ce fork porte Adar d'Electron + React vers [MyGo](https://github.com/egoist/mygo) en **UI native** (package `ui`,
dessinée par MyGo sur le GPU, sans webview). Objectif : **les mêmes fonctionnalités et la même UI**, en un binaire Go.
`AGENTS.md` reste la référence de ce que fait Adar et de ses règles de sécurité, qui s'appliquent telles quelles au
code Go.

## Où et avec quoi
- Le code Go vit à la racine (module `github.com/PierreThiollent/adar-mygo`), Go 1.27+, MyGo épinglé
  (`v1.0.0-beta.14`). Guides MyGo pour agents : `go tool mygo skills` puis `go tool mygo skills get <nom>`.
- Le Go suit Effective Go : skill `effective-go` (`.claude/skills/effective-go`), à charger avant d'écrire ou de
  relire du Go, surtout en traduisant du TS.
- Le code Electron n'est plus sur cette branche (retiré le 2026-12-22, avec le site) : la **référence** se lit sur
  `main` (`git show main:src/renderer/src/…`, `git grep … main -- src`).
- Règles MyGo : pas de cgo, git via `os/exec` avec des tableaux d'arguments (jamais un shell), état en signaux,
  styles par attributs `style` avec les couleurs du thème. Le thème Basoa (`theme.css`), les polices Geist et les
  icônes lucide sont repris tels quels.

## Ce que MyGo fournit : à utiliser plutôt que porter
Chaque fonctionnalité s'appuie d'abord sur ce que MyGo a en natif ; on ne porte du TS que ce que MyGo n'a pas (le
métier git, l'hébergement, les règles de sécurité d'AGENTS.md). À relire avant chaque fonctionnalité
(`go doc` dans le module MyGo, `docs/` et les README des plugins).
- Mises à jour : plugin `updater` (fenêtre, vérification, téléchargement, relance ; `docs/updates.md`). Le
  `src/main/updater.ts` d'Electron (flux GitHub, digest, mot de passe administrateur) n'est pas porté.
- Terminaux : plugin `terminal` (Ghostty) ; `internal/terminal` garde le PTY et lit sa sortie (signaux des
  agents, replay), la vue reçoit la session comme `Options.Conn`.
- Éditeur de fichiers et diff : `ui/editor` (éditeur, `DiffView` côte à côte ou unifié, mots changés,
  annotations, côté nouveau éditable, `gitdiff.go`) et `ui/syntax` pour la coloration.
- Aperçu Markdown : `ui/markdown`. Listes longues, tableaux, arbres, onglets, scission, toasts, menus :
  `ui.List`/`virtual`, `ui.Table`, `ui.Tree`, `ui.Tabs`, `split`, `toast`, `menu`.
- Système : barre de menus (`NewTray`), notifications (`NewNotification`, `OnNotificationClick`), badge du
  Dock, surveillance de fichiers (`WatchFiles`), ouverture de dossiers et liens (`OnOpenFile`, `OnOpenURL`,
  instance unique, `document`), ouverture à la connexion, documents récents, préférences (plugin `preferences`),
  état des fenêtres. Les réglages restent dans le fichier JSON d'Adar (compatibilité avec la version Electron).

## Organisation du Go
Comme les apps MyGo d'egoist (kero, godiff, mygo-music) et MyGo lui-même :
- `go.mod` à la racine ; l'app (package `main`) en fichiers plats par sujet à la racine
  (`app.go`, `window.go`, `menu.go`, `theme.go`, `icons.go`, `sidebar.go`, `graph.go`, `palette.go`…), chaque
  fichier avec son `_test.go` à côté.
- Le métier dans `internal/<domaine>/`, des packages courts d'un mot : `git`, `diff`, `github`, `gitlab`,
  `bitbucket`, `azure`, `terminal`, `files`, `markdown`, `settings`…
- Le code par plateforme en suffixes (`_darwin.go`, `_unix.go`, `_windows.go`, `_other.go`), les autres binaires
  dans `cmd/<nom>/`, les générateurs dans `tools/<nom>/`, la config MyGo dans `mygo.json`.
- Pas de package `shared` : la séparation main/renderer d'Electron n'existe plus. `internal/shared` n'est qu'un
  miroir provisoire de `src/shared` pour porter les tests ; à chaque fonctionnalité portée, son code part dans son
  package définitif.

## Méthode
1. **Les tests d'abord.** Les ~134 fichiers vitest sont traduits en tests Go, mêmes cas et mêmes noms, package par
   package : `src/shared` → parseurs git → git read/write (dépôts temporaires) → system, files, markdown, terminal,
   hosting, updater → modèles purs du renderer (`lib/`, `components/*/model.ts`…) → rendus (`*.test.tsx`) avec
   `ui.NewTester`. Le code testé existe en squelette (signatures qui rendent des valeurs zéro, `// not ported`)
   pour que tout compile : les tests sont rouges au départ (pas de `panic`, qui arrêterait tout le package de tests).
   `internal/shared` reprend `src/shared` fichier par fichier, avec les noms JSON exacts du TS : les réglages
   écrits par la version Electron se relisent tels quels.
2. **Puis une fonctionnalité à la fois**, dans l'ordre ci-dessous. Une fonctionnalité est finie quand ses tests
   passent et que l'écran correspond à celui d'Electron (captures `scripts/e2e.sh` côte à côte).
3. On ne passe à la suivante qu'une fois la précédente finie ; on coche ici.

## Ordre des fonctionnalités
- [x] 0. Tests portés (squelettes + tests rouges, sans panique) : `src/shared` (16/16, `internal/shared`), parseurs git (`internal/git/parse*`), runner (`internal/git/runner*`), git read et write (`internal/backend`, qui sert `shared.API`) , et de `src/main` : system (settings, askpass, watcher, cli, admin, open requests), files, markdown, notices, menubar, activity, WSL ; `terminal/manager` ; `hosting/*` (`internal/hosting`) ; `updater` remplacé par le plugin `updater` de MyGo ; les modèles purs du renderer dans le package `main` à la racine (fichiers `<dossier><module>.go` ; menus en données `menuItem` de `menu.go`, que le dessin passe à `ui.Menu` ; dépendances injectées, faux dans les tests ; `repoTab` de `tab.go` grandit avec le store). Pas portés car fournis par MyGo : `api/client` (pas de pont web), `diff/wordDiff` et `diff/highlight` (`ui/editor`, `ui/syntax`), `editor/cm` (`ui/editor`), `markdown/parse` (`ui/markdown`) ; les cas de plein écran et de mise à jour restent en `t.Skip`. Se portent avec leur fonctionnalité, une fois l'état de l'app en signaux : les tests liés au store (`actions/git`, `actions/groups`, `commands`, `conflicts/resolveFlow`) et les `*.test.tsx` de rendu (sur `ui.NewTester`). À savoir : importer `ui/editor` demande `golang.org/x/image`, que le proxy Go refuse ici (403) ; à régler avant la fonctionnalité 3
- [ ] 1. Fenêtre, onglets, groupes, thème, barre d'outils, barre d'état, accueil, ouvrir un dépôt (confiance) — en cours : fait : runner git, réglages/récents/confiance, ouverture d'un dépôt (barrière de confiance), refs, checkout, clone et init, thème Basoa (tokens générés de `theme.css`), polices Geist, icônes lucide 1.59, écran d'accueil, onglets et groupes (menu, glisser-déposer, repli), barre d'outils (sélecteurs de dépôt et de branche ; actions désactivées jusqu'à leurs fonctionnalités), barre d'état, réglages (page Général : thème, zoom…), raccourcis d'onglets et zoom ; reste : vérifier les raccourcis contre `commands.ts`, l'état « fetch » réel (fonctionnalité 4), les autres pages des réglages avec leurs fonctionnalités, essayer l'app sur un vrai bureau (macOS : feux tricolores, glisser la fenêtre, zoom, menus) : le terminal de l'agent n'a ni l'enregistrement de l'écran ni l'accessibilité, c'est à l'utilisateur de le faire ; dans `ui.NewTester` (barre de titre simulée par `SetTitleBar`), la place des feux tricolores, le glissé par la barre d'onglets et la barre d'outils (`DragRegionAt`) et le zoom sont vérifiés
- [x] 2. Graphe des commits, détails d'un commit : graphe (ui.List + Draw), sélection au clavier et multi-sélection, pagination (`EndReached`), recherche (Cmd+F), menus contextuels du graphe et du panneau gauche (les actions des fonctionnalités suivantes le disent par un toast), masquer et isoler une ref, panneaux et colonnes redimensionnables (`ui.Split`, `Scrub`), panneau gauche, détails d'un commit, ligne WIP. Les panneaux du stash et de la WIP viennent avec les fonctionnalités 5 et 3 ; les largeurs de colonnes ne sont pas encore gardées d'une session à l'autre
- [x] 3. Diff (texte, mots, images), staging partiel, composer un commit : diff au centre (`editor.DiffView` : unifié ou côte à côte, mots changés, fichier entier, espaces, contexte), diffs d'images (côte à côte, swipe, onion skin, différence), zone de staging (liste ou arbre ; un fichier, une sélection, un dossier ou tout ; le diff suit le fichier), staging par lignes (`shared.BuildPartialPatch`), composer (amend, Stage all & commit, Cmd+Entrée), menus des fichiers (Ignore…), identité (dialogue), WIP par défaut quand il y a des changements. Les actions des fonctionnalités suivantes (historique, blame, édition, stash) le disent par un toast ; le choix liste/arbre n'est pas encore gardé d'une session à l'autre
- [x] 4. Branches, tags, remotes, fetch/pull/push, askpass, nettoyage des branches : backend (branches, tags, remotes, reset, fetch/pull/push avec lease protégé, identité, keepBranch), dialogue générique (`dialogs.go`), actions des menus, Pull/Push/fetch, auto-fetch, « fetched … ago » ; askpass (le binaire d'Adar lui-même avec `ADAR_ASKPASS=1`, serveur local à jeton, `gitNetwork` passe CANCELLED quand l'invite est refusée) et dialogue des identifiants (`credentials.go`) ; nettoyage des branches (`BranchCleanup`, `cleanupPlan`, dialogues « Clean up branches » et « Branches never cleaned up ») ; dialogue des remotes (`remotes.go`) ; progression des opérations réseau dans la barre d'état. Viennent plus tard : l'annulation du nettoyage (Undo, fonctionnalité 5), les fusions par squash vues par les pull requests et les branches protégées par le service (fonctionnalité 10)
- [x] 5. Merge, rebase (interactif), conflits, stash, undo/redo : backend (merge, rebase, cherry-pick, revert, continue/abort/skip, rebase interactif avec son todo écrit pour git, versions et résolution des conflits, stash, édition du message d'un commit en place) ; bandeau de l'opération en cours (`operations.go`), outil de conflits A/B/sortie ou choix d'un côté entier (`conflictview.go`), éditeur de rebase interactif (`rebaseview.go` : actions par menu, déplacer par ↑/↓ ou Alt+↑/↓ au lieu du glisser-déposer), dialogue du message d'un commit, message de merge prérempli, Undo/Redo (commits, stash, message, rebase, branches). Pas encore : le glisser-déposer des lignes du rebase et le menu d'Undo vers le reflog (fonctionnalité 6)
- [x] 6. Historique, blame, reflog, worktrees : historique d'un fichier (`historyview.go` : commits en suivant les
  renommages, diff du commit choisi), blame (`blameview.go` : groupes par commit, bande d'âge, code coloré par
  `ui/syntax`, largeur des commits au glissé), reflog (`reflogview.go` : commits perdus groupés avec leur chemin
  de retour et Undo, « Look deeper », chaque mouvement de HEAD ou d'une branche, note du panneau de droite),
  worktrees (`worktreeactions.go` : section du panneau gauche, dialogue « New worktree », ouvrir dans un onglet du
  même groupe, retirer avec Undo, verrouiller, oublier les disparus, finir après le merge). Pas encore : le menu
  d'Undo vers le reflog, le worktree d'une pull request et « Review its work » (fonctionnalités 8 et 10), les
  largeurs (liste de l'historique, commits du blame) gardées d'une session à l'autre, le défilement horizontal du
  blame (les lignes longues sont coupées)
- [x] 7. Palette, console git, commandes, menus natifs, raccourcis : registre des commandes (`commands.go`, ceux de
  `commands.ts` dont la fonctionnalité existe), barre de menus native (`appmenu.go` : File, Edit, View, Repository,
  ses raccourcis), raccourcis de la fenêtre pour les autres, palette (`palette.go` : commandes, onglets, branches,
  dépôts récents, changements, conflits, commandes récentes gardées dans `palette.json`), console git
  (`gitconsole.go` : tiroir redimensionnable, historique masqué), panneaux gauche et droit masquables (⌘J, ⌘K),
  zoom par paliers, raccourcis dans les infobulles de la barre d'outils. Viennent avec leur fonctionnalité : les
  fichiers dans la palette et Files (9), les commandes et le menu Terminal (8), « Open group » (groupes d'onglets).
  À vérifier par l'utilisateur sur le Mac : la barre de menus (libellés, raccourcis, ⌘Z de Edit contre l'Undo git)
- [ ] 8. Terminaux (plugin `terminal`), agents et activité, rappels — en cours : vues Graph / Both / Terminal
  (`terminalview.go`, `terminals.go` : vue du plugin reliée au PTY du backend par `termConn`, onglets, panneaux
  divisés, zoom, choix du shell ou d'un lanceur, ⌘E, ⌘T, ⌘D) ; renommer, déplacer et glisser les onglets, chercher dans un
  terminal (`terminalfind.go` : ⌘F quand le terminal est seul ou a le clavier, bouton, menu du panneau, palette) ;
  reste : glisser les panneaux, liens de fichiers, accents, notifications et activité des agents,
  rappels, page Terminal des réglages, vue de groupe ; à vérifier sur le Mac : la police du terminal
- [x] 9. Éditeur de fichiers, brouillons, aperçu Markdown : vue Files (`filesview.go` : arbre des fichiers
  trouvés par nom avec leurs changements, éditeur de MyGo, Save ⌘S, fichier suivi sur disque, barre d'état ;
  bouton Files de la barre d'outils, ⌘⇧E), documents ouverts (`editordocs.go`), lecteur Markdown
  (`markdownreader.go` : aperçu, plan, source, liens entre documents, images par le backend), fichier hors dépôt
  dans une feuille, Open File… et Open Markdown File…, ce qu'on donne à Adar (`opendocument.go`), brouillons
  (`editordrafts.go`), fichiers dans la palette, créer un fichier ou un dossier depuis l'arbre, dossiers ignorés
  lus à l'ouverture, recherche dans le fichier (⌘F, barre native de l'éditeur)

- [x] 10. Pull requests (GitHub, GitLab, Bitbucket Cloud/DC, Azure DevOps), revue, inbox :
  `internal/hosting` complet (Pi) et servi par le backend (jetons dans les Secrets de MyGo), état des pull requests
  (`pullstore.go` : connexions, lecture à l'affichage, après un fetch, toutes les 3 minutes), pastille d'une branche
  dans le graphe (`pullchip.go`), panneau d'une pull request (`pullpanel.go` : état, checks, revue, conflits,
  description, commits, merge selon la méthode puis nettoyage, check out, « Bring base in ») ; dialogue de connexion (`connect.go` : GitHub par gh, navigateur ou jeton ; GitLab, Bitbucket,
  Azure DevOps par jeton), section Pull requests du panneau gauche ; glab et git pour GitLab, page Intégrations des
  réglages (`integrations.go`), création (`createpull.go`, menus de la section et d'une pull request), pastille de
  la barre d'outils, création proposée après un push ; suivi et nouveautés (`pullnews.go` : point bleu
  des pastilles et du panneau gauche, cloche, « Mark as seen »), notifications système (un clic ouvre la pull
  request) ; inbox (`inboxview.go`, bouton Reviews), vue de revue (`reviewview.go` : fichiers avec Viewed,
  depuis la dernière revue, diff avec fils de commentaires et réponses, commentaires gardés pour la revue ou
  envoyés tout de suite, conversation, commits ; panneau de la revue : verdict, résumé, relecteurs, checks) ;
  viennent plus tard : worktree d'une pull request et revue du travail d'un agent (avec les fonctionnalités 6 et 8), portée « ce
  groupe » de l'inbox (avec les groupes d'onglets), raccourcis V/N/P de la revue, suggestions de code
  - [x] Historique complet des dépôts ouverts : depuis « Pull Requests » dans la palette, afficher toutes les pull requests GitHub et merge requests GitLab,
    avec un filtre d'état (Toutes, Ouvertes, Brouillons, Fusionnées, Fermées sans fusion) et une pagination
    pour retrouver les anciennes demandes, sans se limiter aux résultats récents de l'inbox.
  - [x] Panneau de détails GitLab : le lien « 1 more commit on GitLab » affichait « Not Ported » : `Backend.OpenExternal`
    n'était pas porté (tous les liens externes) ; porté avec la règle d'Electron (http, https, mailto seulement).
- [ ] 11. Barre de menus, notifications, commande `adar`, associations de fichiers, mises à jour, WSL — en cours :
  instance unique et ce qu'on donne à Adar (`openrequests.go`), icône de la barre de menus (`tray.go`), identité de
  l'app (`mygo.json` : Adar, `com.pierrethiollent.adar`), associations de fichiers, commande `adar` et Markdown par
  défaut (`clicommand.go`, `internal/backend/cli.go`), mises à jour (`updates.go`, plugin `updater` de MyGo). Reste :
  WSL, notifications des agents et des commits reçus

## Mises à jour et versions
- Signées deux fois, Ed25519 et **ML-DSA-65** (post-quantique) : `updates.publicKey` et `updates.publicKeys` de
  `mygo.json`. Une copie installée refuse une mise à jour à laquelle manque l'une des deux : ne jamais retirer une clé.
- Clés secrètes hors du dépôt : `~/Library/Application Support/mygo/adar-update-keys/` (à sauvegarder), et sur
  GitHub les secrets `MYGO_UPDATER_PRIVATE_KEY` et `MYGO_UPDATER_PRIVATE_KEY_ML_DSA_65`. `make app` les lit.
- Publier : `version` dans `mygo.json`, sa section dans `CHANGELOG.md`, puis le tag `v…` ; `release.yml` remplit un
  brouillon de release, que l'on publie à la main. Ne pas changer `identifier` : cela arrêterait les mises à jour.

## Review

Périmètre : deux sessions sur `mygo-port`, sans commit ni push pour les modifications ci-dessous. Le diff
à relire comprend les modifications suivies (`git diff HEAD`) **et** les nouveaux fichiers affichés par
`git status --short`. La comparaison avec `origin/mygo-port` inclut en plus les trois commits déjà présents
sur `pi-worker`, repris en fast-forward : `c754306` (réglages Graph, Diff et Git), `a69be1e` (ouvrir dans
l’éditeur ou le terminal externe) et `3432efc` (capture du pointeur dans l’éditeur et remplacement du panneau Git
dans Files).

### Changements locaux, point par point

1. **Onglets du terminal.** Menu contextuel pour renommer et déplacer à gauche/droite, et glisser-déposer via
   MyGo avec repère de dépôt avant/après. Le terminal actif ne change pas quand on réordonne les onglets.
   Un nom vide rétablit le nom automatique ; la limite de 40 caractères ne coupe pas de caractère Unicode.
   Fichiers : `terminallayout.go`, `terminalview.go` et leurs tests.
2. **Connexion GitHub/GitLab sur macOS.** L’app lancée depuis le Finder ajoute les répertoires Homebrew et
   locaux usuels au PATH en gardant la priorité du PATH existant, pour retrouver `gh` et `glab`.
   Fichiers : `main.go`, `internal/system/shellenv.go` et son test.
3. **Limites GitLab.** Réutilisation pendant cinq minutes, par hôte et en mémoire seulement, du résultat
   positif de la lecture du jeton `glab`. Invalidation lors d’une reconnexion ou d’un HTTP 401. Après un
   HTTP 429, les nouvelles requêtes pour le serveur attendent le délai indiqué par `Retry-After` ou
   `RateLimit-Reset`. Tests de cache et de délai dans `internal/hosting`.
4. **Navigation entre revue et Files.** La barre Git est masquée pendant une revue ou l’inbox, sans modifier
   la préférence enregistrée. Files passe temporairement devant la revue ; en le fermant on retrouve
   la même revue et le même fichier. Ouvrir une nouvelle revue depuis Files referme l’éditeur.
   Fichiers : `window.go`, `toolbar.go`, `reviewview.go`, `inboxview.go`, `filesinteraction_test.go`.
5. **Historique des PR/MR.** Dans la vue ouverte par la palette → « Pull Requests », l’inbox reste le défaut.
   Les filtres Tous les états, Ouvertes, Brouillons, Fusionnées et Fermées sans fusion chargent l’historique
   GitHub/GitLab des dépôts ouverts par pages, sur demande. Les différents worktrees d’un même dépôt hébergé
   ne sont pas répétés. Le chargement de l’historique ne change ni les notifications ni la liste des PR
   actives de la barre latérale. Une ancienne demande peut s’ouvrir à droite ; une revue déjà ouverte dans
   le dépôt cible ne masque plus la demande sélectionnée. Fichiers : `inboxview.go`, `pullhistoryview.go`,
   `pullstore.go`, `pullpanel.go`, `reviewview.go`, `internal/hosting/pullhistory.go`, `internal/shared/hosting.go`
   et les tests associés.
6. **Sélection d’une PR/MR dans le graphe.** L’ancien surlignage du commit est effacé, et le WIP ne garde pas
   sa teinte trompeuse pendant la sélection. Le graphe rejoint et surligne le commit qui porte réellement
   le badge, y compris pour un brouillon ; le panneau de droite garde la PR/MR sélectionnée. Sans badge
   dans le graphe chargé, aucun autre commit n’est surligné. Fichiers : `graph.go`, `pullhistoryview_test.go`.
7. **Retour à la ligne.** « Settings → Diff → Wrap lines », désactivé par défaut et conservé dans les réglages.
   S’applique aux diffs unifiés et côte à côte, aux revues et à l’éditeur Files via MyGo, sans modifier le
   texte ni les numéros de ligne. Les tests vérifient l’alignement des colonnes et la conservation des
   modifications non enregistrées. Fichiers : `settings.go`, `internal/shared/types.go`, `diffview.go`,
   `reviewview.go`, `filesview.go` et leurs tests.
8. **Création dans Files.** « New File… » et « New Folder… » via le bouton + ou le clic droit dans l’arbre.
   Le nom se saisit dans l’arbre ; les chemins invalides et les collisions sont refusés. Un dossier
   vide est affiché et un fichier neuf s’ouvre dans l’éditeur. Fichiers : `filesview.go`, `filescreate_test.go`.
9. **Dossiers ignorés dans Files.** Chaque dossier se charge à l’ouverture via `ListFolder`, sans explorer
   son contenu récursivement. Les sous-dossiers se chargent à leur tour. En revenant dans Files, les
   parents d’un fichier ignoré déjà sélectionné s’ouvrent de nouveau. Fichiers : `filesview.go`, `fileslazy_test.go`.
10. **Remise au vert des vérifications.** Correction de sept diagnostics MyGo dans `createpull.go`,
    `filesview.go`, `reflogview.go` et `worktreeactions.go` : valeurs initiales données aux signaux à leur
    création, dates du reflog liées au signal d’horloge. Dans `internal/system/cli.go`, rendre le script
    `adar` exécutable avant de le lier et retrouver le diagnostic d’Electron quand une autre commande
    du même nom existe, sans la remplacer sans confirmation.

11. **Badges adaptatifs dans « Branch / tag ».** La colonne montre les badges qui tiennent selon la largeur
    de leurs libellés, en tenant compte du badge PR/MR. Le `+N` ne compte que les références masquées :
    leurs noms sont visibles au survol et s’ouvrent au clic. Test aux trois largeurs (`+2`, `+1`, tous visibles).
    Fichiers : `graph.go`, `graphrefs.go`, `graphrefs_test.go`, `pullchip.go`. Après avoir vérifié que
    `pi-worker` et `mygo-port` pointaient tous deux sur `3432efc`, suppression de `pi-worker` en local ;
    la suppression distante a ensuite été faite et confirmée par Pierre. Les trois commits restent sur `mygo-port`.
12. **Recherche dans le fichier ouvert.** Dans Files, `⌘F` et le bouton de recherche ouvrent la barre native
    de l’éditeur MyGo (compteur, précédent/suivant, préremplissage depuis la sélection ou le mot sous le
    curseur). Échap ferme d’abord la recherche. Hors de Files, `⌘F` garde la recherche du graphe, qui
    reste également accessible via « Find Commit… ». Fichiers : `filesview.go`, `commands.go`, `appmenu.go`,
    `filesfind_test.go`.

13. **Accent personnalisable.** Dans Settings → General → Appearance, trois teintes et le sélecteur
    natif MyGo. Le sélecteur ne modifie que son aperçu ; « Apply accent » applique et enregistre la couleur
    en hexadécimal dans les réglages, et « Reset accent » rétablit Basoa. Le choix colore surtout les sélections,
    le focus et les liens ; les actions ordinaires restent sobres, les repères de branches gardent des couleurs
    distinctes et « Merge » reste vert. Les badges de PR ouvertes sont neutres. Les couleurs de statut sont
    indépendantes du choix. Le thème s’actualise sans recalculer la disposition des commits. Fichiers :
    `accent.go`, `theme.go`, `themetokens.go`, `settings.go`, `graph.go`, `sidebar.go`, `pullchip.go`,
    `pullpanel.go`, `inboxview.go`, `window.go` et les réglages partagés.

14. **Avatars des auteurs dans le graphe.** Gravatar (SHA-256, `d=404`) puis l'avatar du compte lié au commit
    sur le service (GraphQL GitLab `commit(ref:)` en premier, `/avatar?email=` en repli), selon les réglages
    Gravatar et « Provider avatars ». Côté app, les lignes montées sont regroupées par lots de 40 par dépôt,
    en cache mémoire borné (512), images décodées et bornées (≤ 256 Ko, ≤ 1024 px, PNG/JPEG/GIF/WebP), nouvel
    essai après 10 minutes. Fichiers : `commitavatar.go`, `internal/hosting/commitavatars.go`, `avatars.go`
    et leurs tests ; `golang.org/x/image` devient une dépendance directe (WebP).
    Sur GitHub, le port privilégie un commit déjà accessible depuis une branche suivie du bon remote.
    Un échec est mémorisé par dépôt, adresse et commit, pas pour toute l'adresse : un commit local
    inconnu de GitHub ne masque plus la photo d'un commit publié du même auteur (cas Pack).

### Vérifications et suite

- `make check` complet vert après les corrections MyGo et CLI : build, formatage, Go vet pour macOS/Linux/Windows,
  MyGo vet et tous les paquets de tests. Après le dernier ajout (dossiers ignorés), les tests ciblés de
  Files/backend passent. Les tests ciblés des badges, de `⌘F` et de l’accent (persistance, contraste clair/sombre
  et application différée), ainsi que MyGo vet, passent également ; la suite complète n’a pas été relancée
  à ce stade.
- Validation manuelle : GitHub et GitLab chargent en dev ; GitLab fonctionne aussi dans le build installé
  depuis Applications. La connexion GitHub y semblait bonne, mais aucune PR ouverte n’a été testée dans ce
  build. Le surlignage du badge et la création dans Files ont été essayés dans la version dev. Pierre a
  également validé l’affichage combiné branche + MR et le comportement de la recherche dans un fichier.
- Mesure sans cache, par paquet : app 31,7 s ; backend 56,4 s. Les scénarios Git d’intégration dominent ;
  ces deux durées ne s’additionnent pas pour donner le temps écoulé.
- À revoir : le diff complet avec le skill **Effective Go** avant tout commit ; le lien « 1 more commit on GitLab »
  (toast « Not Ported ») reste au backlog. La recherche dans le terminal n’est pas incluse dans ce diff.
- Parité revue GitLab : Electron et MyGo désactivent « Approve » et « Request changes » quand le compte
  connecté est l’auteur de la MR ; le statut brouillon n’est pas la raison du blocage. Aucun changement de code.

## Écarts visuels connus (face à Electron)
À reprendre ; on raye ce qui est fait. Source : comparaisons de l'utilisateur et captures `ui.NewTester`.
- ~~Graphe : séparateurs verticaux entre les colonnes de l'en-tête~~ ; ~~trait de l'étiquette d'une branche à son
  nœud~~ ; ~~dates relatives dans la langue du système (« il y a 4 minutes »), dates absolues à la façon de
  `toLocaleString`~~ (`dateLocale` : langue préférée + formats régionaux, `i18n` de MyGo).
- ~~Barre d'outils : pas de chargement sur Pull, Push, Stash pendant l'opération~~ (spinner, libellé dans la barre
  d'état, état `busy` comme le store d'Electron) ; ~~pas de pastilles (en retard, en avance, nombre de stashes)~~.
- ~~Graphe : avec plus de voies que la colonne n'en tient, les voies débordaient sur les messages~~ (coupées, nœud
  choisi épinglé au bord, « +N » dans l'en-tête).
- Barre d'outils : ~~le menu « Pull options »~~, ~~les infobulles de Pull et Push~~ ; les raccourcis dans les
  infobulles (`withShortcut`)~~, ~~le bouton des revues~~.

## Commandes
Tout passe par `make` :
```sh
make build    # go build ./...
make test     # CGO_ENABLED=0 go test ./...
make vet      # gofmt, go vet sur darwin, linux, windows, et go tool mygo vet
make dev      # go tool mygo dev (l'app avec rechargement)
make check    # build + vet + test, avant de cocher une fonctionnalité
make app      # l'app de production dans dist/, avec sa mise à jour signée
```