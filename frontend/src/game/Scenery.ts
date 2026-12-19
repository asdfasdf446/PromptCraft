import { PointLight } from '@babylonjs/core/Lights/pointLight';
import { Color3 } from '@babylonjs/core/Maths/math.color';
import { Matrix, Quaternion, Vector3 } from '@babylonjs/core/Maths/math.vector';
import { Mesh } from '@babylonjs/core/Meshes/mesh';
import { CreateBox } from '@babylonjs/core/Meshes/Builders/boxBuilder';
import { CreateIcoSphere } from '@babylonjs/core/Meshes/Builders/icoSphereBuilder';
import { VertexData } from '@babylonjs/core/Meshes/mesh.vertexData';
import { StandardMaterial } from '@babylonjs/core/Materials/standardMaterial';
import { SceneLoader } from '@babylonjs/core/Loading/sceneLoader';
import type { Scene } from '@babylonjs/core/scene';
import type { ShadowGenerator } from '@babylonjs/core/Lights/Shadows/shadowGenerator';
import '@babylonjs/core/Meshes/thinInstanceMesh';
import '@babylonjs/loaders/glTF';
import { elevation, locationKey, noise } from './Terrain';
import type { Tile, Unit } from '../network/types';

const colors: Record<string, string> = {
  leafsGreen: '#75b944', leafsDark: '#348665', leafsFall: '#efad48', woodBirch: '#ecce94',
  woodBark: '#915c3e', woodBarkDark: '#754f3a', wood: '#b97746', woodDark: '#6e462d',
  woodInner: '#ffcc7c', colorRed: '#f5694b', colorRedDark: '#b23928',
  grass: '#73b638', colorYellow: '#ffdf52', stone: '#a6a8b0',
};
const accents: Record<string, string> = {
  tree_detailed: '#509f54', tree_default: '#9ec851', tree_pineTallB: '#498e60',
  plant_bush: '#3c9344', grass: '#8bbc50', grass_leafs: '#528f47',
};
const blocks: Record<string, string> = {
  oak: '#a7592e', plank: '#e49b4f', brass: '#ffda68', soil: '#915c3e', iron: '#475264',
  parcel: '#f4b864', apple: '#ff3333', flame: '#fa652b', ember: '#fff175',
};

// Bake the untextured nature assets once per scene. Combining their material
// primitives lets all copies of each species render in a single draw call.
async function loadModel(scene: Scene, name: string, material: StandardMaterial) {
  const source = await SceneLoader.LoadAssetContainerAsync('/assets/models/nature/', name + '.glb', scene);
  try {
    if (scene.isDisposed) return;
    const batches: VertexData[] = [];
    let bottom = Infinity;
    for (const part of source.meshes) {
      if (!(part instanceof Mesh) || !part.getTotalVertices()) continue;
      const mesh = VertexData.ExtractFromMesh(part, true, true);
      mesh.transform(part.computeWorldMatrix(true));
      if (!mesh.positions) continue;
      const key = part.material?.name ?? '';
      const tint = (key.startsWith('leafs') || key === 'grass') && accents[name];
      const color = Color3.FromHexString(tint || colors[key] || '#b4ad9b');
      const rgba: number[] = [];
      for (let i = 1; i < mesh.positions.length; i += 3) {
        const height = mesh.positions[i]!;
        bottom = Math.min(bottom, height);
        const f = 0.89 + 0.15 * Math.min(1, height * 1.4);
        rgba.push(color.r * f, color.g * f, color.b * f, 1);
      }
      mesh.colors = rgba;
      batches.push(mesh);
    }
    const merged = batches.shift();
    if (!merged) throw new Error('Missing mesh in ' + name);
    merged.merge(batches, true);
    merged.transform(Matrix.Translation(0, -bottom, 0));
    const model = new Mesh(name, scene);
    merged.applyToMesh(model);
    model.material = material;
    return model;
  } finally {
    source.dispose();
  }
}

export function colored(scene: Scene, hex: string, lit = true) {
  const material = new StandardMaterial(hex, scene);
  const tint = Color3.FromHexString(hex);
  material.specularColor = Color3.Black();
  if (lit) material.diffuseColor = tint;
  else {
    material.disableLighting = true;
    material.emissiveColor = tint;
  }
  return material;
}

