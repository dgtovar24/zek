import MoreVertRounded from '@mui/icons-material/MoreVertRounded';
import type { SvgIconComponent } from '@mui/icons-material';
import { Menu, MenuItem } from '@mui/material';
import { useState } from 'react';
import { IconAction } from './basics';

export interface Action {
  label: string;
  icon: SvgIconComponent;
  onClick: () => void;
  danger?: boolean;
  disabled?: boolean;
}

/** Menú «más acciones» de una fila o tarjeta. */
export function ActionsMenu({ label, actions }: { label: string; actions: (Action | false | undefined)[] }) {
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  return (
    <>
      <IconAction label={label} icon={MoreVertRounded} aria-haspopup="menu" aria-expanded={!!anchor} onClick={(e) => setAnchor(e.currentTarget)} />
      <Menu open={!!anchor} anchorEl={anchor} onClose={() => setAnchor(null)} anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }} transformOrigin={{ vertical: 'top', horizontal: 'right' }}>
        {actions.filter((a) => !!a).map(({ label: name, icon: Icon, onClick, danger, disabled }) => (
          <MenuItem
            key={name} disabled={!!disabled} sx={danger ? { color: 'error.main' } : undefined}
            onClick={() => {
              setAnchor(null);
              onClick();
            }}
          >
            <Icon fontSize="small" /> {name}
          </MenuItem>
        ))}
      </Menu>
    </>
  );
}
