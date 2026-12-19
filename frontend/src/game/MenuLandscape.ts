import type { Unit, WorldState } from '../network/types';
import { noise } from './Terrain';

// A separate diorama. The login screen never needs access to a live world.
export function menuLandscape(): WorldState {
  const view: WorldState = { tick: 1800, size: 32, tiles: [], units: [], actions: [], deaths: [] };
  function prop(kind: Unit['kind'], grid_x: number, grid_y: number, model = '') {
    view.units.push({ kind, grid_x, grid_y, model, id: 'preview-' + view.units.length, name: '', hp: 100, stack_level: 0 });
  }
  prop('player', 2, -1, 'animal-bunny.glb');
  prop('player', 3, 1, 'animal-chick.glb');
  prop('campfire', 3, 0);
  prop('shelter', 3, -2);
  prop('wood', 4, -1);
  prop('apple', 1, 1);
  prop('tree', 1, -4);
  prop('tree', 5, -3);
  prop('tree', 6, -2);
  prop('tree', 0, 3);
  prop('tree', 5, 3);
  for (let x = -13; x <= 13; x++) for (let y = -13; y <= 13; y++) {
    const bank = Math.round(-2.2 + Math.sin(y * 0.47) * 1.4 - y * 0.24);
    const water = x === bank || x === bank - 1;
    const forest = x < bank - 1 || x > 5 || y < -4;
    view.tiles.push({ grid_x: x, grid_y: y, kind: water ? 'water' : forest ? 'forest' : 'grass' });
    if (Math.abs(x) > 10 || y > 6 || y < -9 || water || view.units.some(u => u.grid_x === x && u.grid_y === y)) continue;
    const n = noise(x, y, 75);
    if (forest && n < 0.31) prop(n < 0.28 ? 'tree' : 'apple', x, y);
    else if (x === bank + 1 && n > 0.68) prop('stone', x, y);
    else if (forest && n > 0.94) prop('fiber', x, y);
  }
  return view;
}