export function footRing(scene: Scene, radius: number, hex: string) {
  const ring = new Mesh('focus-ring', scene);
  const positions: number[] = [], indices: number[] = [];
  for (let i = 0; i < 40; i++) {
    const a = Math.PI * i / 20;
    for (const r of [radius - 0.022, radius + 0.022]) positions.push(Math.cos(a) * r, 0, Math.sin(a) * r);
    const n = i * 2, next = (n + 2) % 80;
    indices.push(n, n + 1, next, next, n + 1, next + 1);
  }
  const mesh = new VertexData();
  mesh.positions = positions;
  mesh.indices = indices;
  mesh.applyToMesh(ring);
  ring.material = colored(scene, hex, false);
  ring.material.backFaceCulling = false;
  return ring;
}

// A radial falloff keeps feet grounded even when real shadows are disabled.
export function contact(scene: Scene) {
  const shadow = new Mesh('contact', scene);
  const pos = [0, 0, 0], indices: number[] = [], rgba = [1, 1, 1, 0.45];
  for (let i = 0; i < 14; i++) {
    const a = i * Math.PI / 7;
    pos.push(Math.cos(a), 0, Math.sin(a));
    indices.push(0, i + 1, 1 + (i + 1) % 14);
    rgba.push(1, 1, 1, 0);
  }
  const data = new VertexData();
  data.positions = pos;
  data.indices = indices;
  data.colors = rgba;
  data.applyToMesh(shadow);
  shadow.hasVertexAlpha = true;
  shadow.material = colored(scene, '#172b26', false);
  shadow.material.backFaceCulling = false;
  return shadow;
}

type Batch = { model?: Mesh; transforms: number[] };
type Canopy = { batch: Batch; offset: number; x: number; z: number; scale: number };
const treeSize = (x: number, y: number) => 1.72 + noise(x, y, 7) * 0.75;

export class Scenery {
  private readonly batches = new Map<string, Batch>();
  private readonly material: StandardMaterial;
  private readonly crowns = new Map<number, Canopy>();
  private readonly fires: Vector3[] = [];
  private key = '';
  private low = false;
  private fresh = true;
  private glow?: PointLight;

  constructor(private readonly scene: Scene, private readonly shadows: ShadowGenerator) {
    this.material = colored(scene, '#ffffff');
    // Leaf cards and tent openings are visible from both sides.
    this.material.backFaceCulling = false;
  }

  private make(name: string) {
    const batch: Batch = { transforms: [] };
    this.batches.set(name, batch);
    if (name === 'contact') batch.model = contact(this.scene);
    else if (blocks[name]) {
      batch.model = ['apple', 'flame', 'ember'].includes(name)
        ? CreateIcoSphere(name, { radius: 0.5, subdivisions: name === 'apple' && !this.low ? 2 : 1, flat: true }, this.scene)
        : CreateBox(name, { size: 1 }, this.scene);
      batch.model.material = colored(this.scene, blocks[name], name !== 'flame' && name !== 'ember');
    } else {
      loadModel(this.scene, name, this.material).then(model => {
        if (!model) return;
        batch.model = model;
        if (!/^(grass|flower_|stone_small)/.test(name)) this.shadows.addShadowCaster(model);
        this.flush(batch);
      }).catch(error => {
        if (this.scene.isDisposed) return;
        console.warn('Using fallback scenery', name, error);
        const tree = name.startsWith('tree_');
        const height = tree ? 1.32 : name.startsWith('tent') ? 0.56 : 0.3;
        batch.model = CreateBox(name, { width: 0.37, depth: 0.37, height }, this.scene);
        batch.model.bakeTransformIntoVertices(Matrix.Translation(0, height / 2, 0));
        batch.model.material = colored(this.scene, tree ? '#4d9750' : '#c09868');
        this.flush(batch);
      });
    }
    return batch;
  }

  private add(name: string, x: number, h: number, z: number, sx: number, angle = 0, sy = sx, sz = sx) {
    const batch = this.batches.get(name) ?? this.make(name);
    const offset = batch.transforms.length;
    const mat = Matrix.Compose(new Vector3(sx, sy, sz), Quaternion.RotationAxis(Vector3.UpReadOnly, angle), new Vector3(x, h, z));
    mat.copyToArray(batch.transforms, offset);
    if (name.startsWith('tree_')) this.crowns.set(locationKey(x, -z), { batch, offset, x, z, scale: sy });
  }

  private flush({ model, transforms }: Batch) {
    if (!model) return;
    model.setEnabled(transforms.length !== 0);
    if (transforms.length) model.thinInstanceSetBuffer('matrix', new Float32Array(transforms), 16);
  }

