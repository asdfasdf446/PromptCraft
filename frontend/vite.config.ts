import { defineConfig, loadEnv } from 'vite';
import solid from 'vite-plugin-solid';

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '');
  const target = `http://${env.VITE_BACKEND_HOST || '127.0.0.1'}:${env.VITE_BACKEND_PORT || '8082'}`;
  return {
    plugins: [solid()],
    server: {
      host: '127.0.0.1',
      port: Number(env.PORT || 5173),
      proxy: {
        '/api/': { target, ws: true },
        '/ws': { target, ws: true },
        '/login': target,
        '/register': target,
        '/guest': target,
        '/health': target
      }
    }
  };
});
