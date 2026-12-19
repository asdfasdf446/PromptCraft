import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import { TransformNode } from '@babylonjs/core/Meshes/transformNode';
import { CreateBox } from '@babylonjs/core/Meshes/Builders/boxBuilder';
import { SceneLoader } from '@babylonjs/core/Loading/sceneLoader';
import type { ShadowGenerator } from '@babylonjs/core/Lights/Shadows/shadowGenerator';
import type { Scene } from '@babylonjs/core/scene';
import type { AssetContainer, InstantiatedEntries } from '@babylonjs/core/assetContainer';
import type { AnimationGroup } from '@babylonjs/core/Animations/animationGroup';
import type { PBRMaterial } from '@babylonjs/core/Materials/PBR/pbrMaterial';
import type { Mesh } from '@babylonjs/core/Meshes/mesh';
import type { WorldState, Unit } from '../network/types';
import { colored, contact, footRing } from './Scenery';
import { elevation, noise } from './Terrain';

function modelName(unit: Unit) {
  if (unit.kind === 'wolf') return 'animal-dog.glb';
  const file = unit.model.split('/').pop();
  return file && /^animal-[a-z]+\.glb$/.test(file) ? file : 'animal-bunny.glb';
}

class Actor {
  readonly position: Vector3;
  private readonly pivot: TransformNode;
  private readonly body: TransformNode;
  private readonly shadow: Mesh;
  private readonly phase: number;
  private readonly start = new Vector3();
  private readonly end = new Vector3();
  private entries?: InstantiatedEntries;
  private current?: AnimationGroup;
  private duration = 0;
  private time = 0;
  private action = 0;
  private hurt = 0;
  private yaw = Math.PI;
  private readonly proxy: Mesh;
  private readonly ring?: Mesh;
  height = 0.94;

  constructor(
    public unit: Unit,
    private readonly scene: Scene,
    private readonly shadows: ShadowGenerator,
    source: Promise<AssetContainer | undefined>,
  ) {
    this.pivot = new TransformNode(unit.id, scene);
    this.body = new TransformNode('pose', scene);
    this.body.parent = this.pivot;
    this.position = this.pivot.position;
    this.position.set(unit.grid_x, elevation(unit.grid_x, unit.grid_y), -unit.grid_y);
    this.phase = noise(unit.grid_x, unit.grid_y, 20) * 6.28;
    this.pivot.rotation.y = this.yaw;
    this.shadow = contact(scene);
    this.shadow.parent = this.pivot;
    this.shadow.scaling.setAll(0.54);
    this.shadow.position.y = 0.026;

    const wolf = unit.kind === 'wolf';
    if (wolf) {
      this.ring = footRing(scene, 0.46, '#ff624d');
      this.ring.parent = this.pivot;
      this.ring.position.y = 0.048;
    }
    this.proxy = CreateBox('stand-in', { size: 0.64 }, scene);
    this.proxy.material = colored(scene, wolf ? '#75574c' : '#ffebbe');
    this.proxy.parent = this.body;
    this.proxy.position.y = 0.33;
    void source.then(asset => {
      if (!asset || this.pivot.isDisposed() || scene.isDisposed) return;
      this.attach(asset);
    });
  }

  private attach(asset: AssetContainer) {
    const entries = asset.instantiateModelsToScene(name => name, false, { doNotInstantiate: true });
    this.entries = entries;
    const rig = new TransformNode('rig', this.scene);
    for (const root of entries.rootNodes) root.parent = rig;
    const { min, max } = rig.getHierarchyBoundingVectors();
    const size = max.subtract(min);
    const scale = Math.min(1.15 / size.y, 1.04 / Math.max(size.x, size.z));
    this.height = size.y * scale;
    rig.scaling.setAll(scale);
    rig.position.y = -min.y * scale;
    rig.parent = this.body;
    this.proxy.dispose(false, true);
    for (const m of rig.getChildMeshes()) {
      if (m.getTotalVertices()) this.shadows.addShadowCaster(m, false);
    }
  }

  private face(x: number, y: number) {
    if (x || y) this.yaw = Math.atan2(x, -y);
  }

  sync(unit: Unit) {
    const dx = unit.grid_x - this.unit.grid_x;
    const dy = unit.grid_y - this.unit.grid_y;
    if (dx || dy) {
      this.face(dx, dy);
      this.time = 0;
      this.start.copyFrom(this.position);
      this.end.set(unit.grid_x, elevation(unit.grid_x, unit.grid_y), -unit.grid_y);
      // One authoritative step takes 5 ticks, or 7 on the diagonal.
      // A missed packet or reconnection never leaves a long animation backlog.
      this.duration = Math.min(0.7, Math.round(Vector3.Distance(this.start, this.end) * 5) / 10);
      if (Math.max(Math.abs(dx), Math.abs(dy)) > 2 || !this.duration) {
        this.duration = 0;
        this.position.copyFrom(this.end);
      }
    } else if (this.time >= this.duration && unit.path?.length && !unit.paused) {
      this.face(unit.path[0]!.x - unit.grid_x, unit.path[0]!.y - unit.grid_y);
    }
    if (unit.hp < this.unit.hp) this.hurt = 0.32;
    this.unit = unit;
  }

