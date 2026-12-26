import CheckRounded from '@mui/icons-material/CheckRounded';
import ContentCopyRounded from '@mui/icons-material/ContentCopyRounded';
import ErrorOutlineRounded from '@mui/icons-material/ErrorOutlineRounded';
import { Alert, Box, Button, IconButton, type IconButtonProps, Skeleton, Stack, Tooltip, Typography } from '@mui/material';
import type { SvgIconComponent } from '@mui/icons-material';
import type { UseQueryResult } from '@tanstack/react-query';
import { type ReactNode, useEffect, useState } from 'react';
import { messageOf } from '../../api/client';
import { ago, dateTime } from '../lib/format';
import { copyText } from '../hooks/useClipboard';

/** Botón de icono: siempre con nombre accesible y ayuda visible. */
export function IconAction({ label, icon: Icon, ...props }: { label: string; icon: SvgIconComponent } & Omit<IconButtonProps, 'children'>) {
  return (
    <Tooltip title={label}>
      {/* El span permite la ayuda con el botón desactivado; el nombre lo lleva solo el botón. */}
      <span aria-label={undefined}>
        <IconButton aria-label={label} {...props}>
          <Icon fontSize="small" />
        </IconButton>
      </span>
    </Tooltip>
  );
}

export function CopyButton({ text, label = 'Copiar' }: { text: string; label?: string }) {
  const [done, setDone] = useState(false);
  useEffect(() => {
    if (!done) return;
    const t = setTimeout(() => setDone(false), 2000);
    return () => clearTimeout(t);
  }, [done]);
  return <IconAction label={done ? 'Copiado' : label} icon={done ? CheckRounded : ContentCopyRounded} onClick={() => void copyText(text).then(() => setDone(true))} />;
}

export function PageHeader({ title, description, actions }: { title: string; description?: ReactNode; actions?: ReactNode }) {
  useEffect(() => {
    document.title = `${title} · Zek`;
  }, [title]);
  return (
    <Stack component="header" direction="row" sx={{ flexWrap: 'wrap', alignItems: 'center', gap: 2, mb: 3 }}>
      <Box sx={{ flex: '1 1 320px', minWidth: 0 }}>
        <Typography variant="h1" sx={{ overflowWrap: 'anywhere' }}>{title}</Typography>
        {description && <Typography color="textSecondary" sx={{ mt: 0.5, maxWidth: '68ch' }}>{description}</Typography>}
      </Box>
      {actions && <Stack direction="row" sx={{ flexWrap: 'wrap', gap: 1 }}>{actions}</Stack>}
    </Stack>
  );
}

/** Estado vacío, de error o de espera, con una sola salida clara. */
export function StateView({ icon: Icon, title, children, action, tone = 'primary' }: { icon: SvgIconComponent; title: string; children?: ReactNode; action?: ReactNode; tone?: 'primary' | 'error' | 'warning' }) {
  return (
    <Stack sx={{ alignItems: 'center', textAlign: 'center', gap: 1, py: 6, px: 2 }}>
      <Box
        aria-hidden
        sx={{
          display: 'grid', placeItems: 'center', width: 88, height: 88, mb: 1,
          borderRadius: 'var(--md-sys-shape-corner-extra-large)',
          bgcolor: `var(--md-sys-color-${tone}-container)`, color: `var(--md-sys-color-on-${tone}-container)`,
        }}
      >
        <Icon sx={{ fontSize: 40 }} />
      </Box>
      <Typography variant="h2" component="h2">{title}</Typography>
      {children && <Typography component="div" color="textSecondary" sx={{ maxWidth: '52ch' }}>{children}</Typography>}
      {action && <Box sx={{ mt: 2 }}>{action}</Box>}
    </Stack>
  );
}

export function ErrorAlert({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  if (!error) return null;
  return (
    <Alert severity="error" icon={<ErrorOutlineRounded />} action={onRetry && <Button color="inherit" onClick={onRetry}>Reintentar</Button>}>
      {messageOf(error)}
    </Alert>
  );
}

/** Muestra esqueleto, error o contenido según el estado de la consulta. */
export function Loaded<T>({ query, rows = 3, children }: { query: UseQueryResult<T>; rows?: number; children: (data: T) => ReactNode }) {
  if (query.data !== undefined) return children(query.data);
  if (query.error) return <ErrorAlert error={query.error} onRetry={() => void query.refetch()} />;
  return (
    <Stack sx={{ gap: 1 }} role="status" aria-busy="true" aria-label="Cargando">
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} variant="rounded" height={64} />
      ))}
    </Stack>
  );
}

