import { ArcRotateCamera } from '@babylonjs/core/Cameras/arcRotateCamera';
import { Matrix, Vector3 } from '@babylonjs/core/Maths/math.vector';
import type { Scene } from '@babylonjs/core/scene';

const NORTH = -Math.PI / 2;
const clamp = (v: number, low: number, high: number) => Math.max(low, Math.min(high, v));

// Grid (x,y) projects to Babylon (x, height, -y). With alpha = -π/2 this
// puts north at the top of the screen, matching the minimap and commands.
export class RtsCameraController {
  readonly camera: ArcRotateCamera;
  private readonly abort = new AbortController();
  private readonly keys = new Set<string>();
  private readonly target = Vector3.Zero();
  private angle = NORTH;
  private pitch = Math.PI / 4;
  private distance = 11.5;
  private following = true;
  private drag?: { x: number; y: number; id: number };
  private hover?: { x: number; y: number };
  private menu = true;

  constructor(
    private readonly scene: Scene,
    private readonly canvas: HTMLCanvasElement,
    pick: (button: number, shift: boolean) => void,
  ) {
    this.camera = new ArcRotateCamera('follow', NORTH, this.pitch, this.distance, Vector3.Zero(), scene);
    this.camera.minZ = 0.08;
    this.camera.maxZ = 100;
    this.camera.fov = 0.77;
    const signal = this.abort.signal;
    window.addEventListener('keydown', (e) => {
      if (this.menu || e.altKey || e.ctrlKey || e.metaKey ||
          e.target instanceof Element && e.target.closest('input, textarea, select, [contenteditable]')) return;
      if (['KeyW', 'KeyS', 'KeyA', 'KeyD'].includes(e.code)) this.keys.add(e.code);
    }, { signal });
    window.addEventListener('keyup', (e) => this.keys.delete(e.code), { signal });
    window.addEventListener('blur', () => this.clear(), { signal });
    canvas.addEventListener('contextmenu', (e) => e.preventDefault(), { signal });
    canvas.addEventListener('wheel', (e) => {
      if (this.menu) return;
      e.preventDefault();
      const delta = e.deltaY * (e.deltaMode === 0 ? 1 : 30);
      this.distance = clamp(this.distance * Math.exp(delta * 0.0013), 5, 19);
    }, { signal, passive: false });
    canvas.addEventListener('pointerdown', (e) => {
      if (this.menu) return;
      e.preventDefault();
      canvas.focus({ preventScroll: true });
      if (e.button === 1) {
        canvas.setPointerCapture(e.pointerId);
        this.drag = { x: e.clientX, y: e.clientY, id: e.pointerId };
        this.hover = undefined;
      } else if (e.button === 0 || e.button === 2) {
        this.hover = { x: e.clientX, y: e.clientY };
        pick(e.button, e.shiftKey);
      }
    }, { signal });
    canvas.addEventListener('pointermove', (e) => {
      if (this.menu) return;
      if (this.drag?.id === e.pointerId) {
        this.angle -= (e.clientX - this.drag.x) * 0.007;
        this.pitch = clamp(this.pitch - (e.clientY - this.drag.y) * 0.006, 0.32, 1.05);
        this.drag.x = e.clientX;
        this.drag.y = e.clientY;
      } else this.hover = { x: e.clientX, y: e.clientY };
    }, { signal });
    canvas.addEventListener('lostpointercapture', () => { this.drag = undefined; }, { signal });
    canvas.addEventListener('pointerleave', () => { this.hover = undefined; }, { signal });
  }

  pointerRay() {
    if (this.menu || !this.hover) return;
    const rect = this.canvas.getBoundingClientRect();
    return this.scene.createPickingRay(this.hover.x - rect.left, this.hover.y - rect.top, Matrix.Identity(), this.camera);
  }

  private clear() {
    this.keys.clear();
    this.drag = this.hover = undefined;
  }

  reset() {
    this.following = true;
    this.angle = NORTH;
    this.camera.alpha = NORTH + Math.atan2(Math.sin(this.camera.alpha - NORTH), Math.cos(this.camera.alpha - NORTH));
    this.pitch = Math.PI / 4;
    this.distance = 11.5;
    this.clear();
  }

  update(hero: Vector3 | undefined, t: number, dt: number, snap: boolean, preview: boolean) {
    const cam = this.camera;
    if (!hero) {
      this.menu = true;
      this.clear();
      const ease = snap ? 1 : 1 - Math.exp(-6 * dt);
      const alpha = preview ? NORTH : NORTH + 0.38 + 0.22 * Math.sin(t * 0.075);
      const beta = preview ? 1.12 : 0.94 + 0.025 * Math.cos(t * 0.11);
      const radius = preview ? 4.25 : 9.5 + 0.5 * Math.sin(t * 0.13);
      cam.alpha += (alpha - cam.alpha) * ease;
      cam.beta += (beta - cam.beta) * ease;
      cam.radius += (radius - cam.radius) * ease;
      if (preview) this.target.set(0.88, 0.59, 1);
      else this.target.set(0, 0.65, 0);
      Vector3.LerpToRef(cam.target, this.target, ease, cam.target);
      return;
    }
    if (this.menu) {
      this.reset();
      this.menu = false;
      snap = true;
    }
    const blend = snap ? 1 : 1 - Math.exp(-14 * dt);
    cam.alpha += (this.angle - cam.alpha) * blend;
    cam.beta += (this.pitch - cam.beta) * blend;
    cam.radius += (this.distance - cam.radius) * blend;
    const right = +this.keys.has('KeyD') - +this.keys.has('KeyA');
    const up = +this.keys.has('KeyW') - +this.keys.has('KeyS');
    const sin = Math.sin(cam.alpha), cos = Math.cos(cam.alpha);
    if (right || up) {
      this.following = false;
      const step = cam.radius * dt * 0.64 / Math.hypot(right, up);
      this.target.x += (-right * sin - up * cos) * step;
      this.target.z += (right * cos - up * sin) * step;
    }
    if (this.following || snap) this.target.copyFrom(hero);
    this.target.x = clamp(this.target.x, hero.x - 10, hero.x + 10);
    this.target.z = clamp(this.target.z, hero.z - 10, hero.z + 10);
    this.target.y = hero.y + 0.72;
    Vector3.LerpToRef(cam.target, this.target, blend, cam.target);
  }

  dispose() {
    this.abort.abort();
  }
}
