// The app's own controls stay in English. Headings, step text and answers may contain trusted inline HTML.
import { githubDesktop, sourcetree, freeGit } from './clients';
import { linux, mac, win } from './platforms';
import type { GuideKey, Locale, PageKey } from './config';

export interface Guide {
  title: string;
  description: string;
  heading: string;
  intro: string;
  jump: string;
  alt: string;
  caption: string;
  stepsTitle: string;
  steps: [title: string, text: string, control: string][];
  related: [PageKey, string];
  questions: [question: string, answer: string][];
  cta: string;
}
export interface Comparison extends Guide {
  table: {
    title: string;
    feature: string;
    rows: [feature: string, adar: string, other: string][];
    checked: string;
    product: string;
    sources: [label: string, href: string][];
  };
}
interface Tutorial extends Guide {
  terminal: { title: string; text: string; docs: string };
}

export const guideUI = {
  en: { questions: 'Common questions', terminal: 'In the terminal', compare: 'Compare Git clients' },
  es: { questions: 'Preguntas frecuentes', terminal: 'En la terminal', compare: 'Comparar clientes de Git' },
  eu: { questions: 'Ohiko galderak', terminal: 'Terminalean', compare: 'Alderatu Git bezeroak' },
} satisfies Record<Locale, unknown>;

function gitKrakenSources(pricing: string, worktrees: string, launchpad: string): Comparison['table']['sources'] {
  return [
    [pricing, 'https://www.gitkraken.com/pricing'],
    [worktrees, 'https://help.gitkraken.com/gitkraken-desktop/worktrees/'],
    [launchpad, 'https://help.gitkraken.com/gitkraken-desktop/gitkraken-launchpad/'],
  ];
}

