import EventBusyRounded from '@mui/icons-material/EventBusyRounded';
import FileDownloadRounded from '@mui/icons-material/FileDownloadRounded';
import NavigateBeforeRounded from '@mui/icons-material/NavigateBeforeRounded';
import NavigateNextRounded from '@mui/icons-material/NavigateNextRounded';
import ReportRounded from '@mui/icons-material/ReportRounded';
import { Button, Dialog, DialogActions, DialogContent, DialogTitle, ListSubheader, MenuItem, Stack, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, TextField, Typography } from '@mui/material';
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query';
import { type SubmitEvent, useState } from 'react';
import { useParams } from 'react-router';
import { api, download, messageOf } from '../../api/client';
import { useOrgId, useProjects } from '../../api/hooks';
import { VAULT } from '../../api/query';
import type { AuditEvent, Project } from '../../api/types';
import type { OpenEnvironment } from '../../api/vault';
import { saveFile } from '../../shared/lib/files';
import { exactTime } from '../../shared/lib/format';
import { CodeBlock, IconAction, Loaded, PageHeader, StateView, Tag } from '../../shared/ui/basics';
import { notify } from '../../stores/ui';
import { actionName, groups, isAlarming, sources } from './actions';

interface Filters {
  actor_id: string;
  action: string;
  project_id: string;
  environment_id: string;
  since: string;
  until: string;
}

interface Page {
  events: AuditEvent[];
  actors: { id: string; type: 'user' | 'token'; name: string }[];
  has_more: boolean;
}

const none: Filters = { actor_id: '', action: '', project_id: '', environment_id: '', since: '', until: '' };

/** Las fechas se eligen en hora local y se envían como instantes exactos. */
function toQuery(f: Filters, extra: Record<string, string> = {}): string {
  const q = new URLSearchParams(extra);
  for (const [k, v] of Object.entries(f)) {
    if (!v) continue;
    if (k === 'since') q.set(k, new Date(`${String(v)}T00:00:00`).toISOString());
    else if (k === 'until') q.set(k, new Date(`${String(v)}T23:59:59.999`).toISOString());
    else q.set(k, String(v));
  }
  return q.toString();
}

