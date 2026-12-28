// Solo lo carga la pantalla de conexión. La página de Zek no tiene preload:
// aunque alguien ejecutara código en ella, no hay nada de la app que llamar.
const { contextBridge, ipcRenderer } = require('electron');

contextBridge.exposeInMainWorld('zek', {
  start: () => ipcRenderer.invoke('start'),
  connect: (/** @type {string} */ address) => ipcRenderer.invoke('connect', address),
  forget: (/** @type {string} */ origin) => ipcRenderer.invoke('forget', origin),
});
