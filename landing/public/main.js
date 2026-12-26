import { createSealer, parse } from './cipher.js';

/* Copiar un comando */
for (const button of document.querySelectorAll('[data-copy]')) {
  const label = button.querySelector('.label');
  const idle = label.textContent;
  let timer;
  button.hidden = false;
  button.addEventListener('click', async () => {
    const visible = [...button.closest('.command').querySelectorAll('code')].find((c) => c.offsetParent);
    try {
      await navigator.clipboard.writeText(visible.textContent.trim());
      label.textContent = 'Copiado';
      button.classList.add('done');
    } catch {
      getSelection().selectAllChildren(visible);
      label.textContent = 'Seleccionado';
    }
    clearTimeout(timer);
    timer = setTimeout(() => {
      label.textContent = idle;
      button.classList.remove('done');
    }, 2000);
  });
}

if (/Windows/.test(navigator.userAgent)) document.querySelector('#os-windows').checked = true;

/* Lo que ves tú y lo que guarda el servidor */
const input = document.querySelector('#demo-env');
const output = document.querySelector('#demo-blobs');
const MAX = 4;

function row(bytes, i) {
  const li = document.createElement('li');
  const meta = document.createElement('span');
  meta.textContent = `secreto ${i + 1}, versión 1, ${bytes.length} bytes`;
  const blob = document.createElement('code');
  blob.textContent = btoa(String.fromCharCode(...bytes));
  li.append(meta, blob);
  return li;
}

if (crypto.subtle) {
  const seal = await createSealer();
  let last = 0;
  const render = async () => {
    const turn = ++last;
    const blobs = await Promise.all(parse(input.value).slice(0, MAX).map(seal));
    if (turn !== last) return;
    if (blobs.length) output.replaceChildren(...blobs.map(row));
    else {
      const li = document.createElement('li');
      li.textContent = 'Nada que guardar. Escribe una línea como CLAVE=valor.';
      output.replaceChildren(li);
    }
  };
  input.readOnly = false;
  input.addEventListener('input', render);
  render();
}
