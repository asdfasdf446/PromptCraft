import { batch, createMemo, createSignal, onCleanup } from 'solid-js';
import { authenticate, uuid } from './auth';
import type { Frame, Unit, WorldState } from './types';
import { applyFrame } from './world';

type Phase = 'menu' | 'connecting' | 'reconnecting' | 'creating' | 'dead' | 'playing';
type Message =
  | Frame
  | { type: 'auth_ok'; unit_id: string }
  | { type: 'need_character' }
  | { type: 'dead'; cause: string }
  | { type: 'practice_paused'; paused: boolean }
  | { type: 'query_result'; unit: Unit }
  | { type: 'query_world_result'; world: WorldState }
  | { type: 'error'; code?: string; message?: string }
  | { type: 'command_result'; request_id?: string; command?: string; status: 'accepted' | 'rejected'; code: string };

export interface LogEntry {
  verb: string;
  message: string;
  ok: boolean;
  tick: number;
  text?: string;
  character?: Unit;
  region?: { tiles:number; units:number };
}

export function createSession() {
  const [phase, setPhase] = createSignal<Phase>('menu');
  const [state, setState] = createSignal<WorldState | null>(null);
  const [id, setId] = createSignal('');
  const [lastLife, setLastLife] = createSignal<Unit>();
  const [guest, setGuest] = createSignal(false);
  const [practice, setPractice] = createSignal(false);
  const [frozen, setFrozen] = createSignal(false);
  const [error, setError] = createSignal('');
  const [cause, setCause] = createSignal('');
  const [pending, setPending] = createSignal(false);
  const [log, setLog] = createSignal<LogEntry[]>([]);
  const [flash, setFlash] = createSignal<LogEntry>();
  const me = createMemo(() => state()?.units.find(unit => unit.id === id()));
  let token = '';
  let socket: WebSocket | undefined;
  let retry = 0, watchdog = 0, notice = 0;
  let attempts = 0;
  let epoch = 0;
  // Accepted commands are removed on final action events. Reconnect never
  // retries mutations but can still identify pending work for the same life.
  const accepted = new Map<string,string>();

  function report(entry: LogEntry) {
    setLog(entries => [entry, ...entries].slice(0, 50));
    setFlash(entry);
    window.clearTimeout(notice);
    notice = window.setTimeout(() => setFlash(undefined), 3200);
  }

  function end(message = '') {
    ++epoch;
    accepted.clear();
    token = '';
    window.clearTimeout(retry);
    window.clearTimeout(watchdog);
    window.clearTimeout(notice);
    const previous = socket;
    socket = undefined;
    previous?.close();
    batch(() => {
      setError(message);
      setState(null);
      setLastLife(undefined);
      setLog([]);
      setFlash(undefined);
      setPending(false);
      setId('');
      setCause('');
      setFrozen(false);
      setPractice(false);
      setPhase('menu');
    });
  }

  function send(packet: object) {
    if (socket?.readyState !== WebSocket.OPEN) return false;
    socket.send(JSON.stringify(packet));
    return true;
  }

  function connect() {
    if (!token) return;
    const ws = new WebSocket((location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/api/v1/ws');
    socket = ws;
    let seq: number | undefined;
    let resync = false;
    const guard = () => {
      window.clearTimeout(watchdog);
      watchdog = window.setTimeout(() => {
        if (ws === socket) ws.close();
      }, 15000);
    };
    guard();
    ws.onopen = () => {
      if (socket === ws) send({ type: 'auth', token, practice:practice() });
    };
    ws.onmessage = event => {
      if (socket !== ws) return;
      let data: Message;
      try {
        data = JSON.parse(event.data);
      } catch {
        end('protocol');
        return;
      }
      if (data.type === 'error') {
        const code = data.code || data.message || 'unavailable';
        if (code === 'auth_failed' && !guest()) localStorage.removeItem('userToken');
        setPending(false);
        if (code === 'duplicate_login' || code === 'auth_failed') {
          end(code);
        } else if (phase() === 'creating') {
          setError(code);
        } else if (phase() === 'playing') {
          report({ verb: '', message: code, ok: false, tick: state()?.tick || 0 });
        } else end(code);
        return;
      }
      if (data.type === 'need_character' || data.type === 'dead') {
        window.clearTimeout(watchdog);
        attempts = 0;
        setPending(false);
        setError('');
        if (data.type === 'dead') {
          if (me()) setLastLife(me());
          setCause(data.cause);
          setPhase('dead');
        } else setPhase('creating');
        return;
      }
      if (data.type === 'auth_ok') {
        if (id() !== data.unit_id) {
          accepted.clear();
          setState(null);
          setLog([]);
          setFlash(undefined);
          setLastLife(undefined);
        }
        seq = undefined;
        setId(data.unit_id);
        setPhase('connecting');
        guard();
        return;
      }
      if (data.type === 'practice_paused') {
        setFrozen(data.paused);
        return;
      }
      if (data.type === 'query_result') {
        report({verb:'query_state',message:'',ok:true,tick:state()?.tick || 0,character:data.unit});
        return;
      }
      if (data.type === 'query_world_result') {
        const {tiles, units, tick} = data.world;
        report({verb:'query_world',message:'',ok:true,tick,region:{tiles:tiles?.length || 0,units:units?.length || 0}});
        return;
      }
      if (data.type === 'command_result') {
        if (data.status === 'accepted' && data.command && data.request_id) {
          if (accepted.size >= 64) accepted.delete(accepted.keys().next().value!);
          accepted.set(data.request_id,data.command);
        } else if (data.status === 'rejected') {
          report({verb: data.command || '', message: data.code, ok: false, tick: state()?.tick || 0});
        }
        return;
      }
      if (data.type !== 'delta' && data.type !== 'snapshot') return;
      if (data.type === 'delta') {
        if (resync) return;
        if (seq !== undefined && data.seq <= seq) return;
        if (seq === undefined || seq + 1 !== data.seq) {
          resync = true;
          send({type: 'sync'});
          guard();
          return;
        }
      }
      resync = false;
      seq = data.seq;
      const next = applyFrame(state(), data);
      const local = next.units.find(unit => unit.id === id());
      const death = next.deaths.find(d => d.unit_id === id());
      if (me() && !local) setLastLife(me());
      batch(() => {
        setState(next);
        if (local) {
          window.clearTimeout(watchdog);
          attempts = 0;
          setError('');
          setPending(false);
          setPhase('playing');
        } else if (death) {
          setCause(death.cause);
          setPhase('dead');
        }
        for (const a of next.actions) {
          if (a.unit_id !== id() || (a.action === 'move' && a.success && !a.request_id && !a.text)) continue;
          const command = a.request_id && accepted.get(a.request_id);
          if (a.request_id) accepted.delete(a.request_id);
          report({ verb: command || a.action, message: a.message, text: a.text, ok: a.success, tick: next.tick });
        }
      });
    };
    ws.onclose = () => {
      if (socket !== ws || !token) return;
      window.clearTimeout(watchdog);
      socket = undefined;
      setPending(false);
      if (practice()) return end('practice_ended');
      setPhase('reconnecting');
      // Resume by reauthenticating and replacing the entire observation.
      // Never replay a mutation with uncertain delivery.
      retry = window.setTimeout(connect, Math.min(30000, 1000 * 2 ** attempts++));
    };
  }

  async function enter(mode: 'guest' | 'login' | 'register' | 'resume' | 'practice', username?: string, password?: string) {
    if (pending()) return;
    const attempt = ++epoch;
    setError('');
    setPending(true);
    setPractice(mode === 'practice');
    setGuest(mode === 'guest' || mode === 'practice');
    try {
      const value = mode === 'resume' ? localStorage.getItem('userToken') : await authenticate(mode === 'practice' ? 'guest' : mode, username, password);
      if (attempt !== epoch) return;
      if (!value) throw Error('auth_failed');
      token = value;
      attempts = 0;
      setPhase('connecting');
      connect();
    } catch (e) {
      const code = e instanceof Error ? e.message : '';
      if (attempt === epoch) end(['auth_failed','taken_name','credentials'].includes(code) ? code : 'unavailable');
    }
  }

  function create(model: string) {
    setError('');
    if (send({ type: 'create_character', model })) {
      setPending(true);
      window.clearTimeout(watchdog);
      watchdog = window.setTimeout(() => {
        if (pending() && phase() === 'creating') socket?.close();
      }, 15000);
    }
  }

  function command(input: string) {
    if (phase() !== 'playing' || !id()) return false;
    const commands = input.split(';').map(s => s.trim()).filter(Boolean);
    if (commands.length > 10 || commands.length < 1) {
      report({ verb: '', message: 'invalid_batch', ok: false, tick: state()?.tick || 0 });
      return false;
    }
    for (const raw of commands) {
      if (!send({ type: 'command', command: raw, unit_id: id(), request_id: uuid() })) {
        report({verb: raw, message: 'unavailable', ok: false, tick: state()?.tick || 0});
        return false;
      }
    }
    return true;
  }

  function freeze() {
    if (practice() && send({type:'practice_pause',paused:!frozen()})) setFrozen(!frozen());
  }

  function restart() {
    if (practice() && send({type:'practice_reset'})) {
      setFrozen(false);
      setPhase('connecting');
    }
  }

  function logout() {
    if (!guest()) localStorage.removeItem('userToken');
    end();
  }

  onCleanup(() => end());
  return { phase, id, state, me, lastLife, guest, practice, frozen, freeze, restart, error, cause, pending, log, flash, enter, create, command, logout, end,
    respawn: () => { setError(''); setPhase('creating'); }, clearError: () => setError('') };
}

export type Session = ReturnType<typeof createSession>;
