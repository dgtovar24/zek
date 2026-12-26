# Página de Zek

Página estática que presenta Zek y sirve su instalador. Sin dependencias: HTML, CSS y un poco de JavaScript.

```sh
npm run build                         # deja la página en dist/
python3 -m http.server -d dist 4173   # y ábrela en http://localhost:4173
npm test                              # prueba public/install.sh
```

- **Aspecto:** sale de `public/tokens.css`, copia de `frontend/src/theme/tokens.css`. Si cambias uno, cambia el otro.
- **Dirección:** el comando de instalación usa el dominio de producción de Vercel. Si añades un dominio propio, vuelve a desplegar.
- **Aviso de «todavía no está publicada»:** al construir se comprueba si GitHub sirve la última versión sin iniciar sesión. Cuando el repositorio sea público y exista la versión, vuelve a desplegar: el aviso desaparece y aparece el enlace a GitHub. `PUBLISHED=1 npm run build` enseña cómo queda.
- **Imagen para compartir:** `public/img/portada.png`, 1200 × 630.

Vercel publica esta carpeta (Root Directory: `landing`) con lo que dice `vercel.json`.
