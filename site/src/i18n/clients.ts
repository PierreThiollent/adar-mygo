import type { Locale } from './config';
import type { Comparison, Guide } from './guides';

type Sources = Comparison['table']['sources'];
const desktopDocs = 'https://docs.github.com/en/desktop/';
function desktopSources(systems: string, local: string, partial: string, history: string): Sources {
  return [
    [systems, desktopDocs + 'overview/supported-operating-systems-for-github-desktop'],
    [local, desktopDocs + 'adding-and-cloning-repositories/adding-a-repository-from-your-local-computer-to-github-desktop'],
    [partial, desktopDocs + 'making-changes-in-a-branch/committing-and-reviewing-changes-to-your-project-in-github-desktop#creating-a-partial-commit'],
    [history, desktopDocs + 'making-changes-in-a-branch/viewing-the-branch-history-in-github-desktop'],
  ];
}

export const githubDesktop: Record<Locale, Comparison> = {
  en: {
    title: 'GitHub Desktop alternative for Linux, Mac and Windows | Adar',
    description: 'Open your GitHub Desktop clone in Adar. Compare history views and partial commits, then see how to review a pull request a second time.',
    heading: 'An alternative to <span class="serif">GitHub Desktop.</span>',
    intro: 'When a teammate pushes two more commits after your review, where do you pick up? Adar lets you read just those changes. Open the same repository on Linux, macOS or Windows and keep your local branches.',
    jump: 'Compare the apps',
    alt: 'Adar showing two new commits on pull request #42, with a reply beside the changed line and the review panel on the right.',
    caption: 'The first review covered the original changes. Select Since your review to see the two commits that followed.',
    table: {
      product: 'GitHub Desktop', title: 'From history to <span class="serif">a single line.</span>', feature: 'Task',
      rows: [
        ['Choose a build', 'Linux and Windows on x64, macOS on Apple silicon.', 'Official builds for macOS and Windows.'],
        ['Open an existing clone', 'Choose Open Repository and select the folder.', 'Choose Add Local Repository and select the folder.'],
        ['Trace a change', 'Follow the branch through the commit graph and open a diff.', 'Pick a commit on the History tab to see the changed files.'],
        ['Commit part of a file', 'Select the changed lines and choose Stage Lines.', 'Click lines to exclude them. The lines still highlighted in blue go into the commit.'],
      ],
      checked: 'Checked against GitHub Docs on 14 December 2026.',
      sources: desktopSources('Platforms', 'Local repositories', 'Partial commits', 'History'),
    },
    stepsTitle: 'Review the <span class="serif">next push.</span>',
    steps: [
      ['Start with your clone', 'In Adar, choose <i>File → Open Repository…</i> and select the project folder. Check the current branch and any uncommitted changes.', 'Open Repository…'],
      ['Connect the review', 'Enable GitHub pull requests for the repository. Open a pull request, select a file and leave a comment on a changed line. Submit the review when it is ready.', 'Pull Requests'],
      ['Return after a push', 'Reopen the pull request and choose <i>Since your review</i>. Read the new diff beside the replies. Switch to all changes if you need the earlier context.', 'Since your review'],
    ],
    related: ['agents', 'See how Adar handles a second review'],
    questions: [
      ['What is a GitHub Desktop alternative for Linux?', 'Adar runs on Linux x86-64 as an AppImage or DEB. It can open a GitHub clone, stage selected lines and show just the commits added since your last pull request review.'],
      ['Can I keep using GitHub Desktop?', 'Yes. Both clients read the same clone. Finish a merge or rebase in the client where you started it before changing branches in the other.'],
      ['Will Adar use my GitHub Desktop sign-in?', 'Adar uses the credentials available to your system Git. If a fetch in the terminal asks you to sign in, set up access there first. Connecting pull requests is a separate step.'],
      ['Does this work with a GitLab project?', 'Yes. Open the clone with the same command. Enable the GitLab integration to review merge requests. Adar also supports Bitbucket and Azure DevOps.'],
    ],
    cta: 'Pick up where <span class="serif">you left off.</span>',
  },
  es: {
    title: 'Alternativa a GitHub Desktop para Linux, Mac y Windows | Adar',
    description: 'Abre tu clon de GitHub Desktop en Adar. Compara el historial y los commits parciales y aprende a revisar solo los cambios posteriores a tu última revisión.',
    heading: 'Una alternativa a <span class="serif">GitHub Desktop.</span>',
    intro: 'Ya has revisado un pull request y tu compañero sube dos commits más. ¿Por dónde sigues? Con Adar puedes leer solo esos cambios. Abre el mismo repositorio en Linux, macOS o Windows y conserva tus ramas locales.',
    jump: 'Comparar aplicaciones',
    alt: 'Adar muestra dos commits nuevos en el pull request 42, una respuesta junto a la línea modificada y el panel de revisión a la derecha.',
    caption: 'La primera revisión ya cubría los cambios originales. Elige Since your review para ver los dos commits posteriores.',
    table: {
      product: 'GitHub Desktop', title: 'Del historial a <span class="serif">una sola línea.</span>', feature: 'Tarea',
      rows: [
        ['Elegir versión', 'Linux y Windows en x64, macOS en Apple silicon.', 'Versiones oficiales para macOS y Windows.'],
        ['Abrir un clon existente', 'Elige Open Repository y selecciona la carpeta.', 'Elige Add Local Repository y selecciona la carpeta.'],
        ['Seguir un cambio', 'Sigue la rama en el grafo de commits y abre las diferencias.', 'Selecciona un commit en History para ver los archivos modificados.'],
        ['Incluir parte de un archivo', 'Selecciona las líneas modificadas y pulsa Stage Lines.', 'Haz clic en las líneas que quieras excluir. Las que sigan en azul entrarán en el commit.'],
      ],
      checked: 'Datos contrastados con la documentación de GitHub el 14 de diciembre de 2026.',
      sources: desktopSources('Plataformas', 'Repositorios locales', 'Commits parciales', 'Historial'),
    },
    stepsTitle: 'Revisa la <span class="serif">siguiente entrega.</span>',
    steps: [
      ['Abre tu clon', 'En Adar, elige <i>File → Open Repository…</i> y selecciona la carpeta del proyecto. Comprueba la rama actual y los cambios pendientes.', 'Open Repository…'],
      ['Conecta GitHub', 'Activa los pull requests de GitHub en el repositorio. Abre uno, elige un archivo y deja un comentario en una línea modificada. Envía la revisión cuando termines.', 'Pull Requests'],
      ['Vuelve tras el push', 'Abre de nuevo el pull request y elige <i>Since your review</i>. Lee los cambios junto a las respuestas. Puedes volver a la vista completa para recuperar el contexto.', 'Since your review'],
    ],
    related: ['agents', 'Cómo hacer una segunda revisión con Adar'],
    questions: [
      ['¿Qué alternativa a GitHub Desktop puedo usar en Linux?', 'Adar está disponible para Linux x86-64 en AppImage y DEB. Puedes abrir un clon de GitHub, preparar líneas sueltas y ver solo los commits añadidos desde tu última revisión de una pull request.'],
      ['¿Puedo seguir usando GitHub Desktop?', 'Sí. Ambos clientes leen el mismo clon. Termina cualquier merge o rebase en la aplicación donde lo empezaste antes de cambiar de rama desde la otra.'],
      ['¿Se conserva mi sesión de GitHub Desktop?', 'Adar utiliza las credenciales de Git del sistema. Si al hacer fetch en la terminal Git te pide que te identifiques, configura primero ese acceso. Los pull requests se conectan por separado.'],
      ['¿Y si el proyecto está en GitLab?', 'Abre la carpeta del mismo modo y activa la integración de GitLab para revisar merge requests. Adar también admite Bitbucket y Azure DevOps.'],
    ],
    cta: 'Retoma la revisión <span class="serif">donde la dejaste.</span>',
  },
  eu: {
    title: 'GitHub Desktopen alternatiba Linux, Mac eta Windowserako | Adar',
    description: 'Ireki Adarren GitHub Desktopekin erabiltzen duzun klona. Alderatu historia eta commit partzialak, eta ikusi azken berrikuspenetik zer aldatu den.',
    heading: 'GitHub Desktopen <span class="serif">alternatiba.</span>',
    intro: 'Pull request bat berrikusi ondoren, lankide batek beste bi commit igo ditu. Nondik jarraitu? Adarren bi commit horien aldaketak bakarrik irakur ditzakezu. Ireki biltegi bera Linuxen, macOSen edo Windowsen, tokiko adarrak gordeta.',
    jump: 'Alderatu aplikazioak',
    alt: 'Adarrek 42. pull requesteko bi commit berri erakusten ditu, erantzun bat aldatutako lerroaren ondoan eta berrikuspenaren panela eskuinean.',
    caption: 'Hasierako aldaketak lehen aldian berrikusi dituzu. Aukeratu Since your review ondorengo bi commitak ikusteko.',
    table: {
      product: 'GitHub Desktop', title: 'Historiatik <span class="serif">lerro bakarrera.</span>', feature: 'Zeregina',
      rows: [
        ['Bertsioa aukeratu', 'Linux eta Windows x64rako, macOS Apple siliconerako.', 'macOS eta Windows bertsio ofizialak.'],
        ['Klona ireki', 'Aukeratu Open Repository eta hautatu karpeta.', 'Aukeratu Add Local Repository eta hautatu karpeta.'],
        ['Aldaketa bati jarraitu', 'Jarraitu adarrari commiten grafoan eta ireki aldaketen ikuspegia.', 'Aukeratu commit bat History fitxan aldatutako fitxategiak ikusteko.'],
        ['Fitxategiaren zati bat sartu', 'Hautatu aldatutako lerroak eta sakatu Stage Lines.', 'Egin klik kanpoan utzi nahi dituzun lerroetan. Urdinez geratzen direnak sartuko dira commitean.'],
      ],
      checked: 'GitHuben dokumentazioarekin egiaztatua 2026ko abenduaren 14an.',
      sources: desktopSources('Plataformak', 'Tokiko biltegiak', 'Commit partzialak', 'Historia'),
    },
    stepsTitle: 'Berrikusi <span class="serif">hurrengo aldaketak.</span>',
    steps: [
      ['Ireki klona', 'Adarren, aukeratu <i>File → Open Repository…</i> eta hautatu proiektuaren karpeta. Egiaztatu uneko adarra eta gordetzeko dituzun aldaketak.', 'Open Repository…'],
      ['Konektatu GitHub', 'Gaitu GitHubeko pull requestak biltegian. Ireki bat, aukeratu fitxategi bat eta idatzi iruzkina aldatutako lerro batean. Amaitzean, bidali berrikuspena.', 'Pull Requests'],
      ['Itzuli hurrengo pusharen ondoren', 'Ireki berriro pull requesta eta aukeratu <i>Since your review</i>. Irakurri aldaketak erantzunen ondoan. Testuingurua behar baduzu, itzuli aldaketa guztien ikuspegira.', 'Since your review'],
    ],
    related: ['agents', 'Nola egin bigarren berrikuspena Adarren'],
    questions: [
      ['Zer erabil dezaket Linuxen GitHub Desktop ordezkatzeko?', 'Adarrek AppImage eta DEB paketeak ditu x86-64 Linuxerako. GitHubeko klon bat ireki, lerroak banaka prestatu eta pull request baten azken berrikuspenetik gehitutako commitak bakarrik ikus ditzakezu.'],
      ['GitHub Desktop erabiltzen jarrai dezaket?', 'Bai. Bi aplikazioek klon bera irakurtzen dute. Amaitu mergea edo rebasea hasi zenuen aplikazioan bestean adarrez aldatu aurretik.'],
      ['GitHub Desktopeko saioa erabiliko du Adarrek?', 'Adarrek sistemako Giten kredentzialak erabiltzen ditu. Terminalean fetch egitean Gitek saioa hasteko eskatzen badizu, konfiguratu sarbidea bertan. Pull requestetarako konexioa aparte egiten da.'],
      ['Eta proiektua GitLaben badago?', 'Ireki karpeta berdin eta gaitu GitLab integrazioa merge requestak berrikusteko. Adarrek Bitbucket eta Azure DevOps ere onartzen ditu.'],
    ],
    cta: 'Jarraitu berrikuspena <span class="serif">utzi zenuen lekutik.</span>',
  },
};

