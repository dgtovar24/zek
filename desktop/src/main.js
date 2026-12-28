import { join } from 'node:path';
import { app, BrowserWindow, ipcMain, Menu, nativeTheme, powerMonitor, protocol, session } from 'electron';
import { parseAddress } from './address.js';
import { API_VERSION } from './generated.js';
import { fromApp, probe, respond } from './responses.js';
import { Servers } from './servers.js';

const root = join(import.meta.dirname, '..');
const connectUrl = 'zek-app://connect/';

app.enableSandbox();
protocol.registerSchemesAsPrivileged([{ scheme: 'zek-app', privileges: { standard: true, secure: true } }]);

// Con el puerto de depuración, cualquier programa del equipo leería la bóveda.
const debugged = ['remote-debugging-port', 'remote-debugging-pipe'].some((s) => app.commandLine.hasSwitch(s));
if (app.isPackaged && debugged) app.exit(1);
if (!app.requestSingleInstanceLock()) app.exit(0);

/** @type {Servers} */
let servers;
/** @type {BrowserWindow | null} */
let window = null;
/** Servidor abierto, o null en la pantalla de conexión. @type {string | null} */
let current = null;
/** Cierra en el servidor la sesión de la ventana abierta. @type {(() => Promise<void>) | null} */
let signOut = null;
/** Lo que la pantalla de conexión debe contar al abrirse. */
let notice = { address: '', error: '' };

/** @param {Electron.WebPreferences} prefs */
function replaceWindow(prefs) {
  const old = window;
  const next = new BrowserWindow({
    ...(old ? old.getBounds() : { width: 1280, height: 840 }),
    minWidth: 380,
    minHeight: 520,
    show: false,
    title: 'Zek',
    backgroundColor: nativeTheme.shouldUseDarkColors ? '#0e1415' : '#f4fafb',
    webPreferences: { ...prefs, sandbox: true, contextIsolation: true, nodeIntegration: false, spellcheck: false, devTools: !app.isPackaged },
  });
  window = next;
  next.once('ready-to-show', () => {
    next.show();
    old?.destroy();
  });
  next.on('closed', () => {
    if (window === next) window = null;
  });
  return next;
}

/** @param {{ address?: string, error?: string }} [why] */
function openConnect({ address = '', error = '' } = {}) {
  current = null;
  void leave();
  notice = { address, error };
  const s = session.fromPartition('connect');
  if (!s.protocol.isProtocolHandled('zek-app')) {
    s.protocol.handle('zek-app', (r) => fromApp(join(root, 'connect'), new URL(r.url).pathname));
  }
  s.setPermissionRequestHandler((_wc, _permission, done) => done(false));
  void replaceWindow({ partition: 'connect', preload: join(root, 'src/preload.cjs') }).loadURL(connectUrl);
  updateMenu();
}

/** @param {string} origin @param {string} path */
function openServer(origin, path) {
  void leave();
  current = origin;
  servers.use(origin);
  // Sin «persist:», todo vive en memoria: ni cookies ni caché llegan al disco.
  // Una partición nueva cada vez deja atrás la sesión anterior.
  const partition = `server-${Date.now()}`;
  const s = session.fromPartition(partition, { cache: false });
  const agent = s.getUserAgent().replace(/ (zek-desktop|Zek|Electron)\/\S+/gi, '');
  s.setUserAgent(`${agent} Zek-Desktop/${app.getVersion()}`);

  /** @type {typeof fetch} */
  const send = (url, init) => /** @type {any} */ (s.fetch(String(url), /** @type {any} */ ({ ...init, bypassCustomProtocolHandlers: true })));
  signOut = async () => {
    const options = { headers: { Origin: origin }, redirect: /** @type {const} */ ('error'), signal: AbortSignal.timeout(2000) };
    const me = await send(`${origin}/api/v1/me`, options);
    if (!me.ok) return;
    const { csrf } = /** @type {{ csrf: string }} */ (await me.json());
    await send(`${origin}/api/v1/auth/logout`, { ...options, method: 'POST', headers: { ...options.headers, 'X-CSRF-Token': csrf } });
  };
  const handler = (/** @type {Request} */ r) => respond({ origin, web: join(root, 'web'), send }, r);
  s.protocol.handle('https', handler);
  s.protocol.handle('http', handler);

  const allowed = new Set(['clipboard-read', 'clipboard-sanitized-write']);
  s.setPermissionRequestHandler((_wc, permission, done, details) => done(allowed.has(permission) && sameOrigin(details.requestingUrl, origin)));
  s.setPermissionCheckHandler((_wc, permission, from) => allowed.has(permission) && sameOrigin(from, origin));
  // Solo se guardan archivos que ha creado la propia página: Recovery Kit, .env, auditoría.
  s.on('will-download', (event, item) => {
    if (!item.getURL().startsWith(`blob:${origin}/`)) event.preventDefault();
  });

  // Las passkeys necesitan un permiso que Apple solo da a apps firmadas y
  // ligadas al dominio, y aquí el dominio es de cada empresa.
  void replaceWindow({ partition, disableBlinkFeatures: 'WebAuth' }).loadURL(origin + path);
  updateMenu();
}

/** La sesión solo vive en la memoria de la app: al salir, tampoco debe quedar abierta en el servidor. */
async function leave() {
  const end = signOut;
  signOut = null;
  await end?.().catch(() => undefined); // sin conexión caducará sola
}

