import { Color3 } from '@babylonjs/core/Maths/math.color';
import { Vector2 } from '@babylonjs/core/Maths/math.vector';
import { Mesh } from '@babylonjs/core/Meshes/mesh';
import { VertexData } from '@babylonjs/core/Meshes/mesh.vertexData';
import { StandardMaterial } from '@babylonjs/core/Materials/standardMaterial';
import { ShaderMaterial } from '@babylonjs/core/Materials/shaderMaterial';
import type { Scene } from '@babylonjs/core/scene';
import type { Tile } from '../network/types';

// Integer world coordinates stay stable as the server moves the area of interest.
export function noise(x: number, y: number, seed = 0) {
  let n = Math.imul(x, 1973) ^ Math.imul(y, 9277) ^ Math.imul(seed, 26699);
  n = Math.imul(n ^ (n >>> 16), 0x7feb352d);
  n = Math.imul(n ^ (n >>> 15), 0x846ca68b);
  return ((n ^ (n >>> 16)) >>> 0) / 4294967296;
}

export const locationKey = (x: number, y: number) => x + y * 256;
export const elevation = (x: number, y: number) =>
  0.075 + 0.034 * Math.sin(x * 0.83 + y * 0.4) + 0.023 * Math.cos(y * 1.3 - x * 0.31);

const palette = {
  grass: Color3.FromHexString('#a7cd70'),
  forest: Color3.FromHexString('#70aa69'),
  rock: Color3.FromHexString('#b2b193'),
  water: Color3.FromHexString('#dcd19b'),
};
const bank = Color3.FromHexString('#f0da9e');

function groundVertex(x: number, y: number, nearby: Tile[]) {
  let wet = 0;
  const color = Color3.Black();
  for (const tile of nearby) {
    color.addInPlace(palette[tile.kind]);
    if (tile.kind === 'water') wet++;
  }
  color.scaleInPlace(1 / nearby.length);
  const w = wet / nearby.length;
  const h = w > 0 ? 0.032 - 0.24 * w * w : elevation(x, y);
  if (wet) Color3.LerpToRef(color, bank, 0.85, color);
  const shade = 0.97 + 0.105 * (noise(x * 2, y * 2, 5) - 0.5)
    + 0.045 * Math.sin(x * 0.9 + y * 0.54) + 0.037 * Math.sin(y * 1.8 - x * 1.14);
  return { h, color: color.scaleInPlace(shade) };
}

// The shore shares the ground triangles. The vertical gap to the riverbed
// drives shallows and foam so the banks follow the low-poly terrain.
function riverMaterial(scene: Scene) {
  return new ShaderMaterial('current', scene, {
    vertexSource: `
      precision highp float;
      attribute vec3 position;
      uniform mat4 worldViewProjection;
      varying vec3 bed;
      void main() {
        bed = position;
        gl_Position = worldViewProjection * vec4(position.x, -0.028, position.z, 1.);
      }
    `,
    fragmentSource: `
      precision highp float;
      varying vec3 bed;
      uniform float time, sun;
      uniform vec3 haze;
      uniform vec2 fog;
      void main() {
        vec2 p = bed.xz;
        float depth = max(-bed.y - 0.028, 0.);
        float v = p.y + time * 0.36;
        float wave = sin(v * 20. + 4. * sin(p.x * 4. + time)) + sin(v * 13. + p.x * 5.);
        float flow = sin(p.y * 6. + 3. * sin(p.x * 2. + time * 0.45) + time * 1.9);
        float foam = 1. - smoothstep(0.003, 0.018, depth + 0.005 * flow);
        vec3 c = mix(vec3(.43,.87,.82), vec3(.15,.62,.77), smoothstep(0., .155, depth));
        c += .021 * wave + .025 * flow;
        c = mix(c, vec3(.91,1.,.96), .65 * foam + .38 * smoothstep(1.88, 1.98, wave));
        c *= mix(vec3(.48,.63,.82), vec3(1.), sun);
        gl_FragColor = vec4(mix(c, haze, smoothstep(fog.x, fog.y, 1. / gl_FragCoord.w)), 1.);
      }
    `,
  }, { attributes: ['position'], uniforms: ['worldViewProjection', 'time', 'sun', 'haze', 'fog'] });
}

export class Terrain {
  readonly map = new Map<number, Tile>();
  private readonly land: StandardMaterial;
  private readonly water: ShaderMaterial;
  private readonly fog = new Vector2();
  private ground?: Mesh;
  private river?: Mesh;

  constructor(private readonly scene: Scene) {
    this.land = new StandardMaterial('meadow', scene);
    this.land.specularColor = Color3.Black();
    this.water = riverMaterial(scene);
  }

  update(tiles: Tile[]) {
    if (this.map.size === tiles.length &&
      tiles.every(t => this.map.get(locationKey(t.grid_x, t.grid_y))?.kind === t.kind)) return false;
    this.map.clear();
    for (const t of tiles) this.map.set(locationKey(t.grid_x, t.grid_y), t);
    this.ground?.dispose();
    this.river?.dispose();
    if (!tiles.length) return true;
    const positions: number[] = [], indices: number[] = [], colors: number[] = [], wet: number[] = [];
    const corners = new Map<number, number>();
    function vertex(x: number, y: number, nearby: Tile[], jitter = 0) {
      const { h, color } = groundVertex(x, y, nearby);
      colors.push(color.r, color.g, color.b, 1);
      positions.push(x + jitter * (noise(x * 2, y * 2, 2) - 0.5), h, -y + jitter * (noise(x * 2, y * 2, 3) - 0.5));
      return positions.length / 3 - 1;
    }
    const corner = (x: number, y: number) => {
      const key = locationKey(x, y);
      const cached = corners.get(key);
      if (cached !== undefined) return cached;
      const nearby: Tile[] = [];
      for (const k of [key, key + 1, key + 256, key + 257]) {
        const tile = this.map.get(k);
        if (tile) nearby.push(tile);
      }
      const id = vertex(x + 0.5, y + 0.5, nearby, 0.29);
      corners.set(key, id);
      return id;
    };
    for (const tile of tiles) {
      const { grid_x: x, grid_y: y } = tile;
      const center = vertex(x, y, [tile]);
      const a = corner(x - 1, y - 1), b = corner(x, y - 1), c = corner(x, y), d = corner(x - 1, y);
      const fan = [a, d, center, d, c, center, c, b, center, b, a, center];
      indices.push(...fan);
      if ([a, b, c, d, center].some(i => positions[3 * i + 1]! < 0)) wet.push(...fan);
    }
    const normals: number[] = [];
    VertexData.ComputeNormals(positions, indices, normals);
    const data = new VertexData();
    Object.assign(data, { positions, normals, indices, colors });
    this.ground = new Mesh('land', this.scene);
    data.applyToMesh(this.ground);
    this.ground.material = this.land;
    this.ground.receiveShadows = true;
    if (wet.length) {
      this.river = new Mesh('water', this.scene);
      const sheet = new VertexData();
      sheet.positions = positions;
      sheet.indices = wet;
      sheet.applyToMesh(this.river);
      this.river.material = this.water;
    }
    return true;
  }

  animate(t: number, sun: number) {
    this.water.setFloat('time', t).setFloat('sun', sun)
      .setColor3('haze', this.scene.fogColor).setVector2('fog', this.fog.set(this.scene.fogStart, this.scene.fogEnd));
  }
}