const comparison: Record<Locale, Comparison> = {
  en: {
    title: 'Free GitKraken alternative for private repositories | Adar',
    description: 'Compare Adar and GitKraken Desktop for private remotes, Git worktrees and code review. Try Adar with an existing clone on macOS, Windows or Linux.',
    heading: 'A free alternative <span class="serif">to GitKraken.</span>',
    intro: 'Already have a private repository on your machine? Open its folder in Adar. You get a visual commit graph, line staging and pull request reviews with no Adar account or subscription.',
    jump: 'Compare features',
    alt: 'Adar showing a commit graph with branch labels, a branch list on the left and a staging panel on the right.',
    caption: 'Drag one branch label onto another to choose a merge or a rebase. Select a file on the right to stage individual lines.',
    table: {
      title: 'Adar and <span class="serif">GitKraken Desktop.</span>',
      feature: 'Workflow',
      rows: [
        ['Local and public repositories', 'Free, with source code under the MIT license.', 'Included in the free Community plan.'],
        ['Private remotes', 'Free for repositories your Git credentials can access.', 'Access to private remotes requires a paid plan.'],
        ['Git worktrees', 'Each folder opens in a tab. Review uncommitted changes against a base branch.', 'Create, switch, lock and remove worktrees in the left panel.'],
        ['Across projects', 'The Reviews inbox follows pull requests in your open repositories.', 'Launchpad brings together pull requests, issues and work in progress for a workspace or team.'],
      ],
      checked: 'Checked on 14 December 2026 against GitKraken’s documentation.',
      product: 'GitKraken Desktop', sources: gitKrakenSources('Plans and limits', 'Worktrees', 'Launchpad'),
    },
    stepsTitle: 'Try Adar with <span class="serif">your existing clone.</span>',
    steps: [
      ['Open the folder', 'Choose <i>File → Open Repository…</i> and select the folder you use with GitKraken. Your branches, stashes and remotes belong to the repository.', 'Open Repository…'],
      ['Check your connection', 'Fetch to check access to the remote. Adar uses your system Git, SSH keys and credential helper. A sign-in saved only in GitKraken may need setting up in Git.', 'Fetch All'],
      ['Review a change', 'Select a commit and open a changed file. For a live pull request, enable the integration for GitHub, GitLab, Bitbucket or Azure DevOps.', 'Pull Requests'],
    ],
    related: ['worktrees', 'Try two branches side by side with Git worktrees'],
    questions: [
      ['Is there a free GitKraken alternative for private repositories?', 'Adar is MIT-licensed and has no per-seat fee for private repositories. It uses the permissions you already have on the Git host. Your hosting provider’s own fees still apply.'],
      ['Do I need to migrate my repositories?', 'You can keep both apps installed and open the same clone. Finish a merge or rebase in one client before changing the same working tree in the other. App preferences and workspace layouts stay with each client.'],
      ['Which client fits my team?', 'Adar is a good fit if you need private remotes for free and want to review changes locally before a pull request. If your team plans work around issues and shared workspaces, check GitKraken Launchpad before switching.'],
      ['Will Adar run on my computer?', 'Adar needs Git 2.26 or later. Downloads cover Apple Silicon Macs, x64 Windows 10 and 11, and x64 Linux. The Mac build does not support Intel processors.'],
    ],
    cta: 'Open your <span class="serif">first repository.</span>',
  },
  es: {
    title: 'Adar | Alternativa gratis a GitKraken para repositorios privados',
    description: 'Compara Adar y GitKraken Desktop para trabajar con repositorios privados, worktrees y pull requests. Prueba Adar con tu clon en macOS, Windows o Linux.',
    heading: 'Una alternativa gratis <span class="serif">a GitKraken.</span>',
    intro: '¿Ya tienes un repositorio privado en tu equipo? Abre su carpeta en Adar. Puedes ver el grafo de commits, preparar cambios por línea y revisar pull requests sin crear una cuenta de Adar ni pagar una suscripción.',
    jump: 'Ver comparativa',
    alt: 'Grafo de commits de Adar con las ramas a la izquierda y el panel para preparar cambios a la derecha.',
    caption: 'Arrastra una rama sobre otra para elegir entre merge y rebase. Selecciona un archivo a la derecha para preparar líneas sueltas.',
    table: {
      title: 'Adar y <span class="serif">GitKraken Desktop.</span>',
      feature: 'Uso',
      rows: [
        ['Repositorios locales y públicos', 'Gratis y de código abierto con licencia MIT.', 'Incluidos en el plan gratuito Community.'],
        ['Remotos privados', 'Acceso gratuito con tus credenciales de Git.', 'El acceso a remotos privados requiere un plan de pago.'],
        ['Worktrees de Git', 'Cada carpeta se abre en una pestaña. Puedes comparar cambios sin commit con la rama base.', 'Desde el panel izquierdo puedes crear, cambiar, bloquear y eliminar worktrees.'],
        ['Varios proyectos', 'La bandeja Reviews reúne los pull requests de tus repositorios abiertos.', 'Launchpad reúne pull requests, incidencias y trabajo en curso de un espacio de trabajo o equipo.'],
      ],
      checked: 'Datos contrastados con la documentación de GitKraken el 14 de diciembre de 2026.',
      product: 'GitKraken Desktop', sources: gitKrakenSources('Planes y límites', 'Worktrees', 'Launchpad'),
    },
    stepsTitle: 'Prueba Adar con <span class="serif">tu clon actual.</span>',
    steps: [
      ['Abre la carpeta', 'En <i>File → Open Repository…</i>, elige la carpeta que usas con GitKraken. Las ramas, los stashes y los remotos ya están en el repositorio.', 'Open Repository…'],
      ['Comprueba el acceso', 'Haz un fetch. Adar usa el Git de tu equipo, tus claves SSH y tu gestor de credenciales. Si solo iniciaste sesión en GitKraken, quizá tengas que configurar el acceso en Git.', 'Fetch All'],
      ['Revisa un cambio', 'Selecciona un commit y abre un archivo modificado. Para revisar un pull request, activa la integración con GitHub, GitLab, Bitbucket o Azure DevOps.', 'Pull Requests'],
    ],
    related: ['worktrees', 'Trabajar en dos ramas a la vez con worktrees de Git'],
    questions: [
      ['¿Hay una alternativa gratuita a GitKraken para repositorios privados?', 'Adar tiene licencia MIT y permite trabajar con repositorios privados sin pagar por usuario. Usa los permisos que ya tienes en el servidor Git. El proveedor de alojamiento mantiene sus propias tarifas.'],
      ['¿Tengo que migrar mis repositorios?', 'Puedes mantener los dos clientes instalados y abrir el mismo clon. Termina cualquier merge o rebase en un cliente antes de modificar esa carpeta desde el otro. Cada aplicación conserva sus preferencias y espacios de trabajo.'],
      ['¿Qué cliente encaja con mi equipo?', 'Adar encaja si quieres trabajar gratis con remotos privados y revisar cambios locales antes de abrir un pull request. Si organizáis el trabajo en torno a incidencias y espacios compartidos, consulta GitKraken Launchpad antes de cambiar.'],
      ['¿Funcionará Adar en mi equipo?', 'Necesitas Git 2.26 o posterior. Hay descargas para Mac con Apple Silicon, Windows 10 y 11 de 64 bits y Linux x64. La versión de Mac no es compatible con procesadores Intel.'],
    ],
    cta: 'Abre tu <span class="serif">primer repositorio.</span>',
  },
  eu: {
    title: 'GitKrakenen doako alternatiba biltegi pribatuetarako | Adar',
    description: 'Alderatu Adar eta GitKraken Desktop biltegi pribatuak, worktreeak eta pull requestak lantzeko. Probatu Adar zure klonarekin macOS, Windows edo Linuxen.',
    heading: 'GitKrakenen <span class="serif">doako alternatiba.</span>',
    intro: 'Baduzu biltegi pribaturik ordenagailuan? Ireki haren karpeta Adarren. Commiten grafoa ikusi, aldaketak lerroz lerro prestatu eta pull requestak berrikus ditzakezu, Adarren konturik sortu edo harpidetzarik ordaindu gabe.',
    jump: 'Ikusi alderaketa',
    alt: 'Adarren commit-grafoa, adarren zerrenda ezkerrean eta aldaketak prestatzeko panela eskuinean.',
    caption: 'Arrastatu adar bat beste baten gainera merge edo rebase egiteko. Hautatu fitxategi bat eskuinean lerro solteak prestatzeko.',
    table: {
      title: 'Adar eta <span class="serif">GitKraken Desktop.</span>',
      feature: 'Erabilera',
      rows: [
        ['Biltegi lokalak eta publikoak', 'Doakoa eta kode irekikoa, MIT lizentziarekin.', 'Doako Community planak barne hartzen ditu.'],
        ['Urruneko biltegi pribatuak', 'Doako sarbidea zure Git kredentzialekin.', 'Ordainpeko plana behar da urruneko biltegi pribatuetara sartzeko.'],
        ['Git worktreeak', 'Karpeta bakoitza fitxa batean irekitzen da. Commitik egin aurretik aldera ditzakezu aldaketak oinarriko adarrarekin.', 'Ezkerreko panelean worktreeak sortu, blokeatu eta kendu ditzakezu, baita batetik bestera joan ere.'],
        ['Hainbat proiektu', 'Reviews ikuspegian irekita dituzun biltegietako pull requestak ageri dira.', 'Launchpadek laneko eremu edo talde bateko pull requestak, zereginak eta abian diren lanak biltzen ditu.'],
      ],
      checked: 'GitKrakenen dokumentazioarekin egiaztatua 2026ko abenduaren 14an.',
      product: 'GitKraken Desktop', sources: gitKrakenSources('Planak eta mugak', 'Worktreeak', 'Launchpad'),
    },
    stepsTitle: 'Probatu Adar <span class="serif">zure klonarekin.</span>',
    steps: [
      ['Ireki karpeta', 'Aukeratu <i>File → Open Repository…</i> eta hautatu GitKrakenekin erabiltzen duzun karpeta. Adarrak, stashak eta urruneko biltegien helbideak bertan dituzu.', 'Open Repository…'],
      ['Egiaztatu sarbidea', 'Egin fetch bat. Adarrek zure ordenagailuko Git, SSH gakoak eta kredentzialen kudeatzailea erabiltzen ditu. GitKrakenen soilik hasi baduzu saioa, baliteke sarbidea Giten konfiguratu behar izatea.', 'Fetch All'],
      ['Berrikusi aldaketa bat', 'Hautatu commit bat eta ireki aldatutako fitxategi bat. Pull request bat berrikusteko, gaitu GitHub, GitLab, Bitbucket edo Azure DevOps zerbitzuarekiko integrazioa.', 'Pull Requests'],
    ],
    related: ['worktrees', 'Bi adarretan aldi berean lan egin Git worktreeekin'],
    questions: [
      ['Ba al dago GitKrakenen doako alternatibarik biltegi pribatuetarako?', 'Adarrek MIT lizentzia du eta biltegi pribatuekin lan egin dezakezu erabiltzaile bakoitzeko ordaindu gabe. Git zerbitzarian dituzun baimenak erabiltzen ditu. Ostalaritza zerbitzuak bere tarifak ditu.'],
      ['Biltegiak migratu behar al ditut?', 'Bi aplikazioak instalatuta eduki eta klon bera ireki dezakezu bietan. Amaitu merge edo rebase eragiketa batean, bestean karpeta hori aldatu aurretik. Aplikazio bakoitzak bere hobespenak eta laneko eremuak gordetzen ditu.'],
      ['Zein da egokiena nire taldearentzat?', 'Adar aukera ona da urruneko biltegi pribatuak doan erabili eta tokiko aldaketak pull requesta ireki aurretik berrikusteko. Taldeak zereginak eta partekatutako laneko eremuak erabiltzen baditu lana antolatzeko, aztertu GitKraken Launchpad aldatu aurretik.'],
      ['Nire ordenagailuan ibiliko al da Adar?', 'Git 2.26 edo berriagoa behar duzu. Apple Silicon duten Macetarako, 64 biteko Windows 10 eta 11rako eta Linux x64rako bertsioak daude. Maceko bertsioak ez du Intel prozesadoreetan funtzionatzen.'],
    ],
    cta: 'Ireki zure <span class="serif">lehen biltegia.</span>',
  },
};

