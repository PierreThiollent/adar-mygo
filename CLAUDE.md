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
- Le code Electron est retiré depuis le 2026-12-22, avec le site : la **référence** se lit au commit `dd8fe36feb`
  (`git show dd8fe36feb:src/renderer/src/…`, `git grep … dd8fe36feb -- src`).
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
- [x] 1. Fenêtre, onglets, groupes, thème, barre d'outils, barre d'état, accueil, ouvrir un dépôt (confiance) : tokens
  générés de `theme.css`, polices Geist, icônes lucide 1.59, onglets et groupes (`groupactions.go` : menu, couleurs,
  déplacer, rouvrir depuis l'accueil, suggestion), accent personnalisable (`accent.go`), réglages
- [x] 2. Graphe des commits, détails d'un commit : graphe (ui.List + Draw), sélection au clavier et multi-sélection, pagination (`EndReached`), recherche (Cmd+F), menus contextuels du graphe et du panneau gauche (les actions des fonctionnalités suivantes le disent par un toast), masquer et isoler une ref, panneaux et colonnes redimensionnables (`ui.Split`, `Scrub`), panneau gauche, détails d'un commit, ligne WIP. Les panneaux du stash et de la WIP viennent avec les fonctionnalités 5 et 3
- [x] 3. Diff (texte, mots, images), staging partiel, composer un commit : diff au centre (`editor.DiffView` : unifié ou côte à côte, mots changés, fichier entier, espaces, contexte), diffs d'images (côte à côte, swipe, onion skin, différence), zone de staging (liste ou arbre ; un fichier, une sélection, un dossier ou tout ; le diff suit le fichier), staging par lignes (`shared.BuildPartialPatch`), composer (amend, Stage all & commit, Cmd+Entrée), menus des fichiers (Ignore…), identité (dialogue), WIP par défaut quand il y a des changements. Les actions des fonctionnalités suivantes (historique, blame, édition, stash) le disent par un toast ; le choix liste/arbre est gardé d'une session à l'autre (`windowmemory.go`)
- [x] 4. Branches, tags, remotes, fetch/pull/push, askpass, nettoyage des branches : backend (branches, tags, remotes, reset, fetch/pull/push avec lease protégé, identité, keepBranch), dialogue générique (`dialogs.go`), actions des menus, Pull/Push/fetch, auto-fetch, « fetched … ago » ; askpass (le binaire d'Adar lui-même avec `ADAR_ASKPASS=1`, serveur local à jeton, `gitNetwork` passe CANCELLED quand l'invite est refusée) et dialogue des identifiants (`credentials.go`) ; nettoyage des branches (`BranchCleanup`, `cleanupPlan`, dialogues « Clean up branches » et « Branches never cleaned up ») ; dialogue des remotes (`remotes.go`) ; progression des opérations réseau dans la barre d'état. Viennent plus tard : l'annulation du nettoyage (Undo, fonctionnalité 5), les fusions par squash vues par les pull requests et les branches protégées par le service (fonctionnalité 10)
- [x] 5. Merge, rebase (interactif), conflits, stash, undo/redo : backend (merge, rebase, cherry-pick, revert, continue/abort/skip, rebase interactif avec son todo écrit pour git, versions et résolution des conflits, stash, édition du message d'un commit en place) ; bandeau de l'opération en cours (`operations.go`), outil de conflits A/B/sortie ou choix d'un côté entier (`conflictview.go`), éditeur de rebase interactif (`rebaseview.go` : actions par menu, déplacer par ↑/↓ ou Alt+↑/↓ au lieu du glisser-déposer), dialogue du message d'un commit, message de merge prérempli, Undo/Redo (commits, stash, message, rebase, branches). Les lignes du rebase se déplacent aussi au glissé, et une branche se dépose sur une autre (`refdrop.go`). Le menu contextuel d'Undo mène au reflog (`undoMenu`, `toolbar.go`)
- [x] 6. Historique, blame, reflog, worktrees : historique d'un fichier (`historyview.go` : commits en suivant les
  renommages, diff du commit choisi), blame (`blameview.go` : groupes par commit, bande d'âge, code coloré par
  `ui/syntax`, largeur des commits au glissé), reflog (`reflogview.go` : commits perdus groupés avec leur chemin
  de retour et Undo, « Look deeper », chaque mouvement de HEAD ou d'une branche, note du panneau de droite),
  worktrees (`worktreeactions.go` : section du panneau gauche, dialogue « New worktree », ouvrir dans un onglet du
  même groupe, retirer avec Undo, verrouiller, oublier les disparus, finir après le merge). Les lignes
  longues du blame défilent sous la colonne des commits, qui reste en place (`Sticky`)
- [x] 7. Palette, console git, commandes, menus natifs, raccourcis : registre des commandes (`commands.go`, ceux de
  `commands.ts` dont la fonctionnalité existe), barre de menus native (`appmenu.go` : File, Edit, View, Repository,
  ses raccourcis), raccourcis de la fenêtre pour les autres, palette (`palette.go` : commandes, onglets, branches,
  dépôts récents, changements, conflits, commandes récentes gardées dans `palette.json`), console git
  (`gitconsole.go` : tiroir redimensionnable, historique masqué), panneaux gauche et droit masquables (⌘J, ⌘K),
  zoom par paliers, raccourcis dans les infobulles de la barre d'outils.
  À vérifier par l'utilisateur sur le Mac : la barre de menus (libellés, raccourcis, ⌘Z de Edit contre l'Undo git)
- [x] 8. Terminaux (plugin `terminal`), agents et activité, rappels : vues Graph / Both / Terminal (`terminalview.go`,
  `terminals.go` : vue du plugin reliée au PTY du backend par `termConn`), onglets et panneaux à glisser (en-tête avec
  programme, dossier, état et rappels de l'agent), recherche (`terminalfind.go`), réglages, thème et liens
  (`terminaloptions.go`, `terminalsettings.go`), notifications des agents et des terminaux (`notices.go`,
  `appevents.go`), accents d'une lettre tenue sur le Mac (`accents.go`).
  Le terminal d'un groupe est dans `groupview.go` : l'onglet actif est alors `group:<id>` (`activeRepo` rend "")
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
  envoyés tout de suite, conversation, commits ; panneau de la revue : verdict, résumé, relecteurs, checks)
  - [x] Historique complet des dépôts ouverts : depuis « Pull Requests » dans la palette, afficher toutes les pull requests GitHub et merge requests GitLab,
    avec un filtre d'état (Toutes, Ouvertes, Brouillons, Fusionnées, Fermées sans fusion) et une pagination
    pour retrouver les anciennes demandes, sans se limiter aux résultats récents de l'inbox.
  - [x] Panneau de détails GitLab : le lien « 1 more commit on GitLab » affichait « Not Ported » : `Backend.OpenExternal`
    n'était pas porté (tous les liens externes) ; porté avec la règle d'Electron (http, https, mailto seulement).
- [x] 11. Barre de menus, notifications, commande `adar`, associations de fichiers, mises à jour, WSL : dépôts dans WSL
  (`internal/git/wsl.go` et `wslrun.go` : `RunGit` lance le git de la distribution ; tout chemin passé à git va par
  `gitrun.PathArg`, tout chemin qu'il imprime par `gitrun.NativePath`), instance unique (`openrequests.go`), icône
  de la barre de menus (`tray.go`), identité de l'app (`mygo.json`), commande `adar` et Markdown par défaut
  (`clicommand.go`), mises à jour (`updates.go`), commits reçus (`internal/incoming`), PATH du shell de connexion

## Reste à faire
- WSL : à regarder sur un vrai Windows (ouvrir un dépôt, identifiants, terminal, fichiers déposés). Le backend est testé
  par le job `wsl` de la CI (`wsl_windows_test.go`, `ADAR_WSL_DISTRO`), et par un faux `wsl.exe` ailleurs.
- Signature Developer ID et notarisation macOS, certificat Windows (https://mygo.run/docs/github-actions).
- À regarder par l'utilisateur sur le Mac : barre de menus (⌘Z de Edit contre l'Undo git), notifications (elles demandent
  l'app construite, pas `make dev`), police du terminal, sélecteur de couleur.

## Fenêtre et événements
- Ce qu'un onglet montre doit encore exister : `settle.go` déplace les panneaux après chaque lecture du dépôt (plus rien
  à committer, commit remplacé, stash dépilé, diff d'un fichier commité). Une nouvelle vue y ajoute son cas.
- La revue (`reviewview.go`) sert aux pull requests et au travail d'un agent (`workreview.go`, numéro `ownWork`). Ce
  qu'elle garde sur ce Mac (commentaires, Viewed, versions relues) est dans `reviewmemory.go`.
- Un dépôt changé ailleurs arrive par `EventRepoChanged` (`appevents.go`), regroupé sur 250 ms : ne pas ajouter de
  relecture à la main après un événement extérieur.
- Ce qui se perdrait se demande dans `closing.go` (onglet, groupe, application) ; les brouillons y sont écrits d'abord.
- L'aspect de la fenêtre (colonnes, sections, panneaux, largeurs) est dans `windowmemory.go`, à côté des réglages.
- Un modèle sans appelant se supprime : `go run golang.org/x/tools/cmd/deadcode@latest .` et
  `staticcheck -checks U1000 ./...` ne doivent lister que le « Reste à faire ».

## Mises à jour et versions
- Signées deux fois, Ed25519 et **ML-DSA-65** (post-quantique) : `updates.publicKey` et `updates.publicKeys` de
  `mygo.json`. Une copie installée refuse une mise à jour à laquelle manque l'une des deux : ne jamais retirer une clé.
- Clés secrètes hors du dépôt : `~/Library/Application Support/mygo/adar-update-keys/` (à sauvegarder), et sur
  GitHub les secrets `MYGO_UPDATER_PRIVATE_KEY` et `MYGO_UPDATER_PRIVATE_KEY_ML_DSA_65`. `make app` les lit.
- Publier : `version` dans `mygo.json`, sa section dans `CHANGELOG.md`, puis le tag `v…` ; `release.yml` remplit un
  brouillon de release, que l'on publie à la main. Ne pas changer `identifier` : cela arrêterait les mises à jour.

## Écarts visuels connus (face à Electron)
À reprendre ; on raye ce qui est fait. Source : comparaisons de l'utilisateur et captures `ui.NewTester`.
- ~~Graphe : séparateurs verticaux entre les colonnes de l'en-tête~~ ; ~~trait de l'étiquette d'une branche à son
  nœud~~ ; ~~dates relatives dans la langue du système (« il y a 4 minutes »), dates absolues à la façon de
  `toLocaleString`~~ (`dateLocale` : langue préférée + formats régionaux, `i18n` de MyGo).
- ~~Barre d'outils : pas de chargement sur Pull, Push, Stash pendant l'opération~~ (spinner, libellé dans la barre
  d'état, état `busy` comme le store d'Electron) ; ~~pas de pastilles (en retard, en avance, nombre de stashes)~~.
- ~~Graphe : avec plus de voies que la colonne n'en tient, les voies débordaient sur les messages~~ (coupées, nœud
  choisi épinglé au bord, « +N » dans l'en-tête).
- ~~Diff : pas de marques des changements le long de la barre de défilement~~ (`diffmarks.go` : MyGo n'y marque pas un
  bloc seulement supprimé). ~~Barre du diff qui débordait dans une fenêtre étroite~~ (paliers dans `diffbar.go`) ;
  ~~noms longs sous les compteurs des listes de fichiers~~.
- Barre d'outils : ~~le menu « Pull options »~~, ~~les infobulles de Pull et Push~~ ; les raccourcis dans les
  infobulles (`withShortcut`)~~, ~~le bouton des revues~~.

## Commandes
Tout passe par `make` (seul, il affiche l'aide, lue dans les `##` du `Makefile`) :
```sh
make build    # go build ./...
make test     # CGO_ENABLED=0 go test ./...
make vet      # gofmt, go vet sur darwin, linux, windows, et go tool mygo vet
make dev      # go tool mygo dev (l'app avec rechargement)
make check    # build + vet + test, avant de cocher une fonctionnalité
make app      # l'app de production dans dist/, avec sa mise à jour signée
```