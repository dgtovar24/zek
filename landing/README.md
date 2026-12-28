# Página y documentación de Zek

Web estática que presenta Zek, sirve su instalador y publica la documentación en `/docs/`. HTML, CSS y un poco de JavaScript. La única dependencia es `marked`, que convierte el Markdown al construir.

```sh
npm ci --ignore-scripts
npm run build                         # deja la página en dist/
python3 -m http.server -d dist 4173   # y ábrela en http://localhost:4173
npm test                              # prueba el instalador y los enlaces de la documentación
```

- **Documentación:** cada página es un archivo de `docs/` con `title` y `description`. Para añadir una, créala y ponla en `sections`, en `docs.mjs`: el menú, el buscador y los enlaces de anterior y siguiente salen de ahí. Los avisos se escriben `> [!NOTE]` y `> [!WARNING]`. Documenta solo lo que ya se puede usar, y actualízala en el mismo cambio que la función.
- **Aspecto:** sale de `public/tokens.css`, copia de `frontend/src/theme/tokens.css`. Si cambias uno, cambia el otro.
- **Dirección:** el comando de instalación usa el dominio de producción de Vercel. Si añades un dominio propio, vuelve a desplegar.
- **Aviso de «todavía no está publicada»:** al construir se comprueba si GitHub sirve la última versión sin iniciar sesión. Cuando el repositorio sea público y exista la versión, vuelve a desplegar: los avisos desaparecen, también en la documentación, y aparece el enlace a GitHub. `PUBLISHED=1 npm run build` enseña cómo queda.
- **Imagen para compartir:** `public/img/portada.png`, 1200 × 630.

Vercel publica esta carpeta (Root Directory: `landing`) con lo que dice `vercel.json`.
