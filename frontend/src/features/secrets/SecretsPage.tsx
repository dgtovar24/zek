import AddRounded from '@mui/icons-material/AddRounded';
import CloseRounded from '@mui/icons-material/CloseRounded';
import CompareArrowsRounded from '@mui/icons-material/CompareArrowsRounded';
import DeleteRounded from '@mui/icons-material/DeleteRounded';
import DriveFileMoveRounded from '@mui/icons-material/DriveFileMoveRounded';
import FileDownloadRounded from '@mui/icons-material/FileDownloadRounded';
import FileUploadRounded from '@mui/icons-material/FileUploadRounded';
import GppBadRounded from '@mui/icons-material/GppBadRounded';
import HourglassTopRounded from '@mui/icons-material/HourglassTopRounded';
import KeyRounded from '@mui/icons-material/KeyRounded';
import LayersRounded from '@mui/icons-material/LayersRounded';
import LockRounded from '@mui/icons-material/LockRounded';
import PersonRounded from '@mui/icons-material/PersonRounded';
import RateReviewRounded from '@mui/icons-material/RateReviewRounded';
import SearchOffRounded from '@mui/icons-material/SearchOffRounded';
import SellRounded from '@mui/icons-material/SellRounded';
import TerminalRounded from '@mui/icons-material/TerminalRounded';
import TuneRounded from '@mui/icons-material/TuneRounded';
import VisibilityOffRounded from '@mui/icons-material/VisibilityOffRounded';
import VisibilityRounded from '@mui/icons-material/VisibilityRounded';
import { Alert, Box, Button, Chip, Paper, Stack, Tab, Tabs, Typography } from '@mui/material';
import { useMemo, useState } from 'react';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router';
import { messageOf } from '../../api/client';
import { useEnvironment, useOrgId, usePersonal, useProject } from '../../api/hooks';
import type { Environment } from '../../api/types';
import type { OpenEnvironment, Secret } from '../../api/vault';
import { plural } from '../../shared/lib/format';
import { resolver } from '../../shared/lib/refs';
import { ActionsMenu } from '../../shared/ui/ActionsMenu';
import { IconAction, Loaded, PageHeader, StateView } from '../../shared/ui/basics';
import { envIcon } from '../../shared/ui/env';
import { matches, SearchField } from '../../shared/ui/SearchField';
import { useProjectContext } from '../projects/ProjectLayout';
import { CopySecretsDialog, DeleteSecretsDialog, ExportDialog, TagSecretsDialog } from './BulkDialogs';
import { CliDialog } from './CliDialog';
import { ImportDialog } from './ImportDialog';
import { tagsOf } from './logic';
import { PersonalDialog } from './PersonalDialogs';
import { SecretDialog } from './SecretDialog';
import { SecretDrawer } from './SecretDrawer';
import { SecretTable } from './SecretTable';
import { TrashDialog } from './TrashDialog';

export default function SecretsPage() {
  const project = useProjectContext();
  const [params, setParams] = useSearchParams();
  // Los identificadores de secretos viajan en el estado de navegación, no en la URL.
  const { state } = useLocation() as { state: { secret?: string } | null };
  const env = project.environments.find((e) => e.slug === params.get('env')) ?? project.environments[0];
  const admin = project.role === 'admin';

  if (!env) {
    return (
      <>
        <PageHeader title="Secretos" />
        <StateView icon={LayersRounded} title={admin ? 'Este proyecto no tiene entornos' : 'Aún no tienes entornos asignados'} action={admin && <Button component={Link} to={`/projects/${project.id}/environments`} variant="contained">Crear un entorno</Button>}>
          {admin ? 'Los secretos se guardan en entornos, cada uno con su propia clave.' : 'Pide a un administrador del proyecto que te dé acceso a alguno.'}
        </StateView>
      </>
    );
  }
  return (
    <>
      <Stack direction="row" sx={{ mb: 3, gap: 1, alignItems: 'center', flexWrap: { xs: 'wrap', sm: 'nowrap' } }}>
        <Tabs
          value={env.id} variant="scrollable" allowScrollButtonsMobile aria-label="Entorno" sx={{ minWidth: 0 }}
          onChange={(_, id: string) => setParams({ env: project.environments.find((e) => e.id === id)?.slug ?? '' })}
        >
          {project.environments.map((e) => {
            const Icon = envIcon(e.slug);
            return (
              <Tab
                key={e.id} value={e.id} icon={<Icon />} iconPosition="start"
                label={<span>{e.name} ({e.secrets}){e.protected && <LockRounded titleAccess="Protegido" sx={{ fontSize: 16, ml: 0.75, verticalAlign: '-2px' }} />}</span>}
              />
            );
          })}
        </Tabs>
        {admin && <Button component={Link} to={`/projects/${project.id}/environments`} startIcon={<TuneRounded />} sx={{ flex: 'none' }}>Gestionar entornos</Button>}
      </Stack>
      {env.has_key ? <EnvSecrets key={env.id + (state?.secret ?? '')} env={env} openId={state?.secret} /> : <KeyPending env={env} />}
    </>
  );
}

