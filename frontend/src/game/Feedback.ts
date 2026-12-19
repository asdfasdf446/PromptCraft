import { Color3 } from '@babylonjs/core/Maths/math.color';
import { Matrix, Vector3 } from '@babylonjs/core/Maths/math.vector';
import { Mesh } from '@babylonjs/core/Meshes/mesh';
import { CreateBox } from '@babylonjs/core/Meshes/Builders/boxBuilder';
import { CreatePolyhedron } from '@babylonjs/core/Meshes/Builders/polyhedronBuilder';
import { CreateIcoSphere } from '@babylonjs/core/Meshes/Builders/icoSphereBuilder';
import { CreateLineSystem } from '@babylonjs/core/Meshes/Builders/linesBuilder';
import type { Ray } from '@babylonjs/core/Culling/ray';
import type { Scene } from '@babylonjs/core/scene';
import type { Tile, Unit } from '../network/types';
import type { Actors } from './Actors';
import { colored, footRing, type Scenery } from './Scenery';
import { elevation, locationKey } from './Terrain';

type Pick = { x: number; y: number; tile: Tile; unit?: Unit };

// A compact set of hit volumes lets the user click the visible canopy or
// animal, independent of the progress of asset downloads and mesh batching.
export function hitTest(
  ray: Ray | undefined, tiles: Map<number, Tile>, units: Map<number, Unit>, actors: Actors, scenery: Scenery, me: string,
): Pick | undefined {
  if (!ray || ray.direction.y >= 0) return;
  const o = ray.origin, d = ray.direction;
  let distance = (0.07 - o.y) / d.y;
  let x = Math.round(o.x + d.x * distance), y = -Math.round(o.z + d.z * distance);
  let object: Unit | undefined;
  function ball(unit: Unit, cx: number, cy: number, cz: number, r: number) {
    const dx = cx - o.x, dy = cy - o.y, dz = cz - o.z;
    const t = d.x * dx + d.y * dy + d.z * dz;
    if (t <= 0 || t - r > distance) return;
    const inside = r * r - (dx * dx + dy * dy + dz * dz - t * t);
    if (inside > 0 && t - Math.sqrt(inside) < distance) {
      distance = t - Math.sqrt(inside);
      object = unit;
      x = unit.grid_x;
      y = unit.grid_y;
    }
  }
  // The local player has priority while a foreground canopy is lowering.
  const hero = actors.live.get(me);
  if (hero) {
    const p = hero.position;
    ball(hero.unit, p.x, p.y + hero.height * 0.5, p.z, 0.41);
    const tile = tiles.get(locationKey(x, y));
    if (object && tile) return { x, y, tile, unit: hero.unit };
  }
  for (const u of units.values()) {
    const a = actors.live.get(u.id);
    if (a) {
      if (a === hero) continue;
      const p = a.position;
      ball(u, p.x, p.y + a.height * 0.5, p.z, 0.41);
      continue;
    }
    const col = u.grid_x, row = u.grid_y, h = elevation(col, row);
    if (u.kind === 'tree') {
      const size = scenery.treeHeight(col, row);
      ball(u, col, h + size * 0.69, -row, size * 0.245);
      ball(u, col, h + size * 0.34, -row, 0.32);
    } else ball(u, col, h + (u.kind === 'shelter' ? 0.48 : 0.27), -row, 0.4);
  }
  const k = locationKey(x, y);
  const tile = tiles.get(k);
  if (tile) return { x, y, tile, unit: object ?? units.get(k) };
}

function corners(scene: Scene, color: string) {
  const pieces: Mesh[] = [];
  for (const dx of [-1, 1]) for (const dz of [-1, 1]) {
    const a = CreateBox('corner', { width: 0.28, depth: 0.038, height: 0.016 }, scene);
    const b = CreateBox('corner', { width: 0.038, depth: 0.28, height: 0.016 }, scene);
    a.position.set(dx * 0.35, 0, dz * 0.47);
    b.position.set(dx * 0.47, 0, dz * 0.35);
    pieces.push(a, b);
  }
  const merged = Mesh.MergeMeshes(pieces, true)!;
  merged.material = colored(scene, color, false);
  return merged;
}

