import FileOpenRounded from '@mui/icons-material/FileOpenRounded';
import { Alert, Box, Button, List, ListItem, ListItemText, MenuItem, Stack, TextField, Typography } from '@mui/material';
import { type DragEvent, useMemo, useState } from 'react';
import type { Environment } from '../../api/types';
import type { Secret } from '../../api/vault';
import { parseEnv } from '../../shared/lib/dotenv';
import { plural } from '../../shared/lib/format';
import { FormDialog } from '../../shared/ui/dialogs';
import { canChange, type Confirmations, ConfirmChanges, EnvTag } from '../../shared/ui/env';
import { Tag } from '../../shared/ui/basics';
import { keepReferences, plan, type Policy } from './logic';
import { announce, useWriter } from './useWriter';

const maxFile = 1024 * 1024;

export function ImportDialog({ env, secrets, onClose }: { env: Environment; secrets: Secret[]; onClose: () => void }) {
  const { apply } = useWriter();
  const [text, setText] = useState('');
  const [policy, setPolicy] = useState<Policy>('overwrite');
  const [confirm, setConfirm] = useState<Confirmations>({});
  const [over, setOver] = useState(false);
  const [problem, setProblem] = useState<string>();

  const { entries, invalid } = useMemo(() => parseEnv(text), [text]);
  const p = useMemo(() => plan(secrets, keepReferences(secrets, entries), policy), [secrets, entries, policy]);
  const total = p.create.length + p.update.length;
  const created = new Set(p.create.map((s) => s.key));
  const kept = new Set(p.unchanged);

  const read = async (file: File | undefined) => {
    if (!file) return;
    setProblem(undefined);
    if (file.size > maxFile) setProblem('El archivo supera 1 MB.');
    else setText(await file.text());
  };
  const drop = (e: DragEvent) => {
    e.preventDefault();
    setOver(false);
    void read(e.dataTransfer.files[0]);
  };
  const submit = async () => {
    const done = await apply([env], (o) => plan(o.secrets, keepReferences(o.secrets, entries), policy), confirm);
    onClose();
    announce(done, (n) => `${plural(n, 'secreto')} en ${env.name}, cifrados en este navegador.`);
  };

  return (
    <FormDialog title="Importar .env" wide submit={total ? `Cifrar e importar ${plural(total, 'secreto')}` : 'Cifrar e importar'} disabled={!total || total > 1000 || !canChange([env], confirm)} onClose={onClose} onSubmit={submit}>
      <Stack direction="row" sx={{ alignItems: 'center', gap: 1 }}><Typography>Destino:</Typography><EnvTag env={env} /></Stack>
      <Box
        onDragOver={(e) => { e.preventDefault(); setOver(true); }} onDragLeave={() => setOver(false)} onDrop={drop}
        sx={{ p: 2, borderRadius: 'var(--md-sys-shape-corner-large)', border: '2px dashed', borderColor: over ? 'primary.main' : 'divider', bgcolor: over ? 'var(--md-sys-color-primary-container)' : 'transparent', transition: 'background-color var(--md-sys-motion-effects-fast)' }}
      >
        <Stack sx={{ gap: 2, alignItems: 'flex-start' }}>
          <Button component="label" variant="outlined" startIcon={<FileOpenRounded />}>
            Elegir archivo
            <input type="file" hidden onChange={(e) => { void read(e.target.files?.[0]); e.target.value = ''; }} />
          </Button>
          <TextField
            label="O arrastra el archivo aquí, o pega su contenido" multiline minRows={3} maxRows={8} fullWidth value={text} onChange={(e) => setText(e.target.value)}
            slotProps={{ htmlInput: { spellCheck: false, autoComplete: 'off', 'data-1p-ignore': true, style: { fontFamily: 'var(--md-ref-typeface-mono)' } } }}
          />
        </Stack>
      </Box>
      {problem && <Alert severity="error">{problem}</Alert>}
      {invalid.length > 0 && <Alert severity="warning">No se entiende {invalid.length === 1 ? 'la línea' : 'las líneas'} {invalid.slice(0, 8).join(', ')}{invalid.length > 8 && '…'}. No se importará.</Alert>}
      {total > 1000 && <Alert severity="error">Importa como máximo 1000 secretos cada vez.</Alert>}
      {entries.length > 0 && (
        <>
          <TextField select label="Si una clave ya existe" value={policy} onChange={(e) => setPolicy(e.target.value as Policy)} fullWidth>
            <MenuItem value="overwrite">Sobrescribir existentes (el valor anterior queda en el historial)</MenuItem>
            <MenuItem value="skip">Omitir existentes</MenuItem>
          </TextField>
          <Box>
            <Typography variant="subtitle2" component="h3">Vista previa: {plural(entries.length, 'clave')}</Typography>
            <List dense sx={{ maxHeight: 260, overflowY: 'auto' }}>
              {entries.map(({ key }) => (
                <ListItem key={key} disableGutters secondaryAction={created.has(key) ? <Tag tone="success">Nueva</Tag> : kept.has(key) ? <Tag>Sin cambios</Tag> : policy === 'skip' ? <Tag>Se omite</Tag> : <Tag tone="warning">Se sobrescribe</Tag>}>
                  <ListItemText primary={key} slotProps={{ primary: { variant: 'mono', noWrap: true, sx: { pr: 12 } } }} />
                </ListItem>
              ))}
            </List>
          </Box>
        </>
      )}
      <ConfirmChanges envs={[env]} value={confirm} onChange={setConfirm} />
    </FormDialog>
  );
}
