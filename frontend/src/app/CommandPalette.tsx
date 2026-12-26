import FolderOpenRounded from '@mui/icons-material/FolderOpenRounded';
import KeyRounded from '@mui/icons-material/KeyRounded';
import LockRounded from '@mui/icons-material/LockRounded';
import PersonRounded from '@mui/icons-material/PersonRounded';
import SearchRounded from '@mui/icons-material/SearchRounded';
import ShieldRounded from '@mui/icons-material/ShieldRounded';
import type { SvgIconComponent } from '@mui/icons-material';
import { Box, Dialog, InputBase, Stack, Typography } from '@mui/material';
import { useQueryClient } from '@tanstack/react-query';
import { type KeyboardEvent, useId, useState } from 'react';
import { useNavigate } from 'react-router';
import { useCurrentOrg, useProjects } from '../api/hooks';
import { VAULT } from '../api/query';
import type { Project } from '../api/types';
import type { OpenEnvironment } from '../api/vault';
import { lockEverywhere } from '../shared/hooks/useAutoLock';
import { matches } from '../shared/ui/SearchField';
import { useUi } from '../stores/ui';

interface Item {
  id: string;
  icon: SvgIconComponent;
  text: string;
  detail: string;
  run: () => void;
}

/** Busca proyectos, secciones y claves ya descifradas. Los valores no se buscan. */
export function CommandPalette() {
  const open = useUi((s) => s.paletteOpen);
  const setOpen = useUi((s) => s.setPalette);
  if (!open) return null;
  return <Palette onClose={() => setOpen(false)} />;
}

function useItems(): Item[] {
  const navigate = useNavigate();
  const client = useQueryClient();
  const org = useCurrentOrg();
  const projects = useProjects(org?.blocked ? undefined : org?.id).data ?? [];
  const go = (to: string, state?: unknown) => () => void navigate(to, { state });
  const items: Item[] = projects.map((p) => ({ id: p.id, icon: FolderOpenRounded, text: p.name, detail: 'Proyecto', run: go(`/projects/${p.id}/secrets`) }));
  for (const [, env] of client.getQueriesData<OpenEnvironment>({ queryKey: [VAULT, 'env', org?.id] })) {
    if (!env) continue;
    const project = client.getQueryData<Project>(['project', env.ref.org, env.ref.project]);
    const e = project?.environments.find((x) => x.id === env.ref.env);
    if (!e) continue;
    for (const s of env.secrets) items.push({ id: s.id, icon: KeyRounded, text: s.key, detail: `${project?.name ?? ''}, ${e.name}`, run: go(`/projects/${env.ref.project}/secrets?env=${e.slug}`, { secret: s.id }) });
  }
  items.push(
    { id: 'keys', icon: ShieldRounded, text: 'Claves y recuperación', detail: 'Ir a', run: go('/security/keys') },
    { id: 'account', icon: PersonRounded, text: 'Tu cuenta', detail: 'Ir a', run: go('/settings/account') },
    { id: 'lock', icon: LockRounded, text: 'Bloquear bóveda ahora', detail: 'Acción', run: lockEverywhere },
  );
  return items;
}

function Palette({ onClose }: { onClose: () => void }) {
  const id = useId();
  const items = useItems();
  const [text, setText] = useState('');
  const [at, setAt] = useState(0);
  const found = items.filter((i) => matches(text, i.text, i.detail)).slice(0, 50);
  const current = Math.min(at, found.length - 1);
  const choose = (i: Item | undefined) => {
    if (!i) return;
    onClose();
    i.run();
  };
  const onKey = (e: KeyboardEvent) => {
    const step = { ArrowDown: 1, ArrowUp: -1 }[e.key];
    if (step && found.length) {
      e.preventDefault();
      const next = (current + step + found.length) % found.length;
      setAt(next);
      document.getElementById(`${id}-${next}`)?.scrollIntoView({ block: 'nearest' });
    }
    if (e.key === 'Enter') {
      e.preventDefault();
      choose(found[current]);
    }
  };
  return (
    <Dialog open onClose={onClose} aria-label="Buscar" maxWidth="sm" fullWidth sx={{ '& .MuiDialog-container': { alignItems: 'flex-start', pt: '10vh' } }}>
      <Stack direction="row" sx={{ alignItems: 'center', gap: 2, px: 3, minHeight: 72, borderBottom: '1px solid', borderColor: 'divider' }}>
        <SearchRounded />
        <InputBase
          autoFocus fullWidth placeholder="Buscar proyectos y claves" value={text} onChange={(e) => { setText(e.target.value); setAt(0); }} onKeyDown={onKey}
          slotProps={{ input: { role: 'combobox', 'aria-label': 'Buscar proyectos y claves', 'aria-expanded': true, 'aria-controls': id, 'aria-activedescendant': found.length ? `${id}-${current}` : undefined, autoComplete: 'off', spellCheck: false } }}
        />
      </Stack>
      <Box component="ul" id={id} role="listbox" aria-label="Resultados" sx={{ listStyle: 'none', m: 0, p: 1, overflowY: 'auto', maxHeight: '50vh' }}>
        {found.map((item, i) => (
          <Stack
            component="li" direction="row" key={item.id} id={`${id}-${i}`} role="option" aria-selected={i === current} onClick={() => choose(item)} onMouseMove={() => setAt(i)}
            sx={{ alignItems: 'center', gap: 2, px: 2, minHeight: 56, cursor: 'pointer', borderRadius: 'var(--md-sys-shape-corner-large)', '&[aria-selected=true]': { bgcolor: 'var(--md-sys-color-secondary-container)', color: 'var(--md-sys-color-on-secondary-container)' } }}
          >
            <item.icon />
            <Typography noWrap sx={{ flex: 1 }}>{item.text}</Typography>
            <Typography variant="body2" noWrap sx={{ maxWidth: '45%' }}>{item.detail}</Typography>
          </Stack>
        ))}
        {found.length === 0 && <Typography color="textSecondary" sx={{ p: 2 }}>Sin resultados. Las claves aparecen al abrir su entorno.</Typography>}
      </Box>
    </Dialog>
  );
}
