import { defineConfig, loadEnv } from 'vite';
import solid from 'vite-plugin-solid';

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '');
  const port = parseInt(env.PORT || '5173');
  const backendPort = env.VITE_BACKEND_PORT || '8081';

  return {
    plugins: [solid()],
    server: {
      host: '0.0.0.0',
      port: port,
      proxy: {
        '/ws': {
          target: `ws://localhost:${backendPort}`,
          ws: true
        }
      }
    }
  };
});
