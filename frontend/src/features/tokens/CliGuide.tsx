import { Alert, Box, Stack, Tab, Tabs, Typography } from '@mui/material';
import { useState } from 'react';
import { CodeBlock, Section } from '../../shared/ui/basics';
import { useProjectContext } from '../projects/ProjectLayout';
import { docker, github, gitlab, init, install, login, run } from './snippets';

const templates = [
  { id: 'github', name: 'GitHub Actions', file: '.github/workflows/deploy.yml', code: github },
  { id: 'gitlab', name: 'GitLab CI', file: '.gitlab-ci.yml', code: gitlab },
  { id: 'docker', name: 'Docker', file: 'Dockerfile', code: docker },
];

export function CliGuide() {
  const project = useProjectContext();
  const slug = project.environments[0]?.slug ?? 'dev';
  const [chosen, setChosen] = useState('github');
  const t = templates.find((x) => x.id === chosen);
  return (
    <>
      <Section title="Instala la CLI" description="Un único programa, sin dependencias. Comprueba la firma si lo descargas de la página de versiones.">
        <CodeBlock label="Instalación en Linux" code={install.linux} />
        <CodeBlock label="Instalación con Go" code={install.go} />
      </Section>
      <Section title="Conecta este proyecto" description={`Al inicializar, elige ${project.name}. Se crea un archivo .zek.json sin secretos que puedes subir al repositorio.`}>
        <CodeBlock label="Inicio de sesión" code={login()} />
        <CodeBlock label="Inicialización" code={init} />
      </Section>
      <Section title="Ejecuta tu aplicación" description="Los secretos se descifran en tu equipo y pasan al proceso como variables de entorno. No se escriben en disco.">
        <CodeBlock label="Ejecución" code={run(slug)} />
        <CodeBlock label="Consulta y cambios" code={`zek secrets list --env ${slug}\nzek secrets get DATABASE_URL --env ${slug}\nzek secrets set DATABASE_URL --env ${slug}`} />
      </Section>
      <Section title="Valores solo para ti" description="Sustituyen a los del equipo cuando ejecutas algo con tu cuenta. Nadie más puede verlos.">
        <CodeBlock label="Valor personal" code={`zek secrets set DATABASE_URL --personal --env ${slug}`} />
      </Section>
      <Section title="Que ningún secreto acabe en git" description="Busca los valores de este proyecto en lo que vas a confirmar. El código no sale de tu equipo.">
        <CodeBlock label="Revisión de secretos" code={'zek scan                 # lo preparado con git add\nzek scan --install-hook  # en cada commit'} />
      </Section>
      <Section title="CI/CD y servidores" description="Usan un Service Token en lugar de tu contraseña.">
        <Tabs value={chosen} onChange={(_, v: string) => setChosen(v)} variant="scrollable" allowScrollButtonsMobile aria-label="Plataforma">
          {templates.map((x) => <Tab key={x.id} value={x.id} label={x.name} />)}
        </Tabs>
        {t && (
          <Stack sx={{ gap: 1, width: '100%' }}>
            <Typography variant="body2" color="textSecondary">{t.file}</Typography>
            <Box sx={{ minWidth: 0 }}><CodeBlock label={t.name} code={t.code()} /></Box>
          </Stack>
        )}
        <Alert severity="info">Guarda el token en los secretos de tu plataforma como <strong>ZEK_TOKEN</strong>. La CLI no acepta tokens como argumento porque quedarían en el historial y en la lista de procesos.</Alert>
      </Section>
    </>
  );
}