  private detail({ grid_x: x, grid_y: y, kind }: Tile) {
    if (kind === 'water') return;
    const r = noise(x, y, 10);
    const u = x + (noise(x, y, 11) - 0.5) * 0.8;
    const v = y + (noise(x, y, 12) - 0.5) * 0.8;
    const size = 0.52 + noise(x, y, 13) * 0.46;
    const a = noise(x, y, 14) * 6.28;
    const base = elevation(u, v) - 0.026;
    if (kind === 'rock' || r < 0.07) this.add('stone_smallA', u, base, -v, size * 0.46, a);
    else if (r < 0.17) {
      const flower = r < 0.14 ? 'flower_yellowA' : 'flower_redA';
      for (let i = 0; i < (this.low ? 1 : 3); i++) {
        this.add(flower, u + Math.cos(a + 2 * i) * 0.1, base, -v + Math.sin(a + 2 * i) * 0.1, size * (0.65 + i * 0.12), a);
      }
    } else if (r < 0.68 || kind === 'forest') {
      this.add(!this.low && r > 0.47 ? 'grass' : 'grass_leafs', u, base, -v, size * 0.94, a);
    }
  }

  private object({ grid_x: x, grid_y: y, kind, needed }: Unit) {
    const z = -y, h = elevation(x, y) - 0.018;
    const a = noise(x, y, 4) * 6.28;
    const tree = kind === 'tree';
    this.add('contact', x, h + 0.045, z, tree ? 0.76 : 0.56);
    if (needed && Object.values(needed).some(count => count > 0)) {
      this.add('soil', x, h + 0.035, z, 0.89, 0, 0.08);
      for (const dz of [-0.39, 0.39]) {
        this.add('plank', x, h + 0.26, z + dz, 0.91, 0, 0.1, 0.08);
        for (const dx of [-0.38, 0.38]) this.add('oak', x + dx, h + 0.22, z + dz, 0.09, 0, 0.44);
      }
      return;
    }
    switch (kind) {
      case 'tree': {
        const r = noise(x, y, 8);
        const [name, native] = r < 0.32 ? ['tree_pineRoundA', 1.37] as const
          : r < 0.46 ? ['tree_pineTallB', 1.94] as const
          : r < 0.68 ? ['tree_oak', 1.23] as const
          : r < 0.89 ? ['tree_detailed', 1.33] as const
          : r < 0.96 ? ['tree_default', 1.71] as const
          : ['tree_default_fall', 1.71] as const;
        this.add(name, x, h, z, treeSize(x, y) / native, a);
        if (r > 0.5) this.add('grass_leafs', x - 0.17, h, z - 0.13, 1.35, a);
        break;
      }
      case 'apple':
        this.add('plant_bush', x, h, z, 2.1, a, 2.45);
        for (let i = 0; i < 6; i++) {
          const b = a + i * 1.26, radius = i === 5 ? 0.05 : 0.317;
          this.add('apple', x + radius * Math.sin(b), h + (i === 5 ? 0.58 : 0.36 + Math.sin(2 * b) * 0.066),
            z + radius * Math.cos(b), 0.17, b, 0.185);
        }
        break;
      case 'stone':
        this.add('stone_largeB', x, h, z, 0.96, a, 1.26);
        this.add('stone_smallA', x + 0.28, h, z - 0.3, 0.9, a);
        break;
      case 'fiber':
        this.add('crops_wheatStageB', x, h, z, 1.18, a, 1.23);
        this.add('grass_leafs', x, h, z, 2.6, a, 1.9);
        break;
      case 'wood':
        this.add('log_stack', x, h, z, 1.16, a, 1.2);
        break;
      case 'shelter':
        this.add('tent_smallOpen', x, h, z, 1.85, Math.PI);
        break;
      case 'campfire':
        this.add('campfire_stones', x, h, z, 1.5);
        this.add('campfire_logs', x, h + 0.05, z, 1.9);
        this.fires.push(new Vector3(x, h, z));
        break;
      case 'chest':
        this.add('oak', x, h + 0.25, z, 0.83, 0, 0.46, 0.55);
        this.add('plank', x, h + 0.5, z, 0.88, 0, 0.14, 0.59);
        for (const s of [-1, 1]) this.add('iron', x + 0.28 * s, h + 0.31, z, 0.065, 0, 0.55, 0.62);
        this.add('brass', x, h + 0.38, z - 0.29, 0.14, 0, 0.16, 0.06);
        break;
      case 'drop':
        this.add('parcel', x, h + 0.24, z, 0.45, a);
        this.add('oak', x, h + 0.24, z, 0.11, a, 0.48, 0.48);
        this.add('oak', x, h + 0.24, z, 0.48, a, 0.48, 0.11);
        break;
      case 'workbench':
        for (const dx of [-0.34, 0.34]) for (const dz of [-0.21, 0.21]) {
          this.add('oak', x + dx, h + 0.27, z + dz, 0.11, 0, 0.54);
        }
        this.add('plank', x, h + 0.58, z, 0.97, 0, 0.14, 0.69);
        this.add('iron', x - 0.19, h + 0.72, z + 0.05, 0.18, 0.5, 0.12, 0.26);
        this.add('oak', x + 0.05, h + 0.72, z - 0.08, 0.45, 0.5, 0.075, 0.075);
        break;
      case 'farm':
        this.add('soil', x, h + 0.075, z, 0.95, 0, 0.15, 0.95);
        for (const dx of [-0.21, 0.21]) for (const dz of [-0.21, 0.21])
          this.add('crops_wheatStageB', x + dx, h + 0.13, z + dz, 0.8, a, 1.1);
        break;
    }
  }

