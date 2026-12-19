// HTTP and WebSocket always share the same origin, including under the Vite proxy.
export function uuid(): string {
  if (crypto.randomUUID) return crypto.randomUUID();
  // Local-network HTTP browsers may limit randomUUID to secure contexts.
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6]! & 0x0f) | 0x40;
  bytes[8] = (bytes[8]! & 0x3f) | 0x80;
  const hex = Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('');
  return [hex.slice(0, 8), hex.slice(8, 12), hex.slice(12, 16), hex.slice(16, 20), hex.slice(20)].join('-');
}

type Mode = 'guest' | 'login' | 'register';
async function post(path: Mode, body: object) {
  const response = await fetch('/' + path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(12000)
  });
  if (!response.ok) {
    if (response.status === 409) throw Error('taken_name');
    if (response.status === 401 || response.status === 400) throw Error('credentials');
    throw Error('unavailable');
  }
  return response.json() as Promise<{ token?: string }>;
}

export async function authenticate(mode: Mode, username = '', password = '') {
  const account = { username: username.trim(), password };
  if (mode === 'register') await post(mode, account);
  const { token } = mode === 'guest' ? await post(mode, { uid: uuid() }) : await post('login', account);
  if (!token) throw Error('unavailable');
  if (mode !== 'guest') localStorage.setItem('userToken', token);
  return token;
}
