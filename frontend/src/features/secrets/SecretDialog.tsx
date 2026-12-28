import { zodResolver } from '@hookform/resolvers/zod';
import VisibilityOffRounded from '@mui/icons-material/VisibilityOffRounded';
import VisibilityRounded from '@mui/icons-material/VisibilityRounded';
import { Autocomplete, Checkbox, Chip, FormControl, FormControlLabel, FormGroup, FormHelperText, FormLabel, InputAdornment, TextField } from '@mui/material';
import { useState } from 'react';
import { Controller, useForm, useWatch } from 'react-hook-form';
import { z } from 'zod';
import type { Environment } from '../../api/types';
import type { Secret } from '../../api/vault';
import { plural } from '../../shared/lib/format';
import { envName } from '../../shared/lib/dotenv';
import { IconAction } from '../../shared/ui/basics';
import { FormDialog } from '../../shared/ui/dialogs';
import { canChange, type Confirmations, ConfirmChanges } from '../../shared/ui/env';
import { useProjectContext } from '../projects/ProjectLayout';
import { edit, strictName, toName } from './logic';
import { announce, useWriter } from './useWriter';

const maxBytes = 200 * 1024;

const schema = (original?: string) =>
  z.object({
    key: z
      .string()
      .min(1, 'Escribe el nombre de la clave.')
      .max(256, 'Máximo 256 caracteres.')
      .refine((k) => strictName.test(k) || (k === original && envName.test(k)), 'Usa mayúsculas, números y guiones bajos, sin empezar por un número.'),
    value: z.string().refine((v) => new Blob([v]).size <= maxBytes, 'El valor no puede superar 200 KB.'),
    tags: z.array(z.string().trim().min(1).max(40, 'Cada etiqueta admite 40 caracteres.')).max(20, 'Máximo 20 etiquetas.'),
    comment: z.string().max(4000, 'Máximo 4000 caracteres.'),
    renew_at: z.string().refine((d) => d === '' || /^\d{4}-\d\d-\d\d$/.test(d), 'Escribe una fecha completa.'),
    envs: z.array(z.string()).min(1, 'Elige al menos un entorno.'),
  });

