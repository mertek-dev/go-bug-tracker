import { defineConfig } from 'vite';
import { devtools } from '@tanstack/devtools-vite';

import { tanstackRouter } from '@tanstack/router-plugin/vite';

import viteReact from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

const config = defineConfig({
  resolve: {
    tsconfigPaths: true,
    dedupe: ['@tanstack/react-router', '@tanstack/router-core'],
  },
  server: {
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
    },
  },
  plugins: [
    devtools(),
    tailwindcss(),
    tanstackRouter({ target: 'react', autoCodeSplitting: true }),
    viteReact(),
  ],
  build: {
    rollupOptions: {
      output: {
        manualChunks: (id) => {
          if (id?.includes('node_modules')) {
            return id.match(/node_modules\/(.*?)(\/|$)/)?.[1];
          }
          return null;
        },
      },
    },
    commonjsOptions: {
      transformMixedEsModules: true,
    },
  },
});

export default config;
