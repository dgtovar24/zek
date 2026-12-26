import ContentCopyRounded from '@mui/icons-material/ContentCopyRounded';
import DeleteRounded from '@mui/icons-material/DeleteRounded';
import EditRounded from '@mui/icons-material/EditRounded';
import HistoryRounded from '@mui/icons-material/HistoryRounded';
import VisibilityOffRounded from '@mui/icons-material/VisibilityOffRounded';
import VisibilityRounded from '@mui/icons-material/VisibilityRounded';
import { Box, Checkbox, Link, Stack, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, Typography, useMediaQuery } from '@mui/material';
import type { Secret } from '../../api/vault';
import { useCopySecret } from '../../shared/hooks/useClipboard';
import { ActionsMenu } from '../../shared/ui/ActionsMenu';
import { IconAction, Tag, When } from '../../shared/ui/basics';
import { SecretValue } from './SecretValue';

interface Props {
  secrets: Secret[];
  canWrite: boolean;
  revealed: ReadonlySet<string>;
  selected: ReadonlySet<string>;
  onReveal: (id: string) => void;
  onSelect: (id: string) => void;
  onSelectAll: (on: boolean) => void;
  onOpen: (s: Secret) => void;
  onEdit: (s: Secret) => void;
  onDelete: (s: Secret) => void;
}

export function SecretTable({ secrets, canWrite, revealed, selected, onReveal, onSelect, onSelectAll, onOpen, onEdit, onDelete }: Props) {
  const copy = useCopySecret();
  const compact = useMediaQuery('(max-width: 839px)');
  const all = secrets.every((s) => selected.has(s.id));
  const some = secrets.some((s) => selected.has(s.id));

  return (
    <TableContainer>
      <Table aria-label="Secretos" sx={{ tableLayout: 'fixed' }}>
        <TableHead>
          <TableRow>
            <TableCell padding="checkbox"><Checkbox checked={all} indeterminate={some && !all} onChange={() => onSelectAll(!all)} slotProps={{ input: { 'aria-label': 'Elegir todos' } }} /></TableCell>
            <TableCell>Clave</TableCell>
            {!compact && <TableCell>Valor</TableCell>}
            <TableCell sx={{ width: compact ? 144 : 248 }}><Box component="span" className="visually-hidden">Acciones</Box></TableCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {secrets.map((s) => {
            const visible = revealed.has(s.id);
            const value = <SecretValue value={s.value} visible={visible} clamp />;
            const reveal = <IconAction label={`${visible ? 'Ocultar' : 'Ver'} ${s.key}`} icon={visible ? VisibilityOffRounded : VisibilityRounded} onClick={() => onReveal(s.id)} />;
            const copyIt = <IconAction label={`Copiar ${s.key}`} icon={ContentCopyRounded} onClick={() => void copy(s.value, s.key)} />;
            return (
              <TableRow key={s.id} hover selected={selected.has(s.id)}>
                <TableCell padding="checkbox"><Checkbox checked={selected.has(s.id)} onChange={() => onSelect(s.id)} slotProps={{ input: { 'aria-label': `Elegir ${s.key}` } }} /></TableCell>
                <TableCell>
                  <Link component="button" type="button" color="inherit" underline="hover" onClick={() => onOpen(s)} sx={{ fontFamily: 'var(--md-ref-typeface-mono)', fontWeight: 500, textAlign: 'left', overflowWrap: 'anywhere' }}>{s.key}</Link>
                  <Stack direction="row" sx={{ flexWrap: 'wrap', gap: 0.75, alignItems: 'center', mt: 0.5 }}>
                    {s.tags.map((t) => <Tag key={t}>{t}</Tag>)}
                    <Typography variant="body2" color="textSecondary">v{s.version}, <When iso={s.updatedAt} /> por {s.author}</Typography>
                  </Stack>
                  {compact && <Box sx={{ mt: 1 }}>{value}</Box>}
                </TableCell>
                {!compact && <TableCell>{value}</TableCell>}
                <TableCell align="right" sx={{ whiteSpace: 'nowrap', pl: 0 }}>
                  {reveal}
                  {copyIt}
                  {compact ? (
                    <ActionsMenu
                      label={`Más acciones de ${s.key}`}
                      actions={[
                        { label: 'Detalles e historial', icon: HistoryRounded, onClick: () => onOpen(s) },
                        canWrite && { label: 'Editar', icon: EditRounded, onClick: () => onEdit(s) },
                        canWrite && { label: 'Eliminar', icon: DeleteRounded, danger: true, onClick: () => onDelete(s) },
                      ]}
                    />
                  ) : (
                    <>
                      <IconAction label={`Detalles e historial de ${s.key}`} icon={HistoryRounded} onClick={() => onOpen(s)} />
                      {canWrite && <IconAction label={`Editar ${s.key}`} icon={EditRounded} onClick={() => onEdit(s)} />}
                      {canWrite && <IconAction label={`Eliminar ${s.key}`} icon={DeleteRounded} onClick={() => onDelete(s)} />}
                    </>
                  )}
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
    </TableContainer>
  );
}