function sourcetreeSources(features: string, git: string, local: string): Sources {
  return [
    [features, 'https://www.sourcetreeapp.com/'],
    [git, 'https://support.atlassian.com/sourcetree/kb/using-embedded-git-or-system-git-in-sourcetree/'],
    [local, 'https://support.atlassian.com/sourcetree/kb/add-an-existing-repository-into-sourcetree/'],
  ];
}

export const sourcetree: Record<Locale, Comparison> = {
  en: {
    title: 'Free Sourcetree alternative with Git worktrees | Adar',
    description: 'Try a Sourcetree alternative on Linux, Windows or macOS. Check your system Git, open an existing clone and fix a bug in a second worktree.',
    heading: 'A Sourcetree alternative <span class="serif">for Linux, too.</span>',
    intro: 'You are halfway through a feature when a checkout bug comes in. Open the repository you use in Sourcetree and give the fix its own folder. Adar keeps both branches open in separate tabs.',
    jump: 'Compare Git clients',
    alt: 'Adar creating a worktree in the checkout-fix folder for a new fix/checkout branch based on main.',
    caption: 'The new tab starts on fix/checkout. Your unfinished feature stays in its original folder.',
    table: {
      product: 'Sourcetree', title: 'Which Git <span class="serif">runs the commands?</span>', feature: 'Setup',
      rows: [
        ['Desktop builds', 'Free on Linux, Windows and macOS.', 'Free on Windows and macOS.'],
        ['Git executable', 'Uses the Git installed on your system, version 2.26 or later.', 'Choose between the bundled Git and your system Git.'],
        ['Existing repository', 'Open its local folder. Each worktree can have its own tab.', 'Add the existing repository from its local path.'],
        ['Staging', 'Stage a file, a hunk or individual lines.', 'Stage changes by file, hunk or line.'],
      ],
      checked: 'Checked against Atlassian documentation on 14 December 2026.',
      sources: sourcetreeSources('Features and platforms', 'Git versions', 'Existing repositories'),
    },
    stepsTitle: 'Give a fix <span class="serif">its own folder.</span>',
    steps: [
      ['Check Git', 'Run <code>git --version</code> in a terminal. If you have only used Sourcetree’s embedded Git, install Git on your system first.', 'git --version'],
      ['Open the project', 'Choose <i>File → Open Repository…</i> in Adar and select your existing clone. Check the branch and the pending files before starting the fix.', 'Open Repository…'],
      ['Create a worktree', 'Click + beside <i>Worktrees</i>. Create <code>fix/checkout</code> from <code>main</code> in a new sibling folder. Keep the new tab option selected.', 'Create worktree'],
    ],
    related: ['worktrees', 'Follow the complete worktree example'],
    questions: [
      ['Can Adar replace Sourcetree if my team uses Bitbucket?', 'For Git repositories, Adar works with Bitbucket Cloud and Data Center. You can use the same clone for daily Git operations and connect the host in Adar to review pull requests.'],
      ['Do I need to export anything from Sourcetree?', 'Git stores commits, branches, tags and stashes in the repository. Open its folder in Adar. Sourcetree bookmarks and preferences stay in Sourcetree.'],
      ['Why can Sourcetree fetch a private repository when Adar cannot?', 'Sourcetree may use its own Git or a saved sign-in. Try fetching from the same folder in a terminal. If that fails too, check the SSH key or credential helper your system Git uses.'],
      ['What if I switch computers?', 'Push the commits you want on the remote before cloning on another machine. Uncommitted files, local stashes and unpushed branches need a separate backup.'],
    ],
    cta: 'Keep both branches <span class="serif">open.</span>',
  },
  es: {
    title: 'Alternativa gratis a Sourcetree con worktrees de Git | Adar',
    description: 'Prueba una alternativa a Sourcetree en Linux, Windows o macOS. Comprueba tu Git, abre un clon existente y corrige un fallo en otro worktree.',
    heading: 'Una alternativa a Sourcetree <span class="serif">también para Linux.</span>',
    intro: 'Estás a mitad de una tarea y llega un fallo urgente en el proceso de compra. Abre el repositorio que usas en Sourcetree y dale una carpeta propia a la corrección. Adar mantiene las dos ramas abiertas en pestañas distintas.',
    jump: 'Comparar clientes',
    alt: 'Adar crea un worktree en la carpeta checkout-fix para la rama fix/checkout basada en main.',
    caption: 'La nueva pestaña se abre en fix/checkout. El trabajo a medias sigue en su carpeta original.',
    table: {
      product: 'Sourcetree', title: '¿Qué Git <span class="serif">ejecuta los comandos?</span>', feature: 'Configuración',
      rows: [
        ['Versiones de escritorio', 'Gratis en Linux, Windows y macOS.', 'Gratis en Windows y macOS.'],
        ['Ejecutable de Git', 'Utiliza Git 2.26 o posterior instalado en tu sistema.', 'Permite elegir entre el Git incluido y el del sistema.'],
        ['Repositorio existente', 'Abre la carpeta local. Cada worktree puede tener su pestaña.', 'Añade el repositorio desde su ruta local.'],
        ['Preparar cambios', 'Selecciona un archivo, un bloque o líneas sueltas.', 'Permite preparar archivos, bloques o líneas.'],
      ],
      checked: 'Datos contrastados con la documentación de Atlassian el 14 de diciembre de 2026.',
      sources: sourcetreeSources('Funciones y plataformas', 'Versiones de Git', 'Repositorios existentes'),
    },
    stepsTitle: 'Una carpeta <span class="serif">para la corrección.</span>',
    steps: [
      ['Comprueba Git', 'Ejecuta <code>git --version</code> en la terminal. Si solo tienes el Git incluido en Sourcetree, instala Git en el sistema.', 'git --version'],
      ['Abre el proyecto', 'Elige <i>File → Open Repository…</i> en Adar y selecciona la carpeta del clon. Comprueba la rama y los archivos pendientes antes de empezar.', 'Open Repository…'],
      ['Crea un worktree', 'Pulsa + junto a <i>Worktrees</i>. Crea <code>fix/checkout</code> desde <code>main</code> en una carpeta nueva junto al proyecto. Deja marcada la opción de abrir otra pestaña.', 'Create worktree'],
    ],
    related: ['worktrees', 'Ver el ejemplo completo con worktrees'],
    questions: [
      ['¿Puedo sustituir Sourcetree por Adar si mi equipo usa Bitbucket?', 'Para repositorios Git, Adar es compatible con Bitbucket Cloud y Data Center. Puedes seguir usando el mismo clon para el trabajo diario y conectar Bitbucket en Adar para revisar pull requests.'],
      ['¿Tengo que exportar algo de Sourcetree?', 'Git guarda los commits, ramas, etiquetas y stashes en el repositorio. Abre su carpeta en Adar. Los marcadores y preferencias de Sourcetree se quedan en esa aplicación.'],
      ['¿Por qué puedo hacer fetch de un repositorio privado desde Sourcetree y desde Adar no?', 'Sourcetree puede usar su propio Git o una sesión guardada. Prueba a hacer fetch en una terminal desde la misma carpeta. Si también falla, revisa la clave SSH o el gestor de credenciales del Git del sistema.'],
      ['¿Y si cambio de ordenador?', 'Antes de clonar en otro equipo, sube los commits que quieras guardar en el remoto. Haz una copia aparte de los archivos sin confirmar, los stashes locales y las ramas que no hayas subido.'],
    ],
    cta: 'Mantén las dos ramas <span class="serif">abiertas.</span>',
  },
  eu: {
    title: 'Sourcetreeren doako alternatiba Git worktreeekin | Adar',
    description: 'Probatu Sourcetreeren alternatiba bat Linuxen, Windowsen edo macOSen. Egiaztatu sistemako Git, ireki klona eta konpondu akatsa beste worktree batean.',
    heading: 'Sourcetreeren alternatiba <span class="serif">Linuxerako ere bai.</span>',
    intro: 'Lan bat erdizka duzula, erosketa prozesuko akats bat konpondu behar duzu presaka. Ireki Sourcetreen erabiltzen duzun biltegia eta eman konponketari bere karpeta. Adarrek bi adarrak fitxa banatan irekita edukiko ditu.',
    jump: 'Alderatu Git bezeroak',
    alt: 'Adar worktree bat sortzen checkout-fix karpetan, main adarretik abiatutako fix/checkout adarrerako.',
    caption: 'Fitxa berria fix/checkout adarrean irekiko da. Erdizka utzitako lana jatorrizko karpetan geratuko da.',
    table: {
      product: 'Sourcetree', title: 'Zein Gitek <span class="serif">exekutatzen ditu komandoak?</span>', feature: 'Konfigurazioa',
      rows: [
        ['Mahaigaineko bertsioak', 'Doan Linuxen, Windowsen eta macOSen.', 'Doan Windowsen eta macOSen.'],
        ['Git exekutagarria', 'Sisteman instalatutako Git erabiltzen du, 2.26 bertsioa edo berriagoa.', 'Aplikazioak dakarren Git edo sistemakoa aukeratu dezakezu.'],
        ['Lehendik duzun biltegia', 'Ireki tokiko karpeta. Worktree bakoitzak bere fitxa izan dezake.', 'Gehitu biltegia tokiko bidea emanda.'],
        ['Aldaketak prestatu', 'Hautatu fitxategia, blokea edo lerro jakin batzuk.', 'Fitxategiak, blokeak edo lerroak presta ditzakezu.'],
      ],
      checked: 'Atlassianen dokumentazioarekin egiaztatua 2026ko abenduaren 14an.',
      sources: sourcetreeSources('Ezaugarriak eta plataformak', 'Git bertsioak', 'Dauden biltegiak'),
    },
    stepsTitle: 'Karpeta bat <span class="serif">konponketarako.</span>',
    steps: [
      ['Egiaztatu Git', 'Exekutatu <code>git --version</code> terminalean. Sourcetree barruko Git bakarrik baduzu, instalatu Git sisteman.', 'git --version'],
      ['Ireki proiektua', 'Adarren, aukeratu <i>File → Open Repository…</i> eta hautatu klonaren karpeta. Hasi aurretik, egiaztatu adarra eta aldatu dituzun fitxategiak.', 'Open Repository…'],
      ['Sortu worktree bat', 'Sakatu <i>Worktrees</i> ondoko + ikurra. Sortu <code>fix/checkout</code> adarra <code>main</code> adarretik abiatuta, proiektuaren ondoko karpeta berri batean. Utzi fitxa berria irekitzeko aukera markatuta.', 'Create worktree'],
    ],
    related: ['worktrees', 'Ikusi worktreeen adibide osoa'],
    questions: [
      ['Adar erabil dezaket Sourcetreeren ordez nire taldeak Bitbucket erabiltzen badu?', 'Git biltegietarako, Adar bateragarria da Bitbucket Cloud eta Data Center zerbitzuekin. Eguneroko lanerako klon bera erabil dezakezu eta Bitbucket Adarren konektatu pull requestak berrikusteko.'],
      ['Zerbait esportatu behar dut Sourcetreetik?', 'Gitek biltegian gordetzen ditu commitak, adarrak, etiketak eta stashak. Ireki karpeta Adarren. Sourcetreeren laster-markak eta hobespenak bertan geratuko dira.'],
      ['Zergatik dabil fetch Sourcetreen baina ez Adarren biltegi pribatu batekin?', 'Sourcetreek bere Git edo gordetako saio bat erabil dezake. Saiatu terminalean fetch egiten karpeta beretik. Hor ere huts egiten badu, begiratu sistemako Giten SSH gakoa edo kredentzial kudeatzailea.'],
      ['Eta ordenagailuz aldatzen banaiz?', 'Beste ordenagailuan klonatu aurretik, igo urruneko biltegian gorde nahi dituzun commitak. Egin aparteko kopia bat commitean sartu gabeko fitxategiekin, tokiko stashekin eta igo gabeko adarrekin.'],
    ],
    cta: 'Utzi bi adarrak <span class="serif">irekita.</span>',
  },
};