  interact(x: number, y: number) {
    const dx = x - this.unit.grid_x, dy = y - this.unit.grid_y;
    if (Math.max(Math.abs(dx), Math.abs(dy)) <= 1) this.face(dx, dy);
    this.action = 0.39;
  }

  animate(t: number, dt: number, preview: boolean) {
    this.time += dt;
    this.hurt = Math.max(0, this.hurt - dt);
    this.action = Math.max(0, this.action - dt);
    if (this.duration > 0) {
      const u = Math.min(1, this.time / this.duration);
      const f = u + 0.22 * u * (1 - u) * (2 * u - 1);
      Vector3.LerpToRef(this.start, this.end, f, this.position);
      if (u >= 1) this.duration = 0;
    }
    const facing = preview ? Math.PI + 0.94 * Math.sin(t * 0.88) : this.yaw;
    const diff = facing - this.pivot.rotation.y;
    this.pivot.rotation.y += Math.atan2(Math.sin(diff), Math.cos(diff)) * (1 - Math.exp(-16 * dt));

    const moving = this.duration > 0;
    const animation = moving || (preview && Math.sin(t * 1.25) > 0.55) ? 'walk' : 'static';
    if (this.entries && this.current?.name !== animation) {
      const next = this.entries.animationGroups.find(a => a.name === animation);
      if (next) {
        this.current?.stop();
        this.current = next;
        next.start(true, moving ? 1.18 : 1);
      }
    }
    const work = !moving && !this.unit.paused && this.unit.progress && !this.unit.path?.length;
    const lean = Math.sin(this.action / 0.39 * Math.PI);
    const pain = Math.sin(this.hurt / 0.32 * Math.PI);
    this.body.rotation.x = 0.29 * lean + (work ? 0.13 * (1 + Math.sin(t * 10)) : 0);
    this.body.rotation.z = pain * 0.36;
    this.body.position.y = moving ? 0.025 * Math.abs(Math.sin(7 * t)) : 0.075 * lean;
    this.body.scaling.y = 1 + 0.016 * Math.sin(t * 3.5 + this.phase) - 0.085 * pain;
  }

  dispose() {
    for (const m of this.body.getChildMeshes()) this.shadows.removeShadowCaster(m, false);
    this.entries?.dispose();
    this.shadow.dispose(false, true);
    this.ring?.dispose(false, true);
    if (!this.proxy.isDisposed()) this.proxy.dispose(false, true);
    this.pivot.dispose();
  }
}

export class Actors {
  private readonly assets = new Map<string, Promise<AssetContainer | undefined>>();
  readonly live = new Map<string, Actor>();
  constructor(private readonly scene: Scene, private readonly shadows: ShadowGenerator) {}

  prepare(unit: Unit) {
    const path = modelName(unit);
    const key = unit.kind + path;
    const existing = this.assets.get(key);
    if (existing) return existing;
    const loading = SceneLoader.LoadAssetContainerAsync('/assets/models/animals/', path, this.scene)
      .then(source => {
        if (this.scene.isDisposed) {
          source.dispose();
          return;
        }
        const skin = colored(this.scene, unit.kind === 'wolf' ? '#8e889d' : '#ffffff');
        skin.diffuseTexture = (source.materials[0] as PBRMaterial | undefined)?.albedoTexture ?? null;
        skin.backFaceCulling = false;
        for (const m of source.meshes) if (m.material) m.material = skin;
        this.scene.onDisposeObservable.addOnce(() => source.dispose());
        return source;
      }).catch(error => {
        if (!this.scene.isDisposed) console.warn('Using fallback actor', path, error);
        return undefined;
      });
    this.assets.set(key, loading);
    return loading;
  }

  sync(view: WorldState) {
    const visible = new Set<string>();
    for (const unit of view.units) {
      if (unit.kind !== 'player' && unit.kind !== 'wolf') continue;
      visible.add(unit.id);
      const actor = this.live.get(unit.id);
      if (actor && actor.unit.model === unit.model) actor.sync(unit);
      else {
        actor?.dispose();
        this.live.set(unit.id, new Actor(unit, this.scene, this.shadows, this.prepare(unit)));
      }
    }
    for (const [id, actor] of this.live) {
      if (!visible.has(id)) {
        actor.dispose();
        this.live.delete(id);
      }
    }
    for (const action of view.actions) {
      if (action.success && action.action !== 'move')
        this.live.get(action.unit_id)?.interact(action.target_x, action.target_y);
    }
  }

  animate(t: number, dt: number, preview?: string) {
    for (const actor of this.live.values()) actor.animate(t, dt, preview === actor.unit.id);
  }
}
