import {defineConfig} from 'vite';
import {reactRouter} from '@react-router/dev/vite';

export default defineConfig({
  plugins: [reactRouter()],
  resolve: {
    tsconfigPaths: true,
  },
  build: {
    assetsInlineLimit: 0,
  },
});