/** @param {string | undefined} url @param {string} origin */
function sameOrigin(url, origin) {
  try {
    return new URL(url ?? '').origin === origin;
  } catch {
    return false;
  }
}

/**
 * Comprueba el servidor antes de abrirlo. Devuelve el error, o null si se abrió.
 * @param {string} text
 */
async function connect(text) {
  try {
    const { origin, path } = parseAddress(text);
    const s = session.fromPartition('probe', { cache: false });
    const error = await probe(origin, API_VERSION, /** @type {any} */ (s.fetch.bind(s)));
    if (!error) openServer(origin, path);
    return error;
  } catch (e) {
    return e instanceof Error ? e.message : String(e);
  }
}

/** @param {string} channel @param {(arg: any) => unknown} fn */
function handle(channel, fn) {
  ipcMain.handle(channel, (event, arg) => {
    if (event.senderFrame?.url !== connectUrl || (arg !== undefined && typeof arg !== 'string')) throw new Error('Petición no permitida.');
    return fn(arg);
  });
}
handle('start', () => ({ servers: servers.list, ...notice }));
handle('connect', connect);
handle('forget', (origin) => {
  servers.forget(origin);
  return servers.list;
});

/** Usa el mismo aviso con el que la web bloquea todas sus pestañas. */
function lock() {
  if (!current) return;
  void window?.webContents.executeJavaScript("{ const c = new BroadcastChannel('zek'); c.postMessage('lock'); c.close(); }").catch(() => undefined);
}

function updateMenu() {
  const mac = process.platform === 'darwin';
  /** @type {Electron.MenuItemConstructorOptions[]} */
  const zek = [
    { label: 'Bloquear bóveda', accelerator: 'CmdOrCtrl+L', enabled: !!current, click: lock },
    { label: 'Cambiar de servidor…', accelerator: 'CmdOrCtrl+Shift+O', enabled: !!current, click: () => openConnect() },
    { type: 'separator' },
  ];
  Menu.setApplicationMenu(
    Menu.buildFromTemplate([
      {
        label: 'Zek',
        submenu: [
          { role: 'about', label: 'Acerca de Zek' },
          { type: 'separator' },
          ...zek,
          ...(mac ? /** @type {Electron.MenuItemConstructorOptions[]} */ ([
            { role: 'hide', label: 'Ocultar Zek' },
            { role: 'hideOthers', label: 'Ocultar otros' },
            { role: 'unhide', label: 'Mostrar todo' },
            { type: 'separator' },
          ]) : []),
          { role: 'quit', label: 'Salir de Zek' },
        ],
      },
      {
        label: 'Edición',
        submenu: [
          { role: 'undo', label: 'Deshacer' },
          { role: 'redo', label: 'Rehacer' },
          { type: 'separator' },
          { role: 'cut', label: 'Cortar' },
          { role: 'copy', label: 'Copiar' },
          { role: 'paste', label: 'Pegar' },
          { role: 'selectAll', label: 'Seleccionar todo' },
        ],
      },
      {
        label: 'Visualización',
        submenu: [
          { role: 'resetZoom', label: 'Tamaño real' },
          { role: 'zoomIn', label: 'Ampliar' },
          { role: 'zoomOut', label: 'Reducir' },
          { type: 'separator' },
          { role: 'togglefullscreen', label: 'Pantalla completa' },
        ],
      },
      {
        role: 'window',
        label: 'Ventana',
        submenu: [
          { role: 'minimize', label: 'Minimizar' },
          { role: 'close', label: 'Cerrar' },
        ],
      },
    ]),
  );
}

app.on('session-created', (s) => {
  s.setSSLConfig({ minVersion: 'tls1.3' });
  // El corrector de Chromium descarga diccionarios de Internet.
  s.setSpellCheckerEnabled(false);
  if (process.platform !== 'darwin') s.setSpellCheckerLanguages([]); // macOS usa el suyo
});

app.on('web-contents-created', (_event, contents) => {
  const stay = (/** @type {{ url: string, preventDefault: () => void }} */ e) => {
    const inside = current ? sameOrigin(e.url, current) && !new URL(e.url).pathname.startsWith('/api') : e.url === connectUrl;
    if (!inside) e.preventDefault();
  };
  contents.on('will-navigate', stay);
  contents.on('will-frame-navigate', stay);
  contents.on('will-attach-webview', (e) => e.preventDefault());
  contents.setWindowOpenHandler(() => ({ action: 'deny' }));
});

async function open() {
  const last = servers.list[0];
  if (!last) return openConnect();
  const error = await connect(last);
  if (error) openConnect({ address: last, error });
}

app.on('second-instance', () => {
  if (window?.isMinimized()) window.restore();
  window?.focus();
});
app.on('activate', () => {
  if (!window) void open();
});
app.on('window-all-closed', () => {
  current = null;
  if (process.platform !== 'darwin') return app.quit();
  void leave();
  updateMenu();
});
app.on('will-quit', (e) => {
  if (!signOut) return;
  e.preventDefault();
  void leave().then(() => app.quit());
});

// Sin «await» aquí: Electron no está listo hasta que este módulo termina.
void app.whenReady().then(() => {
  servers = new Servers(join(app.getPath('userData'), 'servers.json'));
  app.setAboutPanelOptions({ applicationName: 'Zek', applicationVersion: app.getVersion(), version: '', copyright: 'Licencia MIT' });
  powerMonitor.on('lock-screen', lock);
  powerMonitor.on('suspend', lock);
  return open();
});
