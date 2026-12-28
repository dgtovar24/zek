// Prepara build/app, lo que ejecuta Electron: el código de src/ tal cual, más
// la web ya compilada. Uso: node scripts/build.js [versión]
import { cpSync, existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

const desktop = join(import.meta.dirname, '..');
const web = join(desktop, '../frontend');
const out = join(desktop, 'build/app');
if (!existsSync(join(web, 'dist/index.html'))) throw new Error('Falta frontend/dist: ejecuta antes «npm run build» en frontend/.');

// La versión de la API tiene un solo dueño, el servidor.
const api = /^const apiVersion = (\d+)$/m.exec(readFileSync(join(desktop, '../backend/internal/http/version.go'), 'utf8'))?.[1];
if (!api) throw new Error('No se encontró apiVersion en backend/internal/http/version.go.');

rmSync(out, { recursive: true, force: true });
mkdirSync(join(out, 'connect/fonts'), { recursive: true });
cpSync(join(desktop, 'src'), join(out, 'src'), { recursive: true, filter: (f) => f !== join(desktop, 'src/connect') });
cpSync(join(desktop, 'src/connect'), join(out, 'connect'), { recursive: true });
cpSync(join(web, 'dist'), join(out, 'web'), { recursive: true });
for (const f of ['tokens.css', 'base.css']) cpSync(join(web, 'src/theme', f), join(out, 'connect', f));
cpSync(join(web, 'public/icon.svg'), join(out, 'connect/icon.svg'));
const font = join(web, 'node_modules/@fontsource-variable/roboto-flex');
cpSync(join(font, 'index.css'), join(out, 'connect/fonts/index.css'));
cpSync(join(font, 'files'), join(out, 'connect/fonts/files'), { recursive: true, filter: (f) => !f.includes('.') || /wght-normal\.woff2$/.test(f) });
writeFileSync(join(out, 'src/generated.js'), `export const API_VERSION = ${api};\n`);

const { name, productName, version, description, author, license, type, main } = JSON.parse(readFileSync(join(desktop, 'package.json'), 'utf8'));
writeFileSync(join(out, 'package.json'), JSON.stringify({ name, productName, version: process.argv[2] ?? version, description, author, license, type, main }, null, 2));
