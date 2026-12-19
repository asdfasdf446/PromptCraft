import { createEffect, onCleanup, onMount } from 'solid-js';
import { Engine } from '@babylonjs/core/Engines/engine';
import { Scene } from '@babylonjs/core/scene';
import '@babylonjs/core/Culling/ray';
import '@babylonjs/core/Animations/animatable';
import type { WorldState, Unit } from '../network/types';
import { Actors } from './Actors';
import { AudioCues } from './AudioCues';
import { createFeedback, hitTest } from './Feedback';
import { createLighting } from './Lighting';
import { menuLandscape } from './MenuLandscape';
import { RtsCameraController } from './RtsCameraController';
import { Scenery } from './Scenery';
import { Terrain, locationKey } from './Terrain';

interface Props {
  state: WorldState | null;
  myId: string;
  onPick: (x: number, y: number, unit: Unit | undefined, button: number, shift: boolean) => void;
  focus: number;
  language: 'zh' | 'en';
  low: boolean;
  selected?: string;
  placement?: string;
  enableSound?: boolean;
  preview?: string;
}

function start(canvas: HTMLCanvasElement, props: Props) {
  const engine = new Engine(canvas, false, { stencil: false, audioEngine: false, preserveDrawingBuffer: false });
  const scene = new Scene(engine);
  // Unit hit volumes are cheaper and more forgiving than triangle tests.
  scene.skipPointerMovePicking = scene.skipPointerDownPicking = scene.skipPointerUpPicking = true;
  const light = createLighting(scene);
  const terrain = new Terrain(scene);
  const actors = new Actors(scene, light.shadows);
  const scenery = new Scenery(scene, light.shadows);
  const feedback = createFeedback(scene);
  const audio = new AudioCues();
  const menu = menuLandscape();
  const subject = menu.units[0]!;
  const occupied = new Map<number, Unit>();
  const software = /swiftshader|llvmpipe|software/i.test(engine.getGlInfo().renderer);
  let state: WorldState = menu;
  let previous: WorldState | undefined;
  let lastFocus = props.focus, lastId = '';
  let snap = true;
  let then = performance.now(), time = 0;
  let revealing = true;
  const controls = new RtsCameraController(scene, canvas, (button, shift) => {
    const p = pick();
    if (p) props.onPick(p.x, p.y, p.unit, button, shift);
  });

  function pick() {
    return hitTest(controls.pointerRay(), terrain.map, occupied, actors, scenery, props.myId);
  }
  function resize() {
    const scale = software || props.low
      ? Math.max(canvas.clientHeight / (software ? 480 : 720), props.low ? 1.34 : 1)
      : 1 / Math.min(1.5, Math.max(1, window.devicePixelRatio));
    if (Math.abs(engine.getHardwareScalingLevel() - scale) > 0.001) engine.setHardwareScalingLevel(scale);
    engine.resize();
  }
  const observer = new ResizeObserver(resize);
  observer.observe(canvas);
  function unlock() {
    if (props.enableSound) audio.unlock();
  }
  window.addEventListener('pointerdown', unlock);
  window.addEventListener('keydown', unlock);

  createEffect(() => {
    scene.shadowsEnabled = !props.low && !software;
    resize();
  });
  createEffect(() => {
    if (!props.enableSound) audio.dispose();
  });
  createEffect(() => {
    if (lastFocus !== props.focus) controls.reset();
    lastFocus = props.focus;
  });
  createEffect(() => {
    // During authentication, respawn and reconnect, keep the diorama until
    // the player's authoritative view exists. Never pan from the map origin.
    const view = props.state;
    state = view?.units.some(u => u.id === props.myId) ? view : menu;
    if ((previous === menu) !== (state === menu) || !previous) {
      revealing = true;
      canvas.style.opacity = '0';
      canvas.dataset.mode = 'loading';
    }
    const terrainChanged = terrain.update(state.tiles);
    scenery.rebuild(terrainChanged, state.tiles, state.units, props.low || software);
    if (previous === state) return;
    snap ||= lastId !== props.myId || previous === menu || state === menu;
    lastId = props.myId;
    occupied.clear();
    for (const unit of state.units) occupied.set(locationKey(unit.grid_x, unit.grid_y), unit);
    actors.sync(state);
    if (props.enableSound && !document.hidden) {
      for (const event of state.actions) if (event.unit_id === props.myId) audio.play(event);
    }
    previous = state;
  });

  createEffect(() => {
    const species = props.preview ?? 'bunny';
    const replacement = { ...subject, model: 'animal-' + species + '.glb' };
    // Keep the previous model visible during rapid character changes.
    void actors.prepare(replacement).then(() => {
      if (scene.isDisposed || (props.preview ?? 'bunny') !== species) return;
      menu.units[0] = replacement;
      if (state === menu) actors.sync(menu);
    });
  });

  engine.runRenderLoop(() => {
    if (document.hidden) return;
    const now = performance.now();
    if (!snap && state === menu && now - then < 1000 / 30 - 1) return;
    const dt = Math.min(0.5, (now - then) / 1000);
    time += dt;
    then = now;
    const hero = actors.live.get(props.myId);
    const preview = !!props.preview && state === menu;
    actors.animate(time, dt, preview ? subject.id : undefined);
    controls.update(hero?.position, time, dt, snap, preview);
    const camera = controls.camera;
    camera.getViewMatrix();
    const sunlight = light.update(state.tick, camera.target, camera.radius);
    terrain.animate(time, sunlight);
    scenery.animate(time, dt, camera.position, hero?.position);
    const pointed = pick();
    const selected = props.selected ? state.units.find(u => u.id === props.selected) : undefined;
    feedback.animate(time, hero, pointed, selected, props.placement);
    const cursor = pointed?.unit ? 'pointer' : props.placement ? 'crosshair' : 'default';
    if (canvas.style.cursor !== cursor) canvas.style.cursor = cursor;
    scene.render();
    const focus = camera.target.x.toFixed(2) + ',' + (-camera.target.z).toFixed(2);
    const hover = pointed ? pointed.x + ',' + pointed.y : '';
    const kind = pointed?.unit?.kind ?? pointed?.tile.kind ?? '';
    if (canvas.dataset.focus !== focus) canvas.dataset.focus = focus;
    if (canvas.dataset.hover !== hover) canvas.dataset.hover = hover;
    if (canvas.dataset.hoverKind !== kind) canvas.dataset.hoverKind = kind;
    if (revealing && !scene.getWaitingItemsCount() && scene.isReady()) {
      revealing = false;
      canvas.style.opacity = '1';
      canvas.dataset.mode = hero ? 'play' : 'menu';
    }
    snap = false;
  });

  onCleanup(() => {
    window.removeEventListener('pointerdown', unlock);
    window.removeEventListener('keydown', unlock);
    observer.disconnect();
    audio.dispose();
    controls.dispose();
    engine.stopRenderLoop();
    scene.dispose();
    engine.dispose();
  });
}

export default function BabylonScene(props: Props) {
  let canvas!: HTMLCanvasElement;
  onMount(() => start(canvas, props));
  return <canvas ref={canvas} data-testid="world-scene" tabindex={0}
    aria-label={props.language === 'zh' ? '世界场景' : 'World scene'}
    style={{ position: 'absolute', inset: '0', display: 'block', width: '100%', height: '100%',
      'touch-action': 'none', outline: 'none', opacity: '0', transition: 'opacity .2s ease-out' }} />;
}