const worktrees: Record<Locale, Tutorial> = {
  en: {
    title: 'Git worktree GUI for parallel branches and AI agents | Adar',
    description: 'Create a Git worktree in Adar or the terminal. Fix a bug in a second folder, review an agent’s work and remove the worktree without deleting the branch.',
    heading: 'Two branches. <span class="serif">One repository.</span>',
    intro: 'A Git worktree gives another branch its own folder and staging area. Keep your unfinished changes where they are and open an urgent fix in a second Adar tab. Both folders share the same Git history.',
    jump: 'Create a worktree',
    alt: 'New worktree dialog in Adar with fix/checkout starting from main, a separate checkout-fix folder and the new tab option selected.',
    caption: 'The fix starts from main. The files you are editing in the first tab stay there.',
    stepsTitle: 'Create a <span class="serif">Git worktree.</span>',
    steps: [
      ['Choose a starting point', 'Click the + next to <i>Worktrees</i> in the left panel. Choose <i>New branch</i>, enter <code>fix/checkout</code> and start from <code>main</code>. You can also pick an existing branch that is free.', 'New worktree'],
      ['Give the fix a folder', 'Pick a new path beside the project, such as <code>checkout-fix</code>. Leave the new tab option checked, click <i>Create worktree</i> and make the fix in that tab.', 'Create worktree'],
      ['Check the changes', 'If an agent is working on the fix, right-click the worktree and choose <i>Review its work</i>. Compare it with the base branch, including changes waiting for a commit.', 'Review its work'],
    ],
    related: ['agents', 'Review an AI agent’s code before a pull request'],
    terminal: {
      title: 'The same fix <span class="serif">with Git.</span>',
      text: 'Run these commands from the original repository as an alternative to the dialog. The first creates the branch and folder together. The second lists the paths and the branch checked out in each.',
      docs: 'Git worktree documentation',
    },
    questions: [
      ['Why is my branch missing from the list?', 'Git normally checks out a branch in one worktree at a time. Open the tab that already has it or create a different branch from the same commit.'],
      ['Can Claude Code and Codex work in parallel?', 'Yes. Start each agent in its own worktree tab. Each sees its own files. If both run a development server, choose different ports and check which local configuration files each folder needs.'],
      ['How do I remove a worktree and keep the branch?', 'Commit or back up anything you need, including ignored files. From the main tab, right-click the other worktree and choose <i>Remove worktree…</i>. This deletes its folder and keeps the branch. The separate option to remove both after a merge also deletes the branch.'],
    ],
    cta: 'Give each branch <span class="serif">a tab.</span>',
  },
  es: {
    title: 'Worktrees de Git en Adar | Trabaja en varias ramas a la vez',
    description: 'Crea un worktree de Git en Adar o en la terminal. Corrige un error en otra carpeta, revisa los cambios de un agente y elimina el worktree conservando la rama.',
    heading: 'Dos ramas. <span class="serif">Un repositorio.</span>',
    intro: 'Un worktree de Git le da a cada rama su propia carpeta y su propia área de preparación. Puedes atender una corrección urgente en otra pestaña de Adar sin tocar tus cambios pendientes. Ambas carpetas comparten el historial de Git.',
    jump: 'Crear un worktree',
    alt: 'Ventana New worktree de Adar con la rama fix/checkout a partir de main, la carpeta checkout-fix y la opción de abrir otra pestaña activada.',
    caption: 'La corrección parte de main. Los archivos que estás editando en la primera pestaña se quedan allí.',
    stepsTitle: 'Cómo crear un <span class="serif">worktree de Git.</span>',
    steps: [
      ['Elige el punto de partida', 'Pulsa el + junto a <i>Worktrees</i> en el panel izquierdo. Selecciona <i>New branch</i>, escribe <code>fix/checkout</code> y elige <code>main</code> como base. También puedes usar una rama existente que esté libre.', 'New worktree'],
      ['Dale una carpeta al arreglo', 'Elige una ruta nueva junto al proyecto, por ejemplo <code>checkout-fix</code>. Deja marcada la opción de abrir otra pestaña, pulsa <i>Create worktree</i> y trabaja en esa pestaña.', 'Create worktree'],
      ['Comprueba los cambios', 'Si un agente se encarga del arreglo, haz clic derecho en el worktree y elige <i>Review its work</i>. Verás las diferencias respecto a la rama base, incluidos los cambios todavía sin commit.', 'Review its work'],
    ],
    related: ['agents', 'Revisar el código de un agente de IA antes del pull request'],
    terminal: {
      title: 'El mismo arreglo <span class="serif">con Git.</span>',
      text: 'Si prefieres la terminal, ejecuta estos comandos desde el repositorio original en lugar de usar el diálogo. El primero crea la rama y la carpeta. El segundo muestra las rutas y la rama activa en cada una.',
      docs: 'Documentación de git worktree',
    },
    questions: [
      ['¿Por qué mi rama no aparece en la lista?', 'Git normalmente permite tener una rama activa en una sola carpeta de trabajo. Abre la pestaña que ya la tiene o crea una rama distinta a partir del mismo commit.'],
      ['¿Puedo usar Claude Code y Codex a la vez?', 'Sí. Arranca cada agente en la pestaña de su worktree. Cada uno verá sus archivos. Si ambos levantan un servidor de desarrollo, usa puertos distintos y comprueba qué archivos de configuración local necesita cada carpeta.'],
      ['¿Cómo elimino el worktree sin borrar la rama?', 'Haz commit o guarda una copia de lo que quieras conservar, incluidos los archivos ignorados. Desde la pestaña principal, haz clic derecho en el otro worktree y elige <i>Remove worktree…</i>. Se elimina la carpeta y se conserva la rama. La opción de limpiar ambas después del merge también borra la rama.'],
    ],
    cta: 'Una pestaña <span class="serif">para cada rama.</span>',
  },
  eu: {
    title: 'Git worktreeak Adarren | Hainbat adarretan aldi berean',
    description: 'Sortu Git worktree bat Adarren edo terminalean. Konpondu akats bat beste karpeta batean, berrikusi agente baten aldaketak eta kendu worktreea adarra gordeta.',
    heading: 'Bi adar. <span class="serif">Biltegi bakarra.</span>',
    intro: 'Git worktree batek bere karpeta eta aldaketak prestatzeko bere eremua ematen dizkio beste adar bati. Utzi erdizka dituzun aldaketak bere horretan eta konpondu premiazko akatsa Adarreko beste fitxa batean. Bi karpetek Git historia bera dute.',
    jump: 'Sortu worktree bat',
    alt: 'Adarren New worktree leihoa, fix/checkout adarra main adarretik sortzeko, checkout-fix karpetan eta beste fitxa batean.',
    caption: 'Konponketa main adarretik abiatzen da. Lehen fitxan editatzen ari zaren fitxategiak bertan geratuko dira.',
    stepsTitle: 'Nola sortu <span class="serif">Git worktree bat.</span>',
    steps: [
      ['Aukeratu abiapuntua', 'Sakatu ezkerreko <i>Worktrees</i> atalaren ondoko + ikurra. Hautatu <i>New branch</i>, idatzi <code>fix/checkout</code> eta aukeratu <code>main</code> abiapuntu gisa. Lehendik dagoen adar libre bat ere hauta dezakezu.', 'New worktree'],
      ['Eman karpeta bat konponketari', 'Aukeratu bide-izen berri bat proiektuaren ondoan, adibidez <code>checkout-fix</code>. Utzi beste fitxa batean irekitzeko aukera markatuta, sakatu <i>Create worktree</i> eta egin lana fitxa horretan.', 'Create worktree'],
      ['Egiaztatu aldaketak', 'Agente bat ari bada konponketa egiten, egin eskuineko klik worktreean eta aukeratu <i>Review its work</i>. Oinarriko adarrarekiko aldeak ikusiko dituzu, oraindik commitean sartu gabeko aldaketak barne.', 'Review its work'],
    ],
    related: ['agents', 'Berrikusi AAko agente baten kodea pull requesta ireki aurretik'],
    terminal: {
      title: 'Konponketa bera <span class="serif">Gitekin.</span>',
      text: 'Terminala nahiago baduzu, exekutatu komando hauek jatorrizko biltegian, elkarrizketa-koadroa erabili ordez. Lehenak adarra eta karpeta sortzen ditu. Bigarrenak karpeta bakoitzaren bide-izena eta adar aktiboa erakusten ditu.',
      docs: 'git worktreeren dokumentazioa',
    },
    questions: [
      ['Zergatik ez da nire adarra zerrendan ageri?', 'Gitek normalean laneko karpeta bakar batean uzten du adar bera aktibo egoten. Ireki adarra duen fitxa edo sortu beste adar bat commit beretik.'],
      ['Claude Code eta Codex aldi berean erabil ditzaket?', 'Bai. Abiarazi agente bakoitza bere worktreean, dagokion fitxan. Bakoitzak bere fitxategiak ikusiko ditu. Biek garapen-zerbitzari bat abiarazten badute, erabili ataka desberdinak eta egiaztatu zer konfigurazio-fitxategi behar dituen karpeta bakoitzak.'],
      ['Nola kendu worktreea adarra ezabatu gabe?', 'Egin commit bat edo gorde behar duzunaren kopia, baztertutako fitxategiak barne. Fitxa nagusitik, egin eskuineko klik beste worktreean eta aukeratu <i>Remove worktree…</i>. Karpeta ezabatu eta adarra gordeko da. Merge egin ondoren biak kentzeko aukerak adarra ere ezabatzen du.'],
    ],
    cta: 'Fitxa bana <span class="serif">adar bakoitzeko.</span>',
  },
};

