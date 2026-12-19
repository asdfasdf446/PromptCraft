import type { Frame, Unit, WorldState } from './types';

// Delta tiles, when present, replace the visible area. Never keep out-of-sight
// entities in the live view. Only the current frame owns its action events.
export function applyFrame(previous: WorldState | null, frame: Frame): WorldState {
  const base = frame.type === 'delta' ? previous : null;
  const byId = new Map<string, Unit>(base?.units.map(unit => [unit.id, unit]));
  for (const id of frame.removed ?? []) byId.delete(id);
  for (const unit of frame.units ?? []) byId.set(unit.id, unit);
  return {
    tick: frame.tick, size: frame.size || base?.size || 64,
    tiles: frame.tiles ?? base?.tiles ?? [],
    units: [...byId.values()],
    actions: frame.actions ?? [],
    deaths: frame.deaths ?? [],
  };
}
