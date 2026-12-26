import VisibilityOffRounded from '@mui/icons-material/VisibilityOffRounded';
import VisibilityRounded from '@mui/icons-material/VisibilityRounded';
import { Box, InputAdornment, Stack, TextField, type TextFieldProps, Typography } from '@mui/material';
import { useEffect, useState } from 'react';
import type { FieldErrors, UseFormRegister } from 'react-hook-form';
import { z } from 'zod';
import { labels, minLength, minScore, type Strength, strengthOf } from '../lib/strength';
import { IconAction } from './basics';

export function PasswordField(props: TextFieldProps) {
  const [visible, setVisible] = useState(false);
  return (
    <TextField
      fullWidth
      {...props}
      type={visible ? 'text' : 'password'}
      slotProps={{
        input: {
          endAdornment: (
            <InputAdornment position="end">
              <IconAction label={visible ? 'Ocultar contraseña' : 'Mostrar contraseña'} icon={visible ? VisibilityOffRounded : VisibilityRounded} edge="end" onClick={() => setVisible(!visible)} />
            </InputAdornment>
          ),
        },
        htmlInput: { spellCheck: false, autoCapitalize: 'off', maxLength: 256 },
      }}
    />
  );
}

/** Contraseña maestra nueva: larga, difícil de adivinar y repetida. */
export const newPasswordShape = {
  password: z.string().min(minLength, `Usa al menos ${minLength} caracteres.`),
  confirm: z.string(),
};

export interface NewPassword {
  password: string;
  confirm: string;
}

/** La misma comprobación en todos los formularios que fijan una contraseña. */
export async function checkNewPassword(v: NewPassword, related: string[], fail: (field: 'password' | 'confirm', message: string) => void): Promise<boolean> {
  if (v.password !== v.confirm) {
    fail('confirm', 'Las contraseñas no coinciden.');
    return false;
  }
  const s = await strengthOf(v.password, related);
  if (s.score < minScore) {
    fail('password', s.hint || 'Es fácil de adivinar. Prueba con cuatro o cinco palabras sin relación.');
    return false;
  }
  return true;
}

export function NewPasswordFields({ register, errors, password, related, label = 'Contraseña maestra' }: { register: UseFormRegister<NewPassword>; errors: FieldErrors<NewPassword>; password: string; related: string[]; label?: string }) {
  return (
    <>
      <Box sx={{ width: '100%' }}>
        <PasswordField label={label} autoComplete="new-password" error={!!errors.password} helperText={errors.password?.message ?? 'Mejor una frase larga que símbolos raros. Zek no puede recuperarla por ti.'} {...register('password')} />
        <StrengthMeter password={password} related={related} />
      </Box>
      <PasswordField label="Repite la contraseña" autoComplete="new-password" error={!!errors.confirm} helperText={errors.confirm?.message} {...register('confirm')} />
    </>
  );
}

function StrengthMeter({ password, related }: { password: string; related: string[] }) {
  const [s, setStrength] = useState<Strength | null>(null);
  const words = related.join(' ');
  useEffect(() => {
    if (!password) return;
    let current = true;
    const t = setTimeout(() => void strengthOf(password, words.split(' ')).then((r) => current && setStrength(r)), 150);
    return () => {
      current = false;
      clearTimeout(t);
    };
  }, [password, words]);
  if (!password || !s) return null;
  const score = password.length < minLength ? Math.min(s.score, 1) : s.score;
  const tone = score >= minScore ? 'success' : score === 2 ? 'warning' : 'error';
  return (
    <Stack direction="row" sx={{ alignItems: 'center', gap: 1.5, px: 2, mt: 1 }}>
      <Stack direction="row" aria-hidden sx={{ flex: 1, gap: 0.5 }}>
        {[1, 2, 3, 4].map((i) => (
          <Box key={i} sx={{ flex: 1, height: 6, borderRadius: 3, bgcolor: i <= Math.max(score, 1) ? `var(--md-sys-color-${tone})` : 'var(--md-sys-color-surface-container-highest)', transition: 'background-color var(--md-sys-motion-effects-default)' }} />
        ))}
      </Stack>
      <Typography variant="body2" role="status" sx={{ minWidth: 96 }}>{labels[score]}</Typography>
    </Stack>
  );
}
