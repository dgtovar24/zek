import { createTheme, type Theme } from '@mui/material/styles';
import type { CSSProperties } from 'react';

declare module '@mui/material/styles' {
  interface TypographyVariants { mono: CSSProperties }
  interface TypographyVariantsOptions { mono?: CSSProperties }
}
declare module '@mui/material/Typography' {
  interface TypographyPropsVariantOverrides { mono: true }
}

const c = (role: string) => `var(--md-sys-color-${role})`;
const corner = (size: string) => `var(--md-sys-shape-corner-${size})`;
const type = (role: string) => ({ font: `var(--md-sys-typescale-${role})`, letterSpacing: `var(--md-sys-typescale-${role}-tracking)` });
const spatial = 'var(--md-sys-motion-spatial-fast)';
const effects = 'var(--md-sys-motion-effects-default)';

const role = (name: string) => ({ main: c(name), light: c(`${name}-container`), dark: c(`on-${name}-container`), contrastText: c(`on-${name}`) });

/** Traduce los tokens de Material 3 a MUI. Aquí no hay valores visuales propios. */
export const theme: Theme = createTheme({
  cssVariables: { nativeColor: true },
  palette: {
    primary: role('primary'),
    secondary: role('secondary'),
    error: role('error'),
    warning: role('warning'),
    success: role('success'),
    info: role('tertiary'),
    background: { default: c('surface'), paper: c('surface-container-low') },
    text: { primary: c('on-surface'), secondary: c('on-surface-variant'), disabled: `color-mix(in srgb, ${c('on-surface')} 38%, transparent)` },
    divider: c('outline-variant'),
    action: { active: c('on-surface-variant') },
  },
  typography: {
    fontFamily: 'var(--md-ref-typeface-plain)',
    h1: type('headline-large'),
    h2: type('headline-small'),
    h3: type('title-large'),
    h4: type('title-medium'),
    subtitle1: type('title-medium'),
    subtitle2: type('title-small'),
    body1: type('body-large'),
    body2: type('body-medium'),
    caption: type('body-small'),
    button: { ...type('label-large'), textTransform: 'none' },
    mono: { fontFamily: 'var(--md-ref-typeface-mono)', fontSize: '0.9375rem', overflowWrap: 'anywhere' },
  },
  shape: { borderRadius: 12 },
  components: {
    // MUI los dibuja como <h6>, que rompe el orden de los encabezados.
    MuiTypography: { defaultProps: { variantMapping: { subtitle1: 'p', subtitle2: 'p' } } },
    MuiButton: {
      defaultProps: { disableElevation: true },
      styleOverrides: {
        root: {
          minHeight: 40,
          padding: '4px 16px',
          borderRadius: 'var(--md-comp-button-shape)',
          transition: `border-radius ${spatial}, background-color ${effects}, box-shadow ${effects}`,
          '&:active': { borderRadius: corner('small') },
          '&::after': { content: '""', position: 'absolute', inset: '50% 0 auto', height: 48, transform: 'translateY(-50%)' },
          variants: [
            { props: { variant: 'outlined' }, style: { borderColor: c('outline-variant'), color: c('on-surface-variant') } },
            { props: { variant: 'outlined', color: 'error' }, style: { borderColor: c('error'), color: c('error') } },
            { props: { size: 'large' }, style: { minHeight: 56, padding: '4px 24px', font: 'var(--md-sys-typescale-title-medium)' } },
            {
              // Botón tonal de Material 3.
              props: { variant: 'contained', color: 'secondary' },
              style: {
                backgroundColor: c('secondary-container'),
                color: c('on-secondary-container'),
                '&:hover': { backgroundColor: `color-mix(in srgb, ${c('on-secondary-container')} 8%, ${c('secondary-container')})` },
              },
            },
          ],
        },
      },
    },
    MuiIconButton: {
      styleOverrides: {
        root: {
          width: 48,
          height: 48,
          color: c('on-surface-variant'),
          transition: `border-radius ${spatial}, background-color ${effects}`,
          '&:active': { borderRadius: corner('small') },
        },
      },
    },
    MuiToggleButtonGroup: { styleOverrides: { root: { gap: 2 }, grouped: { border: 0 } } },
    MuiToggleButton: {
      styleOverrides: {
        root: {
          minHeight: 40,
          padding: '4px 16px',
          gap: 8,
          border: 0,
          textTransform: 'none',
          backgroundColor: c('secondary-container'),
          color: c('on-secondary-container'),
          borderRadius: `${corner('small')} !important`,
          transition: `border-radius ${spatial}, background-color ${effects}`,
          '&:hover': { backgroundColor: `color-mix(in srgb, ${c('on-secondary-container')} 8%, ${c('secondary-container')})` },
          '&.Mui-selected, &.Mui-selected:hover': { backgroundColor: c('primary'), color: c('on-primary'), borderRadius: `${corner('full')} !important` },
        },
      },
    },
    MuiOutlinedInput: {
      styleOverrides: { root: { borderRadius: corner('large') }, notchedOutline: { borderColor: c('outline') } },
    },
    MuiFormHelperText: { styleOverrides: { root: { ...type('body-small'), marginInline: 16 } } },
    MuiDialog: {
      defaultProps: { fullWidth: true, maxWidth: 'sm' },
      styleOverrides: { paper: { borderRadius: corner('extra-large'), backgroundColor: c('surface-container-high'), backgroundImage: 'none', boxShadow: 'none' } },
    },
    MuiDialogTitle: { styleOverrides: { root: { ...type('headline-small'), padding: '24px 24px 16px' } } },
    MuiDialogActions: { styleOverrides: { root: { padding: '16px 24px 24px', gap: 8, flexWrap: 'wrap', '& > :not(style) ~ :not(style)': { marginLeft: 0 } } } },
    MuiDrawer: { styleOverrides: { paper: { backgroundColor: c('surface-container-low'), backgroundImage: 'none', border: 0 } } },
    MuiPaper: { styleOverrides: { root: { backgroundImage: 'none' }, outlined: { borderColor: c('outline-variant'), backgroundColor: c('surface') } } },
    MuiCard: {
      defaultProps: { variant: 'outlined' },
      styleOverrides: { root: { borderRadius: corner('large'), borderColor: c('outline-variant'), backgroundColor: c('surface') } },
    },
    MuiMenu: {
      styleOverrides: {
        paper: { borderRadius: corner('large'), backgroundColor: c('surface-container-low'), boxShadow: 'var(--md-sys-elevation-2)', minWidth: 200 },
        list: { padding: 4 },
      },
    },
    MuiMenuItem: { styleOverrides: { root: { minHeight: 44, borderRadius: corner('small'), gap: 12, ...type('label-large') } } },
    MuiChip: { styleOverrides: { root: { height: 32, borderRadius: corner('medium'), ...type('label-large') }, sizeSmall: { height: 28, borderRadius: corner('small') } } },
    MuiAlert: {
      styleOverrides: {
        root: {
          borderRadius: corner('large'),
          ...type('body-medium'),
          variants: (['error', 'warning', 'success', 'info'] as const).map((severity) => ({
            props: { severity },
            style: {
              backgroundColor: c(severity === 'info' ? 'secondary-container' : `${severity}-container`),
              color: c(severity === 'info' ? 'on-secondary-container' : `on-${severity}-container`),
              '& .MuiAlert-icon': { color: 'inherit' },
            },
          })),
        },
        action: { alignItems: 'center', paddingTop: 0, marginRight: 0 },
      },
    },
    MuiSnackbarContent: { styleOverrides: { root: { borderRadius: corner('extra-small'), backgroundColor: c('inverse-surface'), color: c('inverse-on-surface'), ...type('body-medium') } } },
    MuiTooltip: {
      defaultProps: { enterDelay: 400 },
      styleOverrides: { tooltip: { borderRadius: corner('extra-small'), backgroundColor: c('inverse-surface'), color: c('inverse-on-surface'), ...type('body-small') } },
    },
    MuiTableCell: {
      styleOverrides: {
        root: { borderColor: c('outline-variant'), ...type('body-medium') },
        head: { color: c('on-surface-variant'), ...type('label-large') },
      },
    },
    MuiTab: { styleOverrides: { root: { textTransform: 'none', minHeight: 48, ...type('title-small') } } },
    MuiSwitch: {
      styleOverrides: {
        root: { width: 52, height: 32, padding: 0, margin: 8, overflow: 'visible' },
        track: { borderRadius: 16, opacity: 1, boxSizing: 'border-box', border: `2px solid ${c('outline')}`, backgroundColor: c('surface-container-highest') },
        thumb: { width: 16, height: 16, margin: 8, boxShadow: 'none', backgroundColor: c('outline'), transition: `width ${spatial}, height ${spatial}, margin ${spatial}` },
        switchBase: {
          padding: 0,
          '&.Mui-checked': {
            transform: 'translateX(20px)',
            '& + .MuiSwitch-track': { opacity: 1, backgroundColor: c('primary'), borderColor: c('primary') },
            '& .MuiSwitch-thumb': { width: 24, height: 24, margin: 4, backgroundColor: c('on-primary') },
          },
          '&.Mui-disabled + .MuiSwitch-track': { opacity: 0.38 },
        },
      },
    },
    MuiListItemButton: {
      styleOverrides: { root: { '&.Mui-selected, &.Mui-selected:hover': { backgroundColor: c('secondary-container'), color: c('on-secondary-container'), '& .MuiListItemIcon-root': { color: 'inherit' } } } },
    },
    MuiListItemIcon: { styleOverrides: { root: { color: c('on-surface-variant'), minWidth: 40 } } },
    MuiLinearProgress: { styleOverrides: { root: { borderRadius: 2, backgroundColor: c('secondary-container') } } },
    MuiSkeleton: { styleOverrides: { root: { backgroundColor: c('surface-container-high') } } },
    MuiLink: { defaultProps: { underline: 'hover' } },
  },
});
