import type { Locale } from '../routes';

interface Practice {
  title: string;
  hint: string;
  items: string[];
  // A branch exercise has a correct set. A personal checklist just tracks progress.
  solution?: number[];
  result?: [tryAgain: string, success: string];
}

export const practice: Record<'cleanup' | 'aiReview', Record<Locale, Practice>> = {
  cleanup: {
    en: {
      title: 'Which branches are ready to remove?',
      hint: 'Select the local candidates for cleanup. The names are examples. Nothing here touches your repository.',
      items: ['fix/tax · Merged into main and unused', 'feat/cart · Squashed into main at the same tip, no later edits', 'fix/login · Remote gone, one unique local commit', 'release/2 · Kept by the team'],
      solution: [0, 1],
      result: ['Check that each selected branch was integrated and is no longer needed. Look for both kinds of merge.', 'Only fix/tax and feat/cart are candidates. Keep fix/login for its local work and release/2 for the team. Check each target before deleting a real branch.'],
    },
    es: {
      title: '¿Qué ramas están listas para borrar?',
      hint: 'Selecciona las candidatas locales a la limpieza. Son ejemplos. Este ejercicio no toca tu repositorio.',
      items: ['fix/tax · Integrada en main y en desuso', 'feat/cart · Squash en main con el mismo último commit de la PR, sin cambios posteriores', 'fix/login · Remoto eliminado y un commit local exclusivo', 'release/2 · Reservada por el equipo'],
      solution: [0, 1],
      result: ['Revisa si cada rama seleccionada se integró y ya no hace falta. Busca las dos formas de integración.', 'Solo fix/tax y feat/cart son candidatas. Conserva fix/login por su trabajo local y release/2 por el equipo. Verifica cada destino antes de borrar una rama real.'],
    },
    eu: {
      title: 'Zein adar ezaba daitezke?',
      hint: 'Hautatu garbitzeko tokiko hautagaiak. Adibideak dira. Ariketa honek ez du zure biltegia aldatzen.',
      items: ['fix/tax · Main adarrean bateratua eta erabili gabe', 'feat/cart · Squash bidez main adarrean, PRaren azken commit berarekin eta geroko aldaketarik gabe', 'fix/login · Urrunekoa ezabatuta eta tokiko commit bakarra beste inon gabe', 'release/2 · Taldeak gordetakoa'],
      solution: [0, 1],
      result: ['Egiaztatu hautatutako adarrak integratuta daudela eta ez direla behar. Bilatu bi integrazio motak.', 'Hautagaiak fix/tax eta feat/cart dira. Mantendu fix/login tokiko lanagatik eta release/2 taldeagatik. Egiaztatu helburu bakoitza benetako adarra ezabatu aurretik.'],
    },
  },
  aiReview: {
    en: {
      title: 'Before accepting an agent’s work',
      hint: 'Check each item against the actual change. Your selections last for this page only.',
      items: ['The branch, base and files match the task.', 'The old behavior fails the regression test and the fix passes it.', 'I checked new files, dependencies, permissions and secrets.', 'I reviewed the final patch after the last agent edit.', 'Only the intended changes are staged.'],
    },
    es: {
      title: 'Antes de aceptar el trabajo del agente',
      hint: 'Comprueba cada punto en el cambio real. Las marcas solo duran en esta página.',
      items: ['La rama, la base y los archivos corresponden a la tarea.', 'La prueba de regresión falla antes del arreglo y pasa después.', 'He revisado archivos nuevos, dependencias, permisos y secretos.', 'He leído el parche final tras la última edición del agente.', 'Solo están preparados los cambios previstos.'],
    },
    eu: {
      title: 'Agentearen lana onartu aurretik',
      hint: 'Egiaztatu puntu bakoitza benetako aldaketarekin. Markak orri honetarako bakarrik dira.',
      items: ['Adarra, oinarria eta fitxategiak atazari dagozkio.', 'Erregresio-probak huts egiten du aurretik eta ondo dabil konponketaren ondoren.', 'Fitxategi berriak, mendekotasunak, baimenak eta sekretuak begiratu ditut.', 'Agentearen azken edizioaren ondoren azken adabakia irakurri dut.', 'Aurreikusitako aldaketak bakarrik daude prestatuta.'],
    },
  },
};