export function SecretDialog({ env, secret, tags, onClose }: { env: Environment; secret?: Secret; tags: string[]; onClose: () => void }) {
  const project = useProjectContext();
  const { apply } = useWriter();
  const writable = project.environments.filter((e) => e.can_write && e.has_key);
  const [visible, setVisible] = useState(!secret);
  const [confirm, setConfirm] = useState<Confirmations>({});
  const { register, control, handleSubmit, setError, formState } = useForm({
    resolver: zodResolver(schema(secret?.key)),
    defaultValues: { key: secret?.key ?? '', value: secret?.value ?? '', tags: secret?.tags ?? [], comment: secret?.comment ?? '', renew_at: secret?.renew_at ?? '', envs: [env.id] },
  });
  const { errors } = formState;
  const chosen = useWatch({ control, name: 'envs' });
  const targets = writable.filter((e) => chosen.includes(e.id));

  const save = async () => {
    let failure: unknown;
    await handleSubmit(async ({ envs, ...data }) => {
      const taken: string[] = [];
      try {
        const done = await apply(writable.filter((e) => envs.includes(e.id)), ({ secrets }, e) => {
          const clash = secrets.find((s) => s.key === data.key);
          // Al editar se busca por el nombre que tenía; al crear, un nombre repetido es un error.
          const current = secret && (e.id === env.id ? secrets.find((s) => s.id === secret.id) : secrets.find((s) => s.key === secret.key));
          if (clash && clash.id !== current?.id) {
            taken.push(e.name);
            return {};
          }
          return current ? edit(current, data) : { create: [data] };
        }, confirm);
        if (taken.length) {
          setError('key', { message: `Ya existe en ${taken.join(' y ')}. Edítala allí o usa otro nombre.` });
          return;
        }
        announce(done, (n) => (secret ? `${data.key} actualizada en ${plural(n, 'entorno')}.` : `${data.key} cifrada y guardada en ${plural(n, 'entorno')}.`));
        onClose();
      } catch (e) {
        failure = e;
      }
    })();
    if (failure) throw failure as Error;
  };

  return (
    <FormDialog title={secret ? `Editar ${secret.key}` : 'Nuevo secreto'} submit="Guardar y cifrar" wide onClose={onClose} onSubmit={save} disabled={!canChange(targets, confirm)}>
      <Controller
        control={control} name="key"
        render={({ field }) => (
          <TextField
            {...field} onChange={(e) => field.onChange(e.target.value === secret?.key ? e.target.value : toName(e.target.value))}
            label="Clave" placeholder="DATABASE_URL" required autoFocus={!secret} fullWidth error={!!errors.key} helperText={errors.key?.message ?? 'El nombre también se cifra.'}
            slotProps={{ htmlInput: { spellCheck: false, autoCapitalize: 'characters', autoComplete: 'off', style: { fontFamily: 'var(--md-ref-typeface-mono)' } } }}
          />
        )}
      />
      <TextField
        label="Valor" multiline minRows={2} maxRows={12} fullWidth autoFocus={!!secret} error={!!errors.value} helperText={errors.value?.message ?? 'Admite varias líneas y otros secretos de este entorno: ${{NOMBRE}}.'} {...register('value')}
        slotProps={{
          htmlInput: { spellCheck: false, autoComplete: 'off', autoCapitalize: 'off', 'data-1p-ignore': true, 'data-lpignore': 'true', style: { fontFamily: 'var(--md-ref-typeface-mono)', ...(!visible && { WebkitTextSecurity: 'disc' }) } },
          input: { endAdornment: <InputAdornment position="end"><IconAction label={visible ? 'Ocultar valor' : 'Mostrar valor'} icon={visible ? VisibilityOffRounded : VisibilityRounded} edge="end" onClick={() => setVisible(!visible)} /></InputAdornment> },
        }}
      />
      <FormControl component="fieldset" error={!!errors.envs}>
        <FormLabel component="legend">Entornos donde aplicarlo</FormLabel>
        <Controller
          control={control} name="envs"
          render={({ field }) => (
            <FormGroup row>
              {writable.map((e) => (
                <FormControlLabel key={e.id} label={e.name} control={<Checkbox checked={field.value.includes(e.id)} onChange={(_, on) => field.onChange(on ? [...field.value, e.id] : field.value.filter((x) => x !== e.id))} />} />
              ))}
            </FormGroup>
          )}
        />
        {errors.envs && <FormHelperText>{errors.envs.message}</FormHelperText>}
      </FormControl>
      <Controller
        control={control} name="tags"
        render={({ field }) => (
          <Autocomplete
            multiple freeSolo autoSelect options={tags} value={field.value} onChange={(_, v) => field.onChange([...new Set(v.map((t) => t.trim()).filter(Boolean))])}
            renderValue={(value, props) => value.map((t, i) => { const { key, ...rest } = props({ index: i }); return <Chip key={key} label={t} {...rest} />; })}
            renderInput={(p) => <TextField {...p} label="Etiquetas" placeholder={field.value.length ? '' : 'Database, Payments…'} error={!!errors.tags} helperText={errors.tags?.message ?? errors.tags?.[0]?.message} />}
          />
        )}
      />
      <TextField label="Comentario (opcional)" multiline minRows={1} maxRows={6} fullWidth error={!!errors.comment} helperText={errors.comment?.message ?? 'Se cifra junto al valor.'} {...register('comment')} />
      <TextField
        label="Renovar antes del (opcional)" type="date" fullWidth error={!!errors.renew_at} helperText={errors.renew_at?.message ?? 'Zek avisará dos semanas antes. La fecha también se cifra.'} {...register('renew_at')}
        slotProps={{ inputLabel: { shrink: true } }}
      />
      <ConfirmChanges envs={targets} value={confirm} onChange={setConfirm} />
    </FormDialog>
  );
}
