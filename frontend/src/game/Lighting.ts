import { Color3 } from '@babylonjs/core/Maths/math.color';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import { HemisphericLight } from '@babylonjs/core/Lights/hemisphericLight';
import { DirectionalLight } from '@babylonjs/core/Lights/directionalLight';
import { ShadowGenerator } from '@babylonjs/core/Lights/Shadows/shadowGenerator';
import { Scene } from '@babylonjs/core/scene';
import '@babylonjs/core/Lights/Shadows/shadowGeneratorSceneComponent';

const tint = Color3.FromHexString;
const noon = tint('#fff4dc'), dusk = tint('#ffbc87'), moon = tint('#b7c8ff');
const mist = tint('#c8e6df'), twilight = tint('#849cc1');
const skylight = tint('#ecf7ff'), blue = tint('#bccffb');

export function createLighting(scene: Scene) {
  const fill = new HemisphericLight('sky', new Vector3(0, 1, 0), scene);
  fill.groundColor = tint('#9b9da2');
  const sun = new DirectionalLight('sun', new Vector3(0.44, -0.8, 0.36), scene);
  sun.shadowFrustumSize = 30;
  sun.shadowMinZ = 1;
  sun.shadowMaxZ = 65;
  const shadows = new ShadowGenerator(1024, sun);
  shadows.bias = 0.0013;
  shadows.normalBias = 0.03;
  shadows.usePercentageCloserFiltering = true;
  shadows.filteringQuality = ShadowGenerator.QUALITY_LOW;
  shadows.setDarkness(0.14);
  scene.fogMode = Scene.FOGMODE_LINEAR;
  return {
    shadows,
    update(tick: number, center: Vector3, range: number) {
      const hours = (tick / 1200 + 8) % 24;
      const altitude = Math.sin((hours - 6) * Math.PI / 12);
      const day = Math.max(0, Math.min(1, 1.8 * altitude + 0.49));
      const warm = Math.max(0, 1 - 2 * Math.abs(altitude));
      const east = Math.cos((hours - 6) * Math.PI / 12);
      sun.direction.set(0.56 * east, -0.74 - 0.36 * Math.abs(altitude), 0.42);
      sun.position.set(Math.round(center.x), 0, Math.round(center.z)).subtractInPlace(sun.direction.scale(28));
      sun.intensity = 0.32 + 0.24 * day;
      Color3.LerpToRef(moon, noon, day, sun.diffuse);
      Color3.LerpToRef(sun.diffuse, dusk, warm, sun.diffuse);
      fill.intensity = 0.56 + 0.07 * day;
      Color3.LerpToRef(blue, skylight, day, fill.diffuse);
      Color3.LerpToRef(twilight, mist, day, scene.fogColor);
      scene.clearColor.set(scene.fogColor.r, scene.fogColor.g, scene.fogColor.b, 1);
      scene.fogStart = range + 1.8;
      scene.fogEnd = range + 10.5;
      return day;
    },
  };
}
