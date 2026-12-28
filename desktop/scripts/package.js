// Empaqueta la app para macOS y Linux y la deja en release/. Funciona entera
// en Linux: la firma de macOS la pone rcodesign.
// Uso: node scripts/package.js [versión] [plataforma/arquitectura…]
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { chmodSync, cpSync, existsSync, mkdirSync, readFileSync, renameSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join } from 'node:path';
import { flipFuses, FuseV1Options, FuseVersion } from '@electron/fuses';
import { packager } from '@electron/packager';

const desktop = join(import.meta.dirname, '..');
const version = process.argv[2] ?? JSON.parse(readFileSync(join(desktop, 'package.json'), 'utf8')).version;
const targets = process.argv.length > 3 ? process.argv.slice(3) : ['darwin/arm64', 'darwin/x64', 'linux/x64'];
const release = join(desktop, '../release');
const run = (/** @type {string} */ cmd, /** @type {string[]} */ args, cwd = desktop) => execFileSync(cmd, args, { cwd, stdio: ['ignore', 'ignore', 'pipe'] });

execFileSync(process.execPath, [join(import.meta.dirname, 'build.js'), version], { stdio: 'inherit' });
mkdirSync(release, { recursive: true });

for (const target of targets) {
  const [platform = '', arch = ''] = target.split('/');
  const [dir = ''] = await packager({
    dir: join(desktop, 'build/app'),
    out: join(desktop, 'out'),
    overwrite: true,
    quiet: true,
    platform: /** @type {any} */ (platform),
    arch: /** @type {any} */ (arch),
    electronVersion: JSON.parse(readFileSync(join(desktop, 'node_modules/electron/package.json'), 'utf8')).version,
    // Los resúmenes vienen en el paquete de npm, que package-lock.json fija.
    download: { checksums: createRequire(import.meta.url)('electron/checksums.json') },
    asar: true,
    prune: false,
    name: platform === 'linux' ? 'zek-desktop' : 'Zek',
    icon: join(desktop, 'icons/zek'),
    appBundleId: 'io.github.dgtovar24.zek',
    appCategoryType: 'public.app-category.developer-tools',
    darwinDarkModeSupport: true,
  });
  const name = `zek_desktop_${platform}_${arch === 'x64' ? 'amd64' : arch}`;
  const program = platform === 'darwin' ? 'Zek.app' : 'zek-desktop';

  // Interruptores del propio binario: nadie puede usar la app como intérprete
  // de Node, depurarla ni cambiarle el código sin que deje de arrancar.
  await flipFuses(join(dir, program), {
    version: FuseVersion.V1,
    strictlyRequireAllFuses: true,
    [FuseV1Options.RunAsNode]: false,
    [FuseV1Options.EnableCookieEncryption]: true,
    [FuseV1Options.EnableNodeOptionsEnvironmentVariable]: false,
    [FuseV1Options.EnableNodeCliInspectArguments]: false,
    [FuseV1Options.EnableEmbeddedAsarIntegrityValidation]: true,
    [FuseV1Options.OnlyLoadAppFromAsar]: true,
    [FuseV1Options.LoadBrowserProcessSpecificV8Snapshot]: false,
    [FuseV1Options.GrantFileProtocolExtraPrivileges]: false,
    [FuseV1Options.WasmTrapHandlers]: true,
  });

  run('chmod', ['-R', 'u=rwX,go=rX', dir]);
  if (platform === 'darwin') {
    // Firma sin identidad: los Mac con chip de Apple no abren nada sin firmar.
    // No sustituye a la de una cuenta de desarrollador de Apple.
    run(await rcodesign(), ['sign', join(dir, program)]);
    rmSync(join(release, `${name}.zip`), { force: true });
    run('zip', ['-qryX', join(release, `${name}.zip`), program], dir);
  } else {
    cpSync(join(desktop, 'icons/zek.png'), join(dir, 'zek.png'));
    const top = join(desktop, 'out', name);
    rmSync(top, { recursive: true, force: true });
    renameSync(dir, top);
    run('tar', ['--sort=name', '--owner=0', '--group=0', '--numeric-owner', '-czf', join(release, `${name}.tar.gz`), name], join(desktop, 'out'));
  }
  console.log(`release/${name}`);
}

/** Descarga rcodesign una vez y comprueba su resumen. */
async function rcodesign() {
  const [platform, sum] = ['x86_64-unknown-linux-musl', 'dbe85cedd8ee4217b64e9a0e4c2aef92ab8bcaaa41f20bde99781ff02e600002'];
  const folder = `apple-codesign-0.29.0-${platform}`;
  const bin = join(desktop, 'build', folder, 'rcodesign');
  if (existsSync(bin)) return bin;
  if (process.platform !== 'linux' || process.arch !== 'x64') throw new Error('El paquete de macOS se crea en Linux x64.');
  const tar = join(desktop, 'build/rcodesign.tar.gz');
  run('curl', ['-fsSL', '-o', tar, `https://github.com/indygreg/apple-platform-rs/releases/download/apple-codesign%2F0.29.0/${folder}.tar.gz`]);
  if (createHash('sha256').update(readFileSync(tar)).digest('hex') !== sum) throw new Error('rcodesign no coincide con el resumen esperado.');
  run('tar', ['-xzf', tar, '-C', join(desktop, 'build')]);
  chmodSync(bin, 0o755);
  return bin;
}
