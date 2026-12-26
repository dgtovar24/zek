import createCache from '@emotion/cache';
import { CacheProvider } from '@emotion/react';
import { CssBaseline, ThemeProvider } from '@mui/material';
import { QueryClientProvider } from '@tanstack/react-query';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { RouterProvider } from 'react-router/dom';
import '@fontsource-variable/roboto-flex/index.css';
import '@fontsource-variable/roboto-mono/index.css';
import './theme/tokens.css';
import './theme/base.css';
import { setUnauthorizedHandler } from './api/client';
import { endSession, queryClient } from './api/query';
import { router } from './app/router';
import { theme } from './theme/theme';

// El servidor pone un nonce distinto en cada carga: la CSP no admite más estilos.
const nonce = document.querySelector<HTMLMetaElement>('meta[name="csp-nonce"]')?.content;
const cache = createCache({ key: 'zk', prepend: true, ...(nonce && { nonce }) });

setUnauthorizedHandler(endSession);

const root = document.getElementById('root');
if (root) {
  createRoot(root).render(
    <StrictMode>
      <CacheProvider value={cache}>
        <ThemeProvider theme={theme}>
          <CssBaseline />
          <QueryClientProvider client={queryClient}>
            <RouterProvider router={router} />
          </QueryClientProvider>
        </ThemeProvider>
      </CacheProvider>
    </StrictMode>,
  );
}
