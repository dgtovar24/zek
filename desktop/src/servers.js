import { readFileSync, renameSync, writeFileSync } from 'node:fs';

/** Lo único que la app guarda en disco: las direcciones, la última usada primero. */
export class Servers {
  /** @param {string} file */
  constructor(file) {
    this.file = file;
    /** @type {string[]} */
    this.list = [];
    try {
      const v = JSON.parse(readFileSync(file, 'utf8'));
      if (Array.isArray(v)) this.list = v.filter((s) => typeof s === 'string');
    } catch {
      // Primera vez, o un archivo dañado: se empieza de cero.
    }
  }

  /** @param {string} origin */
  use(origin) {
    this.#save([origin, ...this.list.filter((s) => s !== origin)]);
  }

  /** @param {string} origin */
  forget(origin) {
    this.#save(this.list.filter((s) => s !== origin));
  }

  /** @param {string[]} list */
  #save(list) {
    this.list = list;
    writeFileSync(`${this.file}.tmp`, JSON.stringify(list), { mode: 0o600 });
    renameSync(`${this.file}.tmp`, this.file);
  }
}
