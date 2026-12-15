// A simulation only. Do not execute code, store answers or include them in analytics.
for (const demo of document.querySelectorAll<HTMLElement>('[data-demo]')) {
  const page = demo.dataset.demo;
  const all = <T extends HTMLElement = HTMLElement>(query: string) => [...demo.querySelectorAll<T>(query)];
  const inputs = all<HTMLInputElement>('input');
  const options = all<HTMLButtonElement>('[data-option]');
  const area = demo.querySelector('textarea');
  const rules: string[] = JSON.parse(demo.querySelector<HTMLElement>('[data-rules]')?.dataset.rules || '[]');
  const complete = () => document.dispatchEvent(new Event('guide:complete'));

  function showTests(results: boolean[]) {
    all('.demo-tests div').forEach((row, i) => {
      row.hidden = !results.length;
      row.querySelector<HTMLElement>('[data-pass]')!.hidden = !results[i];
      row.querySelector<HTMLElement>('[data-fail]')!.hidden = !!results[i];
    });
    all('[data-unknown]').forEach(p => p.hidden = !!results.length);
    if (results.length && results.every(Boolean) && page === 'conflicts') complete();
  }

  function showOption(index: number) {
    options.forEach((b, i) => b.setAttribute('aria-pressed', String(i === index)));
    all('[data-pane]').forEach((pane, i) => pane.hidden = i !== index);
    if (page === 'aiReview') showTests([index === 1, true, true]);
    if (area) {
      // Only the three fixed expressions have known outcomes.
      showTests(index === -1 ? [] : [index !== 1, true, index !== 0, true]);
    }
  }

  function refresh() {
    if (page === 'undo') {
      const [shared, message, keep] = all<HTMLFieldSetElement>('fieldset');
      const value = (el: HTMLElement) => el.querySelector<HTMLInputElement>('input:checked')?.value;
      message.hidden = value(shared) !== '1';
      keep.hidden = message.hidden || value(message) !== '1';
      const result = value(shared) === '0' ? 2 : !message.hidden && value(message) === '0' ? 3 :
        !keep.hidden && value(keep) !== undefined ? Number(value(keep)) : -1;
      all('[data-choice]').forEach((box, i) => box.hidden = result !== i);
      if (result !== -1) complete();
    }
    if (page === 'partial') {
      const [remove, log, add] = inputs.map(el => el.checked);
      const lines = [!remove && 'return nights > 2', log && 'console.log(nights)', add && 'return nights >= 2'];
      demo.querySelector('[data-staged]')!.textContent = ['function acceptsStay(nights) {', ...lines.filter(Boolean).map(s => '  ' + s), '}'].join('\n');
      const ok = remove && !log && add;
      all('[data-ok]')[0].hidden = !ok;
      all('[data-retry-stage]')[0].hidden = ok;
      if (ok) complete();
    }
    if (page === 'history') {
      const query = inputs[0].value.trim().toLowerCase();
      // Allow the guide’s .* wildcard within a line without evaluating arbitrary regular expressions.
      const parts = query.split('.*');
      const match = (line: string) => {
        let start = 0;
        return parts.every(part => {
          const index = line.indexOf(part, start);
          start = index + part.length;
          return index >= 0;
        });
      };
      const matches = all('.demo-match');
      matches.forEach(row => row.hidden = !row.querySelector('pre')!.textContent.toLowerCase().split('\n').some(match));
      all('[data-none]')[0].hidden = matches.some(row => !row.hidden);
    }
    if (area) {
      const normalize = (s: string) => s.trim().replace(/;$/, '').replace(/\s+/g, ' ');
      showOption(rules.findIndex(rule => rule === normalize(area.value)));
    }
  }

  function phase(index: number) {
    const states = [[0, 0, 0], [1, 2, 3], [3, 1, 3], [3, 3, 3]][index];
    all('.demo-jobs > div').forEach((row, i) => {
      row.querySelectorAll<HTMLElement>('[data-state]').forEach((label, j) => label.hidden = states[i] !== j);
    });
    all('[data-phase]').forEach((b, i) => b.hidden = index !== i);
    if (index === 3) complete();
  }

  function reset() {
    inputs.forEach(input => { input.checked = false; input.value = input.defaultValue; });
    if (area) area.value = rules[0];
    if (page === 'parallel') phase(0);
    if (options.length) showOption(0);
    refresh();
  }

  options.forEach((button, index) => button.addEventListener('click', () => {
    if (area) area.value = rules[index];
    showOption(index);
  }));
  all('[data-phase]').forEach((b, i, buttons) => b.addEventListener('click', () => {
    phase(i + 1);
    (buttons[i + 1] ?? all('[data-reset]')[0]).focus({ preventScroll: true });
  }));
  demo.addEventListener('input', refresh);
  demo.querySelector('[data-reset]')?.addEventListener('click', reset);
  reset();
  demo.hidden = false;
}
