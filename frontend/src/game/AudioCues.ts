import type { Action } from '../network/types';

// Audio starts only inside a user gesture. Losing autoplay permission must
// never block interaction or leave behind a running audio graph.
export class AudioCues {
  private context?: AudioContext;

  unlock() {
    if (typeof AudioContext === 'undefined') return;
    try {
      this.context ??= new AudioContext();
      if (this.context.state === 'suspended') void this.context.resume().catch(() => {});
    } catch { /* Browsers can reject new audio contexts. */ }
  }

  private chime(pitch: number, length: number, volume: number, delay = 0) {
    const ctx = this.context;
    if (!ctx || ctx.state !== 'running') return;
    const oscillator = ctx.createOscillator(), envelope = ctx.createGain();
    const at = ctx.currentTime + delay;
    oscillator.type = 'sine';
    oscillator.frequency.setValueAtTime(pitch, at);
    oscillator.frequency.exponentialRampToValueAtTime(pitch * 0.92, at + length);
    envelope.gain.setValueAtTime(0, at);
    envelope.gain.linearRampToValueAtTime(volume, at + 0.009);
    envelope.gain.exponentialRampToValueAtTime(0.0001, at + length);
    oscillator.connect(envelope).connect(ctx.destination);
    oscillator.start(at);
    oscillator.stop(at + length);
  }

  play(action: Action) {
    if (!action.success) this.chime(148, 0.18, 0.038);
    else if (action.action === 'move') this.chime(95, 0.072, 0.034);
    else if (action.action === 'attack') this.chime(121, 0.13, 0.09);
    else {
      this.chime(620, 0.22, 0.023);
      this.chime(932, 0.31, 0.016, 0.067);
    }
  }

  dispose() {
    void this.context?.close().catch(() => {});
    this.context = undefined;
  }
}