/** 403: tiene permiso, pero nadie ha cifrado aún la clave para esta persona. */
function KeyPending({ env }: { env: Environment }) {
  const { id, is_member: member, role } = useProjectContext();
  const query = useProject(useOrgId(), id);
  return (
    <StateView
      icon={HourglassTopRounded} tone="warning" title={member ? `Falta aprobar tu clave de ${env.name}` : 'No eres miembro de este proyecto'}
      action={
        <Stack direction="row" sx={{ gap: 1, flexWrap: 'wrap', justifyContent: 'center' }}>
          {role === 'admin' && <Button component={Link} to={`/projects/${id}/members`} variant="outlined">Ver miembros</Button>}
          <Button variant="contained" loading={query.isFetching} loadingPosition="start" onClick={() => void query.refetch()}>Comprobar estado de nuevo</Button>
        </Stack>
      }
    >
      {member
        ? 'Una persona que ya tenga esta clave debe comprobar tu huella y cifrarla para ti. Ni siquiera el servidor puede dártela.'
        : 'Administras la organización, pero sus secretos están cifrados solo para sus miembros. Añádete en Miembros y espera a que aprueben tu clave.'}
    </StateView>
  );
}

function EnvSecrets({ env, openId }: { env: Environment; openId: string | undefined }) {
  const project = useProjectContext();
  const query = useEnvironment(useOrgId(), project.id, env.id);
  return <Loaded query={query} rows={6}>{(vault) => <Manager env={env} vault={vault} openId={openId} />}</Loaded>;
}

type Dialog = { kind: 'create' | 'import' | 'export' | 'cli' | 'personal' | 'trash' | 'bulk-copy' | 'bulk-tag' | 'bulk-delete' } | { kind: 'edit' | 'delete'; secret: Secret } | null;