const valid = Color3.FromHexString('#6bffb6'), invalid = Color3.FromHexString('#ff6f55');
const ivory = Color3.FromHexString('#fff9d2');

export function createFeedback(scene: Scene) {
  const ring = footRing(scene, 0.54, '#ffe57d');
  const marker = CreatePolyhedron('pointer', { type: 1, sizeX: 0.12, sizeY: 0.19, sizeZ: 0.12 }, scene);
  const gold = colored(scene, '#ffdf48');
  gold.emissiveColor = new Color3(0.32, 0.16, 0);
  marker.material = gold;
  const hover = corners(scene, '#fff9d2');
  const selected = corners(scene, '#f9c04e');
  selected.scaling.setAll(1.09);
  const route = CreateIcoSphere('path', { radius: 0.064, subdivisions: 1 }, scene);
  route.material = colored(scene, '#fff6c1', false);
  const ghost = CreateBox('plot', { size: 0.92 }, scene);
  const tint = colored(scene, '#fff9d2', false);
  tint.alpha = 0.32;
  ghost.material = tint;
  const lines: Vector3[][] = [];
  for (let i = -2.5; i <= 2.5; i++) {
    lines.push([new Vector3(-2.5, 0, i), new Vector3(2.5, 0, i)],
      [new Vector3(i, 0, -2.5), new Vector3(i, 0, 2.5)]);
  }
  const grid = CreateLineSystem('placement', { lines }, scene);
  grid.color = ivory;
  grid.alpha = 0.65;

  let routeKey = '';
  route.setEnabled(false);
  return {
    animate(t: number, actor: ReturnType<Actors['live']['get']>, pick: Pick | undefined,
      selection: Unit | undefined, placement?: string) {
      const position = actor?.position;
      ring.setEnabled(!!position);
      marker.setEnabled(!!position);
      if (actor && position) {
        ring.position.copyFrom(position);
        ring.position.y += 0.056;
        marker.position.copyFrom(position);
        marker.position.y += actor.height + 0.43 + 0.06 * Math.sin(t * 3);
        marker.rotation.y = t * 1.9;
      }
      selected.setEnabled(!!selection);
      if (selection) {
        const { grid_x: x, grid_y: y } = selection;
        selected.position.set(x, elevation(x, y) + 0.074, -y);
      }
      hover.setEnabled(!!pick);
      ghost.setEnabled(!!pick && !!placement);
      grid.setEnabled(!!pick && !!placement);
      if (pick) {
        const { x, y, tile, unit } = pick;
        const water = tile.kind === 'water';
        hover.position.set(x, water ? 0.044 : elevation(x, y) + 0.067, -y);
        const allowed = !unit && !water;
        const color = placement ? (allowed ? valid : invalid) : ivory;
        (hover.material as typeof tint).emissiveColor = color;
        if (placement) {
          grid.position.set(x, 0.152, -y);
          tint.emissiveColor = color;
          const height = placement === 'shelter' ? 1 : placement === 'farm' ? 0.16 : 0.55;
          ghost.position.set(x, hover.position.y + height / 2, -y);
          ghost.scaling.y = height;
        }
      }
      const path = actor?.unit.path ?? [];
      const key = path.map(p => locationKey(p.x, p.y)).join('.');
      if (routeKey === key) return;
      routeKey = key;
      route.setEnabled(path.length > 0);
      if (path.length) {
        const matrices = new Float32Array(path.length * 16);
        path.forEach(({ x, y }, i) => Matrix.Translation(x, elevation(x, y) + 0.092, -y).copyToArray(matrices, i * 16));
        route.thinInstanceSetBuffer('matrix', matrices, 16);
      }
    },
  };
}