export default function AuditPage() {
  const { projectId = '' } = useParams();
  const base: Filters = { ...none, project_id: projectId };
  const [draft, setDraft] = useState(base);
  const [filters, setFilters] = useState(base);
  const [size, setSize] = useState(25);
  const [cursors, setCursors] = useState<number[]>([]);
  const [detail, setDetail] = useState<AuditEvent | null>(null);
  const [exporting, setExporting] = useState<string | null>(null);
  const org = useOrgId();
  const before = cursors.at(-1);
  const query = useQuery({
    queryKey: ['audit', org, filters, size, before],
    queryFn: () => api<Page>('GET', `/orgs/${org}/audit?${toQuery(filters, { limit: String(size), ...(before && { before: String(before) }) })}`),
    placeholderData: keepPreviousData,
    staleTime: 0,
  });
  const names = useNames(org, query.data?.actors);
  const projects = useProjects(org).data ?? [];
  const envs = useKnownEnvironments(org, draft.project_id);

  const put = (change: Partial<Filters>) => setDraft({ ...draft, ...change });
  const apply = (f: Filters) => {
    setDraft(f);
    setFilters(f);
    setCursors([]);
  };
  const save = async (format: 'csv' | 'json') => {
    setExporting(format);
    try {
      const { blob, name } = await download(`/orgs/${org}/audit/export?${toQuery(filters, { format })}`);
      saveFile(blob, name);
    } catch (e) {
      notify(messageOf(e), 'error');
    } finally {
      setExporting(null);
    }
  };
  const field = { sx: { flex: '1 1 180px', maxWidth: { sm: 260 } } };

  return (
    <>
      <PageHeader
        title="Auditoría" description="Cada evento queda encadenado al anterior con una huella criptográfica. No se pueden editar ni borrar."
        actions={(['csv', 'json'] as const).map((f) => (
          <Button key={f} variant="outlined" startIcon={<FileDownloadRounded />} loadingPosition="start" loading={exporting === f} onClick={() => void save(f)}>Exportar {f.toUpperCase()}</Button>
        ))}
      />
      <Stack component="form" direction="row" aria-label="Filtros" onSubmit={(e: SubmitEvent) => { e.preventDefault(); apply(draft); }} sx={{ flexWrap: 'wrap', gap: 1.5, mb: 3, alignItems: 'center' }}>
        <TextField select label="Actor" value={draft.actor_id} onChange={(e) => put({ actor_id: e.target.value })} {...field}>
          <MenuItem value="">Todos</MenuItem>
          {query.data?.actors.map((a) => <MenuItem key={a.id} value={a.id}>{a.name}{a.type === 'token' && ' (token)'}</MenuItem>)}
        </TextField>
        <TextField select label="Acción" value={draft.action} onChange={(e) => put({ action: e.target.value })} {...field}>
          <MenuItem value="">Todas</MenuItem>
          {Object.entries(groups).flatMap(([g, list]) => [<ListSubheader key={g}>{g}</ListSubheader>, ...Object.entries(list).map(([k, v]) => <MenuItem key={k} value={k}>{v}</MenuItem>)])}
        </TextField>
        {!projectId && (
          <TextField select label="Proyecto" value={draft.project_id} onChange={(e) => put({ project_id: e.target.value, environment_id: '' })} {...field}>
            <MenuItem value="">Todos</MenuItem>
            {projects.map((p) => <MenuItem key={p.id} value={p.id}>{p.name}</MenuItem>)}
          </TextField>
        )}
        {envs.length > 0 && (
          <TextField select label="Entorno" value={draft.environment_id} onChange={(e) => put({ environment_id: e.target.value })} {...field}>
            <MenuItem value="">Todos</MenuItem>
            {envs.map((e) => <MenuItem key={e.id} value={e.id}>{e.name}</MenuItem>)}
          </TextField>
        )}
        <TextField type="date" label="Desde" value={draft.since} onChange={(e) => put({ since: e.target.value })} slotProps={{ inputLabel: { shrink: true }, htmlInput: { max: draft.until || undefined } }} {...field} />
        <TextField type="date" label="Hasta" value={draft.until} onChange={(e) => put({ until: e.target.value })} slotProps={{ inputLabel: { shrink: true }, htmlInput: { min: draft.since || undefined } }} {...field} />
        <Button type="submit" variant="contained" color="secondary">Aplicar filtros</Button>
        <Button onClick={() => apply(base)}>Limpiar filtros</Button>
      </Stack>
      <Loaded query={query} rows={8}>
        {({ events, has_more }) => (
          <>
            {events.length === 0 ? (
              <StateView icon={EventBusyRounded} title="Ningún evento coincide">Prueba con otras fechas o quita algún filtro.</StateView>
            ) : (
              <TableContainer sx={{ opacity: query.isPlaceholderData ? 0.6 : 1 }}>
                <Table size="small" aria-label="Eventos">
                  <TableHead><TableRow><TableCell>Fecha</TableCell><TableCell>Actor</TableCell><TableCell>Acción</TableCell><TableCell>Recurso</TableCell><TableCell>IP</TableCell><TableCell>Origen</TableCell><TableCell /></TableRow></TableHead>
                  <TableBody>
                    {events.map((e) => (
                      <TableRow key={e.id} hover>
                        <TableCell sx={{ whiteSpace: 'nowrap' }}><time dateTime={e.created_at}>{exactTime(e.created_at)}</time></TableCell>
                        <TableCell sx={{ overflowWrap: 'anywhere', minWidth: 120 }}>{e.actor_name || 'Sistema'}</TableCell>
                        <TableCell sx={{ whiteSpace: 'nowrap' }}>{isAlarming(e.action) ? <Tag icon={ReportRounded} tone="error">{actionName(e.action)}</Tag> : actionName(e.action)}</TableCell>
                        <TableCell sx={{ overflowWrap: 'anywhere', minWidth: 160 }}>{names(e)}</TableCell>
                        <TableCell><Typography variant="mono" noWrap>{e.ip}</Typography></TableCell>
                        <TableCell sx={{ whiteSpace: 'nowrap' }}>{sources[e.source]}</TableCell>
                        <TableCell align="right" sx={{ whiteSpace: 'nowrap' }}><Button onClick={() => setDetail(e)} aria-label={`Ver detalle del evento ${e.seq}`}>Ver detalle</Button></TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </TableContainer>
            )}
            <Stack component="nav" aria-label="Paginación" direction="row" sx={{ alignItems: 'center', justifyContent: 'flex-end', gap: 1, mt: 2, flexWrap: 'wrap' }}>
              <TextField select size="small" label="Filas" value={size} onChange={(e) => { setSize(Number(e.target.value)); setCursors([]); }} sx={{ minWidth: 100 }}>
                {[25, 50, 100, 200].map((n) => <MenuItem key={n} value={n}>{n}</MenuItem>)}
              </TextField>
              <IconAction label="Anterior" icon={NavigateBeforeRounded} disabled={cursors.length === 0} onClick={() => setCursors(cursors.slice(0, -1))} />
              <Typography variant="body2" aria-live="polite">Página {cursors.length + 1}</Typography>
              <IconAction label="Siguiente" icon={NavigateNextRounded} disabled={!has_more || query.isPlaceholderData} onClick={() => setCursors([...cursors, events.at(-1)?.seq ?? 0])} />
            </Stack>
          </>
        )}
      </Loaded>
      {detail && (
        <Dialog open onClose={() => setDetail(null)} maxWidth="md" fullWidth aria-labelledby="event-title">
          <DialogTitle id="event-title">{actionName(detail.action)}</DialogTitle>
          <DialogContent>
            <Stack sx={{ gap: 2 }}>
              <Typography color="textSecondary">Zek no sabe el nombre de los secretos: el servidor solo registra su identificador.</Typography>
              <CodeBlock label="Evento" code={JSON.stringify(detail, null, 2)} />
            </Stack>
          </DialogContent>
          <DialogActions><Button onClick={() => setDetail(null)}>Cerrar</Button></DialogActions>
        </Dialog>
      )}
    </>
  );
}

function useKnownEnvironments(org: string, project: string) {
  const { data } = useQuery({ queryKey: ['project', org, project], queryFn: () => api<Project>('GET', `/orgs/${org}/projects/${project}`), enabled: !!project });
  return data?.environments ?? [];
}

const kinds: Record<string, string> = { secret: 'secreto', environment: 'entorno', project: 'proyecto', user: 'persona', token: 'token', invitation: 'invitación', organization: 'organización', audit: 'auditoría', recovery: 'quórum', recovery_request: 'solicitud', session: 'sesión', passkey: 'passkey' };

/** Pone nombre a los recursos con lo que ya hay descifrado en esta pestaña. */
function useNames(org: string, actors: Page['actors'] = []) {
  const client = useQueryClient();
  const projects = new Map(useProjects(org).data?.map((p) => [p.id, p.name]));
  const envs = new Map<string, string>();
  for (const [, p] of client.getQueriesData<Project>({ queryKey: ['project', org] })) for (const e of p?.environments ?? []) envs.set(e.id, e.name);
  const secrets = new Map<string, string>();
  for (const [, o] of client.getQueriesData<OpenEnvironment>({ queryKey: [VAULT, 'env', org] })) for (const s of o?.secrets ?? []) secrets.set(s.id, s.key);
  return (e: AuditEvent): string => {
    const meta = [e.metadata.name, e.metadata.username, e.metadata.slug].find((x) => typeof x === 'string' && x !== '') as string | undefined;
    const own = { secret: secrets.get(e.resource_id), environment: envs.get(e.resource_id), project: projects.get(e.resource_id), user: actors.find((a) => a.id === e.resource_id)?.name }[e.resource_type] ?? meta;
    const place = [e.project_id && e.resource_type !== 'project' ? projects.get(e.project_id) : undefined, e.environment_id && e.resource_type !== 'environment' ? envs.get(e.environment_id) : undefined];
    return [...place, own ?? `${kinds[e.resource_type] ?? e.resource_type} ${e.resource_id.slice(-8)}`].filter(Boolean).join(' / ');
  };
}
