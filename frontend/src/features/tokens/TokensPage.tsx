import AddRounded from '@mui/icons-material/AddRounded';
import AutorenewRounded from '@mui/icons-material/AutorenewRounded';
import EditNoteRounded from '@mui/icons-material/EditNoteRounded';
import MenuBookRounded from '@mui/icons-material/MenuBookRounded';
import SmartToyRounded from '@mui/icons-material/SmartToyRounded';
import VisibilityRounded from '@mui/icons-material/VisibilityRounded';
import { Alert, Button, Stack, Tab, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, Tabs, Typography } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useSearchParams } from 'react-router';
import { api } from '../../api/client';
import { useOrgId } from '../../api/hooks';
import type { ServiceToken } from '../../api/types';
import { day } from '../../shared/lib/format';
import { Loaded, PageHeader, StateView, Tag, When } from '../../shared/ui/basics';
import { EnvTag } from '../../shared/ui/env';
import { useProjectContext } from '../projects/ProjectLayout';
import { CliGuide } from './CliGuide';
import { CreateTokenDialog, RevokeTokenDialog } from './TokenDialogs';

export default function TokensPage() {
  const project = useProjectContext();
  const admin = project.role === 'admin';
  const [params, setParams] = useSearchParams();
  const [creating, setCreating] = useState(false);
  const tab = !admin || params.get('vista') === 'guia' ? 'guia' : 'tokens';
  const ready = project.environments.some((e) => e.has_key);
  const create = <Button variant="contained" startIcon={<AddRounded />} disabled={!ready} onClick={() => setCreating(true)}>Generar Service Token</Button>;
  return (
    <>
      <PageHeader title="Service Tokens y CLI" actions={tab === 'tokens' && create} />
      {admin && (
        <Tabs value={tab} onChange={(_, v: string) => setParams(v === 'guia' ? { vista: 'guia' } : {})} aria-label="Vista" sx={{ mb: 3 }}>
          <Tab value="tokens" icon={<SmartToyRounded />} iconPosition="start" label="Service Tokens" />
          <Tab value="guia" icon={<MenuBookRounded />} iconPosition="start" label="Guía de la CLI" />
        </Tabs>
      )}
      {tab === 'guia' ? <CliGuide /> : <TokenTable create={create} />}
      {creating && <CreateTokenDialog onClose={() => setCreating(false)} />}
    </>
  );
}

function TokenTable({ create }: { create: React.ReactNode }) {
  const org = useOrgId();
  const project = useProjectContext();
  const [revoking, setRevoking] = useState<ServiceToken | null>(null);
  const query = useQuery({ queryKey: ['tokens', org, project.id], queryFn: () => api<ServiceToken[]>('GET', `/orgs/${org}/projects/${project.id}/tokens`) });
  return (
    <Loaded query={query}>
      {(tokens) =>
        tokens.length === 0 ? (
          <StateView icon={SmartToyRounded} title="Ningún Service Token activo" action={create}>
            Dan acceso a un solo entorno desde CI/CD o un servidor, sin tu contraseña y sin que Zek pueda leer los secretos.
          </StateView>
        ) : (
          <>
            {tokens.some((t) => soon(t)) && <Alert severity="warning" sx={{ mb: 2 }}>Hay tokens a punto de caducar. Genera otro y sustitúyelo antes de esa fecha.</Alert>}
            <TableContainer>
              <Table aria-label="Service Tokens">
                <TableHead>
                  <TableRow><TableCell>Nombre</TableCell><TableCell>Entorno</TableCell><TableCell>Permisos</TableCell><TableCell>Creado</TableCell><TableCell>Caduca</TableCell><TableCell>Último uso</TableCell><TableCell /></TableRow>
                </TableHead>
                <TableBody>
                  {tokens.map((t) => {
                    const env = project.environments.find((e) => e.id === t.environment_id);
                    return (
                      <TableRow key={t.id} hover>
                        <TableCell>
                          <Typography variant="subtitle2">{t.name}</Typography>
                          <Typography variant="body2" color="textSecondary">{t.ip_allowlist.length ? `Solo desde ${t.ip_allowlist.join(', ')}` : 'Desde cualquier IP'}</Typography>
                        </TableCell>
                        <TableCell>{env && <EnvTag env={{ ...env, protected: false }} />}</TableCell>
                        <TableCell><Stack sx={{ gap: 0.5, alignItems: 'flex-start' }}><Tag icon={t.can_write ? EditNoteRounded : VisibilityRounded}>{t.can_write ? 'Lectura y escritura' : 'Solo lectura'}</Tag>{!t.survives_rotation && <Tag icon={AutorenewRounded} tone="warning">Se pierde al rotar</Tag>}</Stack></TableCell>
                        <TableCell><Stack><When iso={t.created_at} />{t.created_by && <Typography variant="body2" color="textSecondary">por {t.created_by}</Typography>}</Stack></TableCell>
                        <TableCell>{soon(t) ? <Tag tone="warning">{day(t.expires_at)}</Tag> : day(t.expires_at)}</TableCell>
                        <TableCell>{t.last_used_at ? <When iso={t.last_used_at} /> : 'Nunca'}</TableCell>
                        <TableCell align="right"><Button color="error" onClick={() => setRevoking(t)} aria-label={`Revocar ${t.name}`}>Revocar</Button></TableCell>
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            </TableContainer>
            {revoking && <RevokeTokenDialog token={revoking} onClose={() => setRevoking(null)} />}
          </>
        )
      }
    </Loaded>
  );
}

const soon = (t: ServiceToken) => new Date(t.expires_at).getTime() - Date.now() < 7 * 86_400_000 && new Date(t.expires_at).getTime() - new Date(t.created_at).getTime() > 8 * 86_400_000;
