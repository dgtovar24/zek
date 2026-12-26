import { Checkbox, FormControlLabel, MenuItem, Stack, Table, TableBody, TableCell, TableHead, TableRow, TextField, Typography } from '@mui/material';
import type { EnvGrant, Environment, ProjectRole } from '../../api/types';
import { roleHelp, roleNames } from '../../shared/ui/roles';

export interface Access {
  role: ProjectRole;
  grants: EnvGrant[];
}

export const roles: ProjectRole[] = ['admin', 'developer', 'viewer'];

/** Lo que se envía: un admin no necesita permisos sueltos y un viewer nunca escribe. */
export const grantsOf = ({ role, grants }: Access): EnvGrant[] => (role === 'admin' ? [] : grants.map((g) => ({ ...g, can_write: g.can_write && role === 'developer' })));

export function RoleSelect({ value, onChange }: { value: ProjectRole; onChange: (r: ProjectRole) => void }) {
  return (
    <TextField select fullWidth label="Rol en el proyecto" value={value} onChange={(e) => onChange(e.target.value as ProjectRole)} helperText={roleHelp[value]}>
      {roles.map((r) => <MenuItem key={r} value={r}>{roleNames[r]}</MenuItem>)}
    </TextField>
  );
}

/** Permisos por entorno. Escribir implica leer. */
export function AccessEditor({ envs, value, onChange }: { envs: Environment[]; value: Access; onChange: (v: Access) => void }) {
  const { role, grants } = value;
  const set = (id: string, read: boolean, write: boolean) =>
    onChange({ role, grants: [...grants.filter((g) => g.environment_id !== id), ...(read ? [{ environment_id: id, can_write: write }] : [])] });
  return (
    <Stack sx={{ gap: 2.5 }}>
      <RoleSelect value={role} onChange={(r) => onChange({ role: r, grants })} />
      {role === 'admin' ? null : envs.length === 0 ? (
        <Typography color="textSecondary">Este proyecto todavía no tiene entornos.</Typography>
      ) : (
        <Table size="small" aria-label="Permisos por entorno">
          <TableHead><TableRow><TableCell>Entorno</TableCell><TableCell>Permisos</TableCell></TableRow></TableHead>
          <TableBody>
            {envs.map((e) => {
              const g = grants.find((x) => x.environment_id === e.id);
              const write = !!g?.can_write && role === 'developer';
              return (
                <TableRow key={e.id}>
                  <TableCell>{e.name}</TableCell>
                  <TableCell>
                    <FormControlLabel label="Lectura" control={<Checkbox checked={!!g} onChange={(_, on) => set(e.id, on, false)} slotProps={{ input: { 'aria-label': `Lectura en ${e.name}` } }} />} />
                    {role === 'developer' && <FormControlLabel label="Escritura" control={<Checkbox checked={write} onChange={(_, on) => set(e.id, on || !!g, on)} slotProps={{ input: { 'aria-label': `Escritura en ${e.name}` } }} />} />}
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      )}
    </Stack>
  );
}