  rebuild(terrainChanged: boolean, tiles: Tile[], units: Unit[], low: boolean) {
    const statics = units.filter(u => u.kind !== 'player' && u.kind !== 'wolf');
    const key = String(low) + statics.map(u => u.id + (u.needed ? '+' : '@') + locationKey(u.grid_x, u.grid_y)).join(',');
    if (!terrainChanged && key === this.key) return;
    this.key = key;
    this.low = low;
    this.fresh = true;
    for (const batch of this.batches.values()) batch.transforms.length = 0;
    this.crowns.clear();
    this.fires.length = 0;
    for (const tile of tiles) {
      if (!low || noise(tile.grid_x, tile.grid_y, 15) < 0.28) this.detail(tile);
    }
    for (const object of statics) this.object(object);
    if (this.fires.length && !low && !this.glow) {
      this.glow = new PointLight('firelight', Vector3.Zero(), this.scene);
      this.glow.diffuse = Color3.FromHexString('#ff914a');
      this.glow.range = 3.8;
    }
    this.glow?.setEnabled(!low && this.fires.length > 0);
    for (const batch of this.batches.values()) this.flush(batch);
  }

  treeHeight(x: number, y: number) {
    const c = this.crowns.get(locationKey(x, y));
    return treeSize(x, y) * (c ? c.batch.transforms[c.offset + 5]! / c.scale : 1);
  }

  animate(t: number, dt: number, eye: Vector3, hero?: Vector3) {
    if (this.fires.length) {
      if (this.glow?.isEnabled()) {
        const origin = hero ?? eye;
        const fire = this.fires.reduce((a, b) =>
          Vector3.DistanceSquared(origin, a) < Vector3.DistanceSquared(origin, b) ? a : b);
        this.glow.position.copyFrom(fire);
        this.glow.position.y += 0.81;
        this.glow.intensity = 0.78 + 0.08 * Math.sin(t * 11) + 0.06 * Math.cos(t * 19);
      }
      for (const key of ['flame', 'ember']) {
        const batch = this.batches.get(key) ?? this.make(key);
        batch.transforms.length = 0;
        const inner = key === 'ember';
        for (const p of this.fires) {
          const height = 0.57 + Math.sin(t * 13 + p.x) * 0.078;
          this.add(key, p.x, p.y + (inner ? 0.28 : 0.39), p.z - (inner ? 0.09 : 0),
            inner ? 0.21 : 0.35, t, height * (inner ? 0.63 : 1));
        }
        this.flush(batch);
      }
    }
    if (!hero) return;
    // Lower only the canopies that cross the line of sight to the player.
    const dirty = new Set<Batch>();
    const dx = eye.x - hero.x, dz = eye.z - hero.z;
    const len = Math.max(0.1, Math.hypot(dx, dz));
    for (const c of this.crowns.values()) {
      const x = c.x - hero.x, z = c.z - hero.z;
      const along = (dx * x + dz * z) / len;
      const across = Math.abs(dx * z - dz * x) / len;
      const blocked = along > 0 && across < 0.79 && along * (eye.y - hero.y) / len < treeSize(c.x, -c.z);
      const old = c.batch.transforms[c.offset + 5]!;
      const next = blocked ? c.scale * 0.26 : c.scale;
      if (Math.abs(next - old) < 0.004) continue;
      c.batch.transforms[c.offset + 5] = this.fresh ? next : old + (next - old) * (1 - Math.exp(-dt * 10));
      dirty.add(c.batch);
    }
    this.fresh = false;
    for (const batch of dirty) this.flush(batch);
  }
}