/** Bloque de ajustes: qué es a la izquierda, controles a la derecha. */
export function Section({ title, description, children }: { title: string; description?: ReactNode; children: ReactNode }) {
  return (
    <Box
      component="section"
      aria-label={title}
      sx={{
        display: 'grid', gridTemplateColumns: { xs: 'minmax(0, 1fr)', lg: 'minmax(220px, 1fr) minmax(0, 2fr)' }, gap: { xs: 2, lg: 5 },
        py: 4, borderTop: '1px solid', borderColor: 'divider', '&:first-of-type': { borderTop: 0, pt: 1 },
      }}
    >
      <Box>
        <Typography variant="h3" component="h2">{title}</Typography>
        {description && <Typography variant="body2" color="textSecondary" sx={{ mt: 1, maxWidth: '48ch' }}>{description}</Typography>}
      </Box>
      <Stack sx={{ gap: 2, alignItems: 'flex-start', minWidth: 0, '& > *': { maxWidth: '100%' } }}>{children}</Stack>
    </Box>
  );
}

export type Tone = 'neutral' | 'primary' | 'tertiary' | 'success' | 'warning' | 'error';

/** Etiqueta de estado: icono y texto, nunca solo color. */
export function Tag({ icon: Icon, tone = 'neutral', children }: { icon?: SvgIconComponent; tone?: Tone; children: ReactNode }) {
  const colors =
    tone === 'neutral'
      ? { bgcolor: 'var(--md-sys-color-surface-container-highest)', color: 'var(--md-sys-color-on-surface)' }
      : { bgcolor: `var(--md-sys-color-${tone}-container)`, color: `var(--md-sys-color-on-${tone}-container)` };
  return (
    <Box
      component="span"
      sx={{ display: 'inline-flex', alignItems: 'center', gap: 0.75, minHeight: 28, px: 1.25, py: 0.25, borderRadius: 'var(--md-sys-shape-corner-small)', font: 'var(--md-sys-typescale-label-large)', whiteSpace: 'nowrap', ...colors }}
    >
      {Icon && <Icon sx={{ fontSize: 18, ml: -0.25 }} />}
      {children}
    </Box>
  );
}

export function When({ iso }: { iso: string }) {
  return (
    <Tooltip title={dateTime(iso)}>
      <time dateTime={iso}>{ago(iso)}</time>
    </Tooltip>
  );
}

/** Terminal de solo lectura con botón de copiar. */
export function CodeBlock({ code, label }: { code: string; label: string }) {
  return (
    <Box
      sx={{
        display: 'flex', alignItems: 'flex-start', width: '100%', borderRadius: 'var(--md-sys-shape-corner-large)', overflow: 'hidden',
        bgcolor: 'light-dark(var(--md-sys-color-inverse-surface), var(--md-sys-color-surface-container-highest))',
        color: 'light-dark(var(--md-sys-color-inverse-on-surface), var(--md-sys-color-on-surface))',
        '& .MuiIconButton-root': { color: 'inherit' },
      }}
    >
      <Box component="pre" role="group" tabIndex={0} aria-label={label} sx={{ m: 0, p: 2, flex: 1, minWidth: 0, overflowX: 'auto', fontFamily: 'var(--md-ref-typeface-mono)', fontSize: '0.875rem', lineHeight: 1.7 }}>
        {code}
      </Box>
      <Box sx={{ p: 0.5 }}>
        <CopyButton text={code} label={`Copiar ${label.toLowerCase()}`} />
      </Box>
    </Box>
  );
}

/** Huella digital grande, pensada para leerla en voz alta. */
export function Fingerprint({ value }: { value: string }) {
  return (
    <Box
      role="img" aria-label={`Huella: ${value}`}
      sx={{ display: 'grid', gridTemplateColumns: 'repeat(3, auto)', gap: '8px 20px', width: 'fit-content', p: 2, borderRadius: 'var(--md-sys-shape-corner-large)', bgcolor: 'var(--md-sys-color-surface-container-highest)', fontFamily: 'var(--md-ref-typeface-mono)', fontSize: '1.25rem', fontWeight: 500, letterSpacing: '0.04em' }}
    >
      {value.split(' ').map((g, i) => (
        <span key={i} aria-hidden>{g}</span>
      ))}
    </Box>
  );
}
