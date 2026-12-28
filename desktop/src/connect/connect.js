/** @type {{ start(): Promise<{ servers: string[], address: string, error: string }>, connect(address: string): Promise<string | null>, forget(origin: string): Promise<string[]> }} */
const zek = /** @type {any} */ (window).zek;

/** @template {Element} T @param {string} s @param {new () => T} type @returns {T} */
function find(s, type) {
  const e = document.querySelector(s);
  if (!(e instanceof type)) throw new Error(`Falta ${s}`);
  return e;
}
const form = find('form', HTMLFormElement);
const input = find('#address', HTMLInputElement);
const alert = find('#error', HTMLElement);
const submit = find('button[type=submit]', HTMLButtonElement);
const section = find('section', HTMLElement);
const list = find('ul', HTMLUListElement);

/** @param {string | null} error */
function show(error) {
  alert.textContent = error;
  alert.hidden = !error;
  input.setAttribute('aria-invalid', String(!!error));
}

/** @param {string} address */
async function connect(address) {
  show(null);
  for (const b of document.querySelectorAll('button')) b.disabled = true;
  submit.textContent = 'Conectando…';
  const error = await zek.connect(address);
  if (!error) return; // la ventana del servidor sustituye a esta
  for (const b of document.querySelectorAll('button')) b.disabled = false;
  submit.textContent = 'Conectar';
  show(error);
  input.focus();
}

/** @param {string[]} servers */
function draw(servers) {
  section.hidden = servers.length === 0;
  list.replaceChildren(
    ...servers.map((origin) => {
      const name = origin.replace(/^https:\/\//, '');
      const open = document.createElement('button');
      open.className = 'open';
      open.textContent = name;
      open.addEventListener('click', () => {
        input.value = name;
        void connect(origin);
      });
      const forget = document.createElement('button');
      forget.className = 'forget';
      forget.textContent = 'Olvidar';
      forget.setAttribute('aria-label', `Olvidar ${name}`);
      forget.addEventListener('click', async () => draw(await zek.forget(origin)));
      const li = document.createElement('li');
      li.append(open, forget);
      return li;
    }),
  );
}

form.addEventListener('submit', (e) => {
  e.preventDefault();
  void connect(input.value);
});

const start = await zek.start();
input.value = start.address.replace(/^https:\/\//, '');
show(start.error || null);
draw(start.servers);