export const freeGit: Record<Locale, Guide> = {
  en: {
    title: 'Free Git client for private repositories and teams | Adar',
    description: 'Use a free Git GUI for personal or commercial work. See what the MIT license covers, choose your installer and stage just the lines you want to commit.',
    heading: 'A free Git client for <span class="serif">private repositories.</span>',
    intro: 'Adar is a desktop Git GUI for macOS, Windows and Linux. Use it at work or on a personal project, even with a private remote. The MIT license covers the whole app. There is no Adar account or per-seat fee.',
    jump: 'Try a partial commit',
    alt: 'The Adar desktop with local and remote branches on the left, a commit graph in the centre and changes on the right.',
    caption: 'Choose a branch to follow its history. Open a modified file on the right to decide which changes belong together.',
    stepsTitle: 'Two edits. <span class="serif">One small commit.</span>',
    steps: [
      ['Open the folder', 'Say you fixed a typo and added a debug log in the same file. Open your repository and select the file in the list of unstaged changes.', 'Open Repository…'],
      ['Pick the fix', 'Select only the changed lines for the typo, including the old and new spelling. Choose <i>Stage Lines</i>. Leave the debug log in your working copy.', 'Stage Lines'],
      ['Check the commit', 'Read the staged diff and check that it contains only the fix. Enter a message and commit. The log remains available for testing.', 'Commit'],
    ],
    related: ['recovery', 'Recover a commit after a reset'],
    questions: [
      ['Can my company use Adar for free?', 'Yes. The MIT license permits commercial use. Keep the copyright and license notice with copies or substantial portions you distribute. Your Git host sets its own pricing and permissions.'],
      ['Which installer do I need?', 'Use the DMG for an Apple silicon Mac or the EXE for Windows x64. On Linux x86-64, use the DEB on Debian or Ubuntu, or the AppImage with FUSE 2. Install Git 2.26 or later.'],
      ['Can I work offline?', 'You can read local history, stage changes and commit offline. Fetching, pushing and reviewing pull requests on a remote service require a connection.'],
      ['Do I need to upload my repository?', 'No. Adar reads the local folder using your installed Git. It uses your existing SSH keys or credential helper when you connect to a remote.'],
    ],
    cta: 'Choose your <span class="serif">download.</span>',
  },
  es: {
    title: 'Cliente Git gratis para repositorios privados y equipos | Adar',
    description: 'Usa una interfaz gráfica de Git gratis en proyectos personales o comerciales. Consulta la licencia MIT, elige tu instalador y prepara un commit línea a línea.',
    heading: 'Un cliente Git gratis para <span class="serif">repositorios privados.</span>',
    intro: 'Adar es una interfaz gráfica de Git para macOS, Windows y Linux. Puedes usarla en el trabajo o en un proyecto personal, incluso con un remoto privado. La licencia MIT cubre toda la aplicación. No necesitas cuenta de Adar ni pagar por usuario.',
    jump: 'Probar un commit parcial',
    alt: 'Adar con ramas locales y remotas a la izquierda, el grafo de commits en el centro y los cambios a la derecha.',
    caption: 'Elige una rama para seguir su historial. Abre un archivo modificado a la derecha para decidir qué cambios van juntos.',
    stepsTitle: 'Dos cambios. <span class="serif">Un commit pequeño.</span>',
    steps: [
      ['Abre la carpeta', 'Imagina que has corregido una errata y añadido un mensaje de depuración al mismo archivo. Abre el repositorio y selecciona el archivo en la lista de cambios sin preparar.', 'Open Repository…'],
      ['Elige la corrección', 'Selecciona solo las líneas de la errata, tanto la antigua como la corregida. Pulsa <i>Stage Lines</i>. Deja el mensaje de depuración en tu copia local.', 'Stage Lines'],
      ['Comprueba el commit', 'Revisa los cambios preparados y comprueba que solo incluyen la corrección. Escribe el mensaje y haz el commit. El mensaje de depuración sigue disponible para las pruebas.', 'Commit'],
    ],
    related: ['recovery', 'Cómo recuperar un commit después de un reset'],
    questions: [
      ['¿Puede mi empresa usar Adar gratis?', 'Sí. La licencia MIT permite el uso comercial. Si distribuyes copias o partes sustanciales, conserva los avisos de autoría y licencia. El servicio donde alojes tus repositorios establece sus propias tarifas y permisos.'],
      ['¿Qué instalador necesito?', 'Elige el DMG para Mac con Apple silicon o el EXE para Windows x64. En Linux x86-64 puedes usar el DEB para Debian o Ubuntu, o la AppImage con FUSE 2. Instala Git 2.26 o posterior.'],
      ['¿Puedo trabajar sin conexión?', 'Puedes consultar el historial local, preparar cambios y hacer commits sin conexión. Necesitas conectarte para hacer fetch, subir cambios y revisar pull requests en un servicio remoto.'],
      ['¿Tengo que subir mi repositorio?', 'No. Adar lee la carpeta local con el Git de tu equipo. Cuando te conectas a un remoto, utiliza tus claves SSH o tu gestor de credenciales.'],
    ],
    cta: 'Elige tu <span class="serif">descarga.</span>',
  },
  eu: {
    title: 'Doako Git bezeroa biltegi pribatuetarako eta taldeentzat | Adar',
    description: 'Erabili Giten interfaze grafikoa doan lanean edo proiektu pertsonaletan. Ezagutu MIT lizentzia, aukeratu instalatzailea eta prestatu commita lerroz lerro.',
    heading: 'Doako Git bezeroa <span class="serif">biltegi pribatuetarako.</span>',
    intro: 'Adar Giten interfaze grafikoa da macOS, Windows eta Linuxerako. Lanean zein proiektu pertsonaletan erabil dezakezu, baita urruneko biltegi pribatuekin ere. MIT lizentziak aplikazio osoa hartzen du. Ez duzu Adarren konturik behar, eta ez duzu erabiltzaile bakoitzeko ordaindu behar.',
    jump: 'Probatu commit partzial bat',
    alt: 'Adarrek tokiko eta urruneko adarrak ezkerrean erakusten ditu, commiten grafoa erdian eta aldaketak eskuinean.',
    caption: 'Aukeratu adar bat haren historiari jarraitzeko. Ireki aldatutako fitxategia eskuinean zer aldaketa elkartu erabakitzeko.',
    stepsTitle: 'Bi aldaketa. <span class="serif">Commit txiki bat.</span>',
    steps: [
      ['Ireki karpeta', 'Demagun idazketa akats bat zuzendu eta arazketa mezu bat gehitu duzula fitxategi berean. Ireki biltegia eta hautatu fitxategia prestatu gabeko aldaketen zerrendan.', 'Open Repository…'],
      ['Aukeratu zuzenketa', 'Hautatu zuzenketaren lerroak bakarrik, bai zaharra bai zuzendutakoa. Sakatu <i>Stage Lines</i>. Utzi arazketa mezua tokiko kopian.', 'Stage Lines'],
      ['Egiaztatu commita', 'Begiratu prestatutako aldaketak eta ziurtatu zuzenketa bakarrik sartu duzula. Idatzi mezua eta egin commita. Arazketa mezua hor geratuko da probak egiteko.', 'Commit'],
    ],
    related: ['recovery', 'Nola berreskuratu commit bat reset baten ondoren'],
    questions: [
      ['Nire enpresak doan erabil dezake Adar?', 'Bai. MIT lizentziak erabilera komertziala baimentzen du. Kopiak edo zati esanguratsuak banatzen badituzu, gorde egile eskubideen oharra eta lizentzia. Biltegiak ostatatzen dituen zerbitzuak bere tarifak eta baimenak ditu.'],
      ['Zein instalatzaile behar dut?', 'Aukeratu DMG fitxategia Apple silicon duen Macerako edo EXE fitxategia Windows x64rako. Linux x86-64n, erabili Debian edo Ubunturako DEB paketea edo AppImage FUSE 2rekin. Instalatu Git 2.26 edo berriagoa.'],
      ['Konexiorik gabe lan egin dezaket?', 'Tokiko historia ikusi, aldaketak prestatu eta commitak egin ditzakezu konexiorik gabe. Urruneko biltegitik aldaketak jasotzeko, hara igotzeko eta pull requestak berrikusteko konexioa behar duzu.'],
      ['Nire biltegia igo behar dut?', 'Ez. Adarrek tokiko karpeta irakurtzen du zure ordenagailuko Giten bidez. Urruneko biltegi batera konektatzean zure SSH gakoak edo kredentzialen kudeatzailea erabiltzen ditu.'],
    ],
    cta: 'Aukeratu <span class="serif">deskarga.</span>',
  },
};