function Manager({ env, vault, openId }: { env: Environment; vault: OpenEnvironment; openId: string | undefined }) {
  const { secrets, damaged } = vault;
  const [search, setSearch] = useState('');
  const [tag, setTag] = useState<string | null>(null);
  const [revealed, setRevealed] = useState<ReadonlySet<string>>(new Set());
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const [detail, setDetail] = useState(openId);
  const [dialog, setDialog] = useState<Dialog>(null);
  const close = () => setDialog(null);
  const clear = () => setSelected(new Set());

  const navigate = useNavigate();
  const project = useProjectContext();
  const personal = usePersonal(vault.ref.org, project.id, env.id);
  const mine = personal.data?.values ?? {};
  const resolve = useMemo(() => resolver(secrets), [secrets]);
  const tags = tagsOf(secrets);
  const active = tag !== null && tags.includes(tag) ? tag : null;
  const shown = secrets.filter((s) => (active === null || s.tags.includes(active)) && matches(search, s.key, ...s.tags));
  const chosen = secrets.filter((s) => selected.has(s.id));
  const open = secrets.find((s) => s.id === detail);
  const allRevealed = shown.length > 0 && shown.every((s) => revealed.has(s.id));
  const toggle = (set: ReadonlySet<string>, id: string) => {
    const next = new Set(set);
    if (!next.delete(id)) next.add(id);
    return next;
  };

  const add = <Button variant="contained" startIcon={<AddRounded />} onClick={() => setDialog({ kind: 'create' })}>Nuevo secreto</Button>;
  const bring = <Button variant="outlined" startIcon={<FileUploadRounded />} onClick={() => setDialog({ kind: 'import' })}>Importar .env</Button>;

  return (
    <>
      <PageHeader
        title="Secretos"
        actions={
          <>
            <Button startIcon={<TerminalRounded />} onClick={() => setDialog({ kind: 'cli' })}>Conectar CLI</Button>
            {secrets.length > 0 && <Button variant="outlined" startIcon={<FileDownloadRounded />} onClick={() => setDialog({ kind: 'export' })}>Exportar .env</Button>}
            {env.can_write && secrets.length > 0 && <>{bring}{add}</>}
            <ActionsMenu
              label="Más opciones"
              actions={[
                { label: 'Mis valores personales', icon: PersonRounded, onClick: () => setDialog({ kind: 'personal' }) },
                project.environments.filter((e) => e.has_key).length > 1 && { label: 'Comparar con otro entorno', icon: CompareArrowsRounded, onClick: () => void navigate(`/projects/${project.id}/compare?a=${env.slug}`) },
                { label: 'Papelera', icon: DeleteRounded, onClick: () => setDialog({ kind: 'trash' }) },
              ]}
            />
          </>
        }
      />
      {damaged.length > 0 && (
        <Alert severity="error" icon={<GppBadRounded />} sx={{ mb: 3 }}>
          {plural(damaged.length, 'secreto')} de este entorno no {damaged.length === 1 ? 'supera' : 'superan'} la comprobación de integridad y no se {damaged.length === 1 ? 'muestra' : 'muestran'}. Puede que alguien haya manipulado la base de datos: avisa a quien administra el servidor.
        </Alert>
      )}
      {personal.error && <Alert severity="error" sx={{ mb: 3 }}>No se pueden abrir tus valores personales. {messageOf(personal.error)}</Alert>}
      {env.changes > 0 && (
        <Alert severity="info" icon={<RateReviewRounded />} sx={{ mb: 3 }} action={<Button color="inherit" component={Link} to={`/projects/${project.id}/changes`}>Revisar</Button>}>
          {env.changes === 1 ? 'Hay una propuesta de cambio esperando' : `Hay ${env.changes} propuestas de cambio esperando`} la aprobación de otra persona.
        </Alert>
      )}
      {env.rotation_required && (
        <Alert severity="warning" sx={{ mb: 3 }} action={env.can_write && <Button color="inherit" component={Link} to={`/projects/${vault.ref.project}/environments`}>Ver entornos</Button>}>
          Alguien que perdió el acceso conoce la clave actual de {env.name}. Conviene rotarla.
        </Alert>
      )}
      {secrets.length === 0 ? (
        <StateView icon={KeyRounded} title={`${env.name} está vacío`} action={env.can_write && <Stack direction="row" sx={{ gap: 1, flexWrap: 'wrap', justifyContent: 'center' }}>{bring}{add}</Stack>}>
          {env.can_write ? 'Añade el primer secreto o importa tu archivo .env. Se cifran aquí, antes de salir del navegador.' : 'Cuando alguien del equipo añada secretos, aparecerán aquí.'}
        </StateView>
      ) : (
        <>
          <Stack direction="row" sx={{ gap: 1.5, flexWrap: 'wrap', alignItems: 'center', mb: 2 }}>
            <SearchField label="Filtrar por nombre o etiqueta" value={search} onChange={setSearch} />
            <Button
              startIcon={allRevealed ? <VisibilityOffRounded /> : <VisibilityRounded />} sx={{ ml: 'auto' }} disabled={shown.length === 0}
              onClick={() => setRevealed(allRevealed ? new Set() : new Set(shown.map((s) => s.id)))}
            >
              {allRevealed ? 'Ocultar todos' : 'Revelar todos'}
            </Button>
          </Stack>
          {tags.length > 0 && (
            <Stack direction="row" role="group" aria-label="Filtrar por etiqueta" sx={{ gap: 1, flexWrap: 'wrap', mb: 2 }}>
              {[null, ...tags].map((t) => (
                <Chip key={t ?? ''} label={t ?? 'Todos'} variant={active === t ? 'filled' : 'outlined'} color={active === t ? 'secondary' : 'default'} aria-pressed={active === t} onClick={() => setTag(t)} />
              ))}
            </Stack>
          )}
          {shown.length === 0 ? (
            <StateView icon={SearchOffRounded} title="Ningún secreto coincide" action={<Button onClick={() => { setSearch(''); setTag(null); }}>Quitar filtros</Button>} />
          ) : (
            <SecretTable
              secrets={shown} resolve={resolve} personal={mine} canWrite={env.can_write} revealed={revealed} selected={selected}
              onReveal={(id) => setRevealed(toggle(revealed, id))} onSelect={(id) => setSelected(toggle(selected, id))}
              onSelectAll={(on) => setSelected(on ? new Set(shown.map((s) => s.id)) : new Set())}
              onOpen={(s) => setDetail(s.id)} onEdit={(secret) => setDialog({ kind: 'edit', secret })} onDelete={(secret) => setDialog({ kind: 'delete', secret })}
            />
          )}
        </>
      )}

      {chosen.length > 0 && (
        <Paper
          role="toolbar" aria-label="Acciones en lote" elevation={3}
          sx={{
            position: 'sticky', bottom: 24, zIndex: 2, mt: 3, mx: 'auto', width: 'fit-content', maxWidth: '100%', display: 'flex', alignItems: 'center', gap: 0.5, p: 1, pl: 2.5,
            borderRadius: 'var(--md-sys-shape-corner-full)', bgcolor: 'var(--md-sys-color-primary-container)', color: 'var(--md-sys-color-on-primary-container)',
            '& .MuiButton-root, & .MuiIconButton-root': { color: 'inherit' },
          }}
        >
          <Typography variant="subtitle2" aria-live="polite" sx={{ mr: 1, whiteSpace: 'nowrap' }}>{plural(chosen.length, 'elegido')}</Typography>
          <BarButton icon={<DriveFileMoveRounded />} text="Copiar a otro entorno" onClick={() => setDialog({ kind: 'bulk-copy' })} />
          {env.can_write && (
            <>
              <BarButton icon={<SellRounded />} text="Añadir etiqueta" onClick={() => setDialog({ kind: 'bulk-tag' })} />
              <BarButton icon={<DeleteRounded />} text="Eliminar" onClick={() => setDialog({ kind: 'bulk-delete' })} />
            </>
          )}
          <IconAction label="Quitar selección" icon={CloseRounded} onClick={clear} />
        </Paper>
      )}

      {open && <SecretDrawer env={env} vault={vault} secret={open} resolve={resolve} personal={mine[open.key]} onEdit={() => setDialog({ kind: 'edit', secret: open })} onClose={() => setDetail(undefined)} />}
      {dialog?.kind === 'create' && <SecretDialog env={env} tags={tags} onClose={close} />}
      {dialog?.kind === 'edit' && <SecretDialog env={env} secret={dialog.secret} tags={tags} onClose={close} />}
      {dialog?.kind === 'delete' && <DeleteSecretsDialog env={env} secrets={[dialog.secret]} onClose={close} />}
      {dialog?.kind === 'import' && <ImportDialog env={env} secrets={secrets} onClose={close} />}
      {dialog?.kind === 'export' && <ExportDialog env={env} secrets={secrets} onClose={close} />}
      {dialog?.kind === 'cli' && <CliDialog env={env} onClose={close} />}
      {dialog?.kind === 'personal' && <PersonalDialog env={env} onClose={close} />}
      {dialog?.kind === 'trash' && <TrashDialog env={env} vault={vault} onClose={close} />}
      {dialog?.kind === 'bulk-copy' && <CopySecretsDialog env={env} secrets={chosen} onClose={close} onDone={clear} />}
      {dialog?.kind === 'bulk-tag' && <TagSecretsDialog env={env} secrets={chosen} tags={tags} onClose={close} onDone={clear} />}
      {dialog?.kind === 'bulk-delete' && <DeleteSecretsDialog env={env} secrets={chosen} onClose={close} onDone={clear} />}
    </>
  );
}

/** En pantallas estrechas solo queda el icono, con su nombre accesible. */
function BarButton({ icon, text, onClick }: { icon: React.ReactNode; text: string; onClick: () => void }) {
  return (
    <Button aria-label={text} startIcon={icon} onClick={onClick} sx={{ minWidth: 48, '& .MuiButton-startIcon': { m: { xs: 0, md: '0 8px 0 -4px' } } }}>
      <Box component="span" sx={{ display: { xs: 'none', md: 'inline' }, whiteSpace: 'nowrap' }}>{text}</Box>
    </Button>
  );
}
