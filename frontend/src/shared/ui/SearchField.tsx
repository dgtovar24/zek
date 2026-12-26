import CloseRounded from '@mui/icons-material/CloseRounded';
import SearchRounded from '@mui/icons-material/SearchRounded';
import { InputAdornment, TextField } from '@mui/material';
import { IconAction } from './basics';

/** Filtro en memoria. Lo que se escribe aquí nunca sale del navegador. */
export function SearchField({ label, value, onChange }: { label: string; value: string; onChange: (v: string) => void }) {
  return (
    <TextField
      type="search" placeholder={label} value={value} onChange={(e) => onChange(e.target.value)}
      sx={{ flex: '1 1 240px', maxWidth: 480, '& .MuiInputBase-root': { borderRadius: 'var(--md-sys-shape-corner-full)' }, '& input::-webkit-search-cancel-button': { display: 'none' } }}
      slotProps={{
        htmlInput: { 'aria-label': label, autoComplete: 'off', spellCheck: false },
        input: {
          startAdornment: <InputAdornment position="start"><SearchRounded /></InputAdornment>,
          endAdornment: value && <InputAdornment position="end"><IconAction label="Borrar búsqueda" icon={CloseRounded} edge="end" onClick={() => onChange('')} /></InputAdornment>,
        },
      }}
    />
  );
}

/** Coincidencia sin distinguir mayúsculas ni tildes. */
const fold = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
export const matches = (query: string, ...fields: string[]): boolean => {
  const q = fold(query.trim());
  return !q || fields.some((f) => fold(f).includes(q));
};
