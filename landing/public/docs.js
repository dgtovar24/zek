/* Copiar un bloque de código */
for (const button of document.querySelectorAll('[data-copy]')) {
  let timer;
  button.hidden = false;
  button.addEventListener('click', async () => {
    const code = button.parentElement.querySelector('code');
    try {
      await navigator.clipboard.writeText(code.textContent);
      button.classList.add('done');
      button.ariaLabel = 'Copiado';
    } catch {
      getSelection().selectAllChildren(code);
      button.ariaLabel = 'Seleccionado';
    }
    clearTimeout(timer);
    timer = setTimeout(() => {
      button.classList.remove('done');
      button.ariaLabel = 'Copiar';
    }, 2000);
  });
}

/* El índice recuerda por dónde ibas: enseña la página actual */
const side = document.querySelector('#indice');
const showCurrent = () => {
  const link = side.querySelector('[aria-current]');
  if (link) side.scrollTop = link.offsetTop - side.clientHeight / 2;
};
showCurrent();
side.addEventListener('toggle', showCurrent);

/* Señala el apartado que se está leyendo */
const links = new Map([...document.querySelectorAll('.toc a')].map((a) => [decodeURIComponent(a.hash.slice(1)), a]));
const headings = [...links.keys()].map((id) => document.getElementById(id));
if (headings.length) {
  let queued = false;
  const update = () => {
    queued = false;
    const end = innerHeight + scrollY >= document.documentElement.scrollHeight - 2;
    const now = end ? headings.at(-1) : headings.findLast((h) => h.getBoundingClientRect().top < 140);
    for (const [id, a] of links) {
      if (id === now?.id) a.setAttribute('aria-current', 'true');
      else a.removeAttribute('aria-current');
    }
  };
  addEventListener('scroll', () => {
    if (!queued) requestAnimationFrame(update);
    queued = true;
  }, { passive: true });
  update();
}

/* Buscador. El índice se descarga la primera vez que se abre. */
const dialog = document.querySelector('#buscador');
const input = dialog.querySelector('input');
const list = dialog.querySelector('ul');
const status = dialog.querySelector('.status');
const opener = document.querySelector('#abrir-buscador');
const fold = (s) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
let index;

async function load() {
  if (index) return;
  try {
    const { default: entries } = await import('/docs/buscador.js');
    // NFC deja cada letra con tilde en un carácter, así las posiciones coinciden.
    index = entries.map((e) => ({ ...e, text: e.text.normalize('NFC'), inPage: fold(e.page), inTitle: fold(e.title), inText: fold(e.text) }));
    search();
  } catch {
    status.textContent = 'No se ha podido cargar el buscador. Recarga la página.';
  }
}

/** Todas las palabras tienen que aparecer. Pesa más el título que el texto. */
function score(entry, words) {
  let total = 0;
  for (const w of words) {
    const s = (entry.inTitle.includes(w) ? 10 : 0) + (entry.inPage.includes(w) ? (entry.title ? 3 : 12) : 0) + (entry.inText.includes(w) ? 1 : 0);
    if (!s) return 0;
    total += s;
  }
  return total;
}

function excerpt(entry, words) {
  const span = document.createElement('span');
  const word = words.find((w) => entry.inText.includes(w));
  const at = word ? entry.inText.indexOf(word) : 0;
  // Empieza en una palabra entera, unos 32 caracteres antes.
  const from = at > 32 ? entry.text.indexOf(' ', at - 32) + 1 : 0;
  if (!word) span.textContent = entry.text.slice(0, 160);
  else {
    const hit = document.createElement('mark');
    hit.textContent = entry.text.slice(at, at + word.length);
    span.append((from ? '…' : '') + entry.text.slice(from, at), hit, entry.text.slice(at + word.length, at + 160));
  }
  return span;
}

function search() {
  const words = fold(input.value).split(/\s+/).filter(Boolean);
  if (!index || !words.length) {
    list.replaceChildren();
    status.textContent = '';
    return;
  }
  const found = index
    .map((entry) => ({ entry, points: score(entry, words) }))
    .filter((r) => r.points)
    .sort((a, b) => b.points - a.points)
    .slice(0, 12);
  list.replaceChildren(...found.map(({ entry }) => {
    const a = document.createElement('a');
    a.href = entry.url;
    const title = document.createElement('strong');
    title.textContent = entry.title ? `${entry.page}: ${entry.title}` : entry.page;
    a.append(title, excerpt(entry, words));
    const li = document.createElement('li');
    li.append(a);
    return li;
  }));
  list.scrollTop = 0;
  status.textContent = found.length ? '' : 'Nada coincide. Prueba con otra palabra.';
}

function open() {
  if (dialog.open) return;
  if (side.matches(':popover-open')) side.hidePopover();
  dialog.showModal();
  input.select();
  load();
}

opener.hidden = false;
opener.querySelector('kbd').textContent = /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘ K' : 'Ctrl K';
opener.addEventListener('click', open);
input.addEventListener('input', search);
addEventListener('keydown', (e) => {
  if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'k') {
    e.preventDefault();
    open();
  }
});
dialog.addEventListener('keydown', (e) => {
  const results = [...list.querySelectorAll('a')];
  const at = results.indexOf(document.activeElement);
  if (e.key === 'Enter' && document.activeElement === input) {
    e.preventDefault();
    results[0]?.click();
  } else if (e.key === 'ArrowDown' && results.length) {
    e.preventDefault();
    results[Math.min(at + 1, results.length - 1)].focus();
  } else if (e.key === 'ArrowUp' && at >= 0) {
    e.preventDefault();
    (results[at - 1] ?? input).focus();
  }
});
dialog.addEventListener('click', (e) => {
  // Fuera del cuadro, o al elegir un resultado de esta misma página.
  if (e.target === dialog || e.target.closest('li a')) dialog.close();
});