const recovery: Record<Locale, Tutorial> = {
  en: {
    title: 'How to recover lost Git commits with the reflog | Adar',
    description: 'Find commits after a Git reset, a deleted branch or a detached HEAD. Inspect the changes in Adar and create a recovery branch without moving your current one.',
    heading: 'Recover lost <span class="serif">Git commits.</span>',
    intro: 'A reset can move a branch past commits that Git still has on disk. The reflog records where your local branches and HEAD used to point. Find the commit, check its files and give it a new branch.',
    jump: 'Find a commit',
    alt: 'Adar groups seven lost commits by reset, branch deletion and detached HEAD. The selected commit 56cfd96 changed src/checkout.ts.',
    caption: 'A reset moved main back three commits. Creating a branch at 56cfd96 keeps all three together and leaves main in place.',
    stepsTitle: 'Find the commit <span class="serif">before the reset.</span>',
    steps: [
      ['Open the original clone', 'On the machine where the change happened, choose <i>Repository → Recover Lost Commits…</i>. In <i>Lost commits</i>, look for the branch and the time of the reset.', 'Recover Lost Commits…'],
      ['Check the files', 'Select a commit and inspect the message, author and diff. Here the last commit before the reset changed <code>src/checkout.ts</code> to require two nights at weekends.', 'Lost commits'],
      ['Give it a branch', 'Right-click that commit, choose <i>Create branch here…</i> and name it <code>recovered/checkout</code>. Check the recovered history in the graph before deciding what to merge.', 'Create branch here…'],
    ],
    related: ['worktrees', 'Inspect the recovered branch in a separate worktree'],
    terminal: {
      title: 'Read the <span class="serif">Git reflog.</span>',
      text: 'Find the entry immediately below the reset in the HEAD reflog. Replace <code>56cfd96</code> with your own commit ID, then check the diff. Only run the last command once you have the right commit. It creates a new branch and leaves your working files alone.',
      docs: 'Git reflog documentation',
    },
    questions: [
      ['Can I restore a deleted branch?', 'If Adar identifies the former tip, use <i>Restore</i> beside the branch name. For commits made on a detached HEAD, create a branch at the last commit you want to keep.'],
      ['What if the commit is missing?', 'Check <i>Every move</i> for the branch or HEAD. Try <i>Look deeper…</i> to search for objects still on disk. Reflogs are local and entries expire. If Git has pruned the object, check another clone or a backup.'],
      ['Can the reflog bring back uncommitted edits?', 'The reflog records changes to references. It does not keep a copy of every edit. For work you never committed, check your stashes, your editor’s local history and backups.'],
    ],
    cta: 'Find your <span class="serif">missing commit.</span>',
  },
  es: {
    title: 'Cómo recuperar commits perdidos en Git con el reflog | Adar',
    description: 'Localiza commits tras un reset, al borrar una rama o al salir de un HEAD separado. Revisa los archivos en Adar y recupera el trabajo sin mover tu rama actual.',
    heading: 'Recupera commits <span class="serif">perdidos en Git.</span>',
    intro: 'Un reset puede dejar fuera de una rama commits que Git aún conserva en el disco. El reflog registra a qué commits apuntaban tus ramas locales y HEAD. Localiza el que buscas, comprueba los archivos y crea una rama en ese punto.',
    jump: 'Buscar un commit',
    alt: 'Adar agrupa siete commits perdidos tras un reset, el borrado de una rama y un HEAD separado. El commit seleccionado, 56cfd96, cambió src/checkout.ts.',
    caption: 'Un reset hizo retroceder main tres commits. Al crear una rama en 56cfd96 recuperas los tres sin mover main.',
    stepsTitle: 'Encuentra el commit <span class="serif">anterior al reset.</span>',
    steps: [
      ['Abre el clon original', 'En el equipo donde hiciste el cambio, elige <i>Repository → Recover Lost Commits…</i>. En <i>Lost commits</i>, busca el nombre de la rama y la hora del reset.', 'Recover Lost Commits…'],
      ['Comprueba los archivos', 'Selecciona un commit y revisa el mensaje, el autor y las diferencias. Aquí, el último commit antes del reset cambió <code>src/checkout.ts</code> para exigir dos noches de estancia los fines de semana.', 'Lost commits'],
      ['Crea una rama', 'Haz clic derecho en ese commit, elige <i>Create branch here…</i> y dale el nombre <code>recovered/checkout</code>. Comprueba el historial recuperado en el grafo antes de decidir qué integrar.', 'Create branch here…'],
    ],
    related: ['worktrees', 'Revisar la rama recuperada en un worktree aparte'],
    terminal: {
      title: 'Cómo leer el <span class="serif">reflog de Git.</span>',
      text: 'Busca la entrada justo debajo del reset en el reflog de HEAD. Sustituye <code>56cfd96</code> por el identificador de tu commit y revisa las diferencias. Ejecuta el último comando solo cuando lo hayas confirmado. Crea una rama nueva y deja tus archivos intactos.',
      docs: 'Documentación de git reflog',
    },
    questions: [
      ['¿Puedo recuperar una rama borrada?', 'Si Adar identifica el último commit de la rama, usa <i>Restore</i> junto a su nombre. Si hiciste commits con HEAD separado de una rama, crea una en el último commit que quieras conservar.'],
      ['¿Y si el commit no aparece?', 'Consulta <i>Every move</i> para ver los movimientos de la rama o de HEAD. Prueba <i>Look deeper…</i> para buscar objetos que aún estén en el disco. El reflog es local y sus entradas caducan. Si Git ya eliminó el objeto, busca en otro clon o en una copia de seguridad.'],
      ['¿Sirve para recuperar cambios sin commit?', 'El reflog registra movimientos de referencias y no guarda una copia de cada edición. Para cambios que nunca llegaron a un commit, revisa los stashes, el historial local del editor y las copias de seguridad.'],
    ],
    cta: 'Encuentra el commit <span class="serif">que te falta.</span>',
  },
  eu: {
    title: 'Nola berreskuratu galdutako Git commitak reflogarekin | Adar',
    description: 'Bilatu galdutako commitak reset egin edo adar bat ezabatu ondoren. Berrikusi fitxategiak Adarren eta berreskuratu lana uneko adarra mugitu gabe.',
    heading: 'Berreskuratu <span class="serif">galdutako commitak.</span>',
    intro: 'Reset egin ondoren, adarretik kanpo geratutako commitak diskoan egon daitezke oraindik. Git reflogak tokiko adarrek eta HEADek lehen zer commiti egiten zioten erreferentzia jasotzen du. Bilatu commita, egiaztatu fitxategiak eta sortu adar bat puntu horretan.',
    jump: 'Bilatu commita',
    alt: 'Adarrek zazpi commit multzokatu ditu, reset baten ondoren, adar bat ezabatzean eta HEAD adarretik askatuta geratzean galdutakoak. Hautatutako 56cfd96 commitak src/checkout.ts aldatu zuen.',
    caption: 'Reset batek hiru commit atzeratu du main adarra. 56cfd96 puntuan adar bat sortuta, hirurak berreskuratuko dituzu main mugitu gabe.',
    stepsTitle: 'Bilatu resetaren <span class="serif">aurreko commita.</span>',
    steps: [
      ['Ireki jatorrizko klona', 'Aldaketa egin zenuen ordenagailuan, aukeratu <i>Repository → Recover Lost Commits…</i>. Bilatu adarraren izena eta resetaren ordua <i>Lost commits</i> ikuspegian.', 'Recover Lost Commits…'],
      ['Egiaztatu fitxategiak', 'Hautatu commit bat eta begiratu mezua, egilea eta aldaketak. Adibidean, resetaren aurreko azken commitak <code>src/checkout.ts</code> aldatu zuen, asteburuetan gutxienez bi gau erreserbatu behar izateko.', 'Lost commits'],
      ['Sortu adarra', 'Egin eskuineko klik commit horretan, aukeratu <i>Create branch here…</i> eta eman <code>recovered/checkout</code> izena. Begiratu berreskuratutako historia grafoan zer bateratu erabaki aurretik.', 'Create branch here…'],
    ],
    related: ['worktrees', 'Berrikusi berreskuratutako adarra beste worktree batean'],
    terminal: {
      title: 'Nola irakurri <span class="serif">Git refloga.</span>',
      text: 'Bilatu resetaren azpiko lehen sarrera HEADen reflogean. Ordeztu <code>56cfd96</code> zure commitarekin bat datorren identifikatzaileaz eta aztertu aldaketak. Exekutatu azken komandoa commita egiaztatutakoan bakarrik. Adar berri bat sortuko du, fitxategiak ukitu gabe.',
      docs: 'git reflogen dokumentazioa',
    },
    questions: [
      ['Ezabatutako adar bat berreskura dezaket?', 'Adarrek azken commita aurkitzen badu, erabili izenaren ondoko <i>Restore</i> aukera. HEAD adarretik askatuta zegoela commitak egin bazenituen, sortu adar bat gorde nahi duzun azken commitean.'],
      ['Zer egin commita agertzen ez bada?', 'Ikusi adarraren edo HEADen mugimenduak <i>Every move</i> atalean. Probatu <i>Look deeper…</i> diskoan oraindik dauden objektuak bilatzeko. Refloga lokala da eta sarrerak iraungi egiten dira. Gitek objektua ezabatu badu, begiratu beste klon batean edo babeskopia batean.'],
      ['Commitik gabeko aldaketak ere berreskura daitezke?', 'Reflogak erreferentzien mugimenduak erregistratzen ditu. Ez du aldaketa bakoitzaren kopiarik gordetzen. Commitik egin ez bazenuen, begiratu stashak, editorearen tokiko historia eta babeskopiak.'],
    ],
    cta: 'Bilatu falta zaizun <span class="serif">commita.</span>',
  },
};

export const guides = { comparison, worktrees, recovery, githubDesktop, sourcetree, freeGit, linux, mac, win } satisfies Record<GuideKey, Record<Locale, Guide>>;

// Keep the commands in the visual terminal and in the text edition identical.
export const examples = {
  worktrees: { doc: 'git-worktree', commands: ['git worktree add -b fix/checkout ../checkout-fix main', 'git worktree list'] },
  recovery: { doc: 'git-reflog', commands: ['git reflog show HEAD', 'git show 56cfd96', 'git branch recovered/checkout 56cfd96'] },
};

export const plainText = (text: string) => text.replace(/<[^>]+>/g, '');
