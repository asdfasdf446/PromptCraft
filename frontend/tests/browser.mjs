import { strict as assert } from 'node:assert';
import { chromium } from 'playwright';

const url = process.argv[2];
const local = new URL(url).hostname === '127.0.0.1';
if (!local && process.env.PRACTICE_SMOKE !== '1') throw Error('Expected isolated test URL');

const browser = await chromium.launch({
  headless: true,
  args: ['--no-proxy-server','--use-gl=angle','--use-angle=swiftshader',
         '--enable-unsafe-swiftshader','--disable-dev-shm-usage']
});
const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
page.setDefaultTimeout(15000);
const by = id => page.getByTestId(id);
const click = id => by(id).click();
const errors = [];
const packets = [];
const results = [];
let loaded = 0;
page.on('pageerror', e => errors.push(e.message));
page.on('console', msg => {
  if (msg.type() === 'error' && !msg.text().includes('favicon')) errors.push(msg.text());
});
page.on('response', res => {
  if (res.status() >= 400 && !res.url().endsWith('/favicon.ico')) errors.push(res.url());
  if (res.ok() && res.url().endsWith('.glb')) loaded++;
});
page.on('websocket', ws => ws.on('framereceived', ({payload}) => {
  const p = JSON.parse(payload.toString());
  if (p.type === 'command_result' || p.type === 'auth_ok' || p.type === 'error') packets.push(p);
  for (const a of p.actions || []) if (a.request_id) results.push(a);
}));

async function game() {
  await by('status').waitFor();
  await page.locator('canvas[data-mode="play"]').waitFor();
  for (const key of ['hp','satiety','water','stamina']) await by(key).waitFor();
}

async function command(value) {
  await click('command-toggle');
  await by('command').fill(value);
  await by('command').press('Enter');
}

async function until(test, what, ms=15000) {
  const end = Date.now() + ms;
  while (!test()) {
    if (Date.now() > end) throw Error('Timed out waiting for ' + what);
    await page.waitForTimeout(100);
  }
}

async function leave() {
  await click('settings');
  await click('logout');
  await by('guest').waitFor();
}

async function exercise() {
  const start = performance.now();
  await page.goto(url);
  await by('guest').waitFor();
  assert.match(await by('guest').innerText(), /游客/);
  await click('language');
  assert.match(await by('guest').innerText(), /guest/i);
  await click('language');
  await click('practice');
  await game();
  console.log('Practice scene ready in', Math.round(performance.now()-start), 'ms');
  await click('practice-pause');
  await page.waitForFunction(() => document.querySelector('[data-testid="practice-pause"]')?.innerText.includes('继续'));
  await click('practice-pause');
  const first = packets.filter(p => p.type==='auth_ok').length;
  await click('practice-reset');
  await until(() => packets.filter(p => p.type==='auth_ok').length > first, 'practice reset');
  await game();
  await page.keyboard.press('Escape');
  const xy = async () => [Number(await by('status').getAttribute('data-x')), Number(await by('status').getAttribute('data-y'))];
  const [x,y] = await xy();
  const canvas = by('world-scene');
  await page.keyboard.down('d');
  await page.waitForFunction(x => Number(document.querySelector('canvas[data-mode=play]').dataset.focus.split(',')[0]) > x+0.25, x);
  await page.keyboard.up('d');
  await click('center');
  await page.waitForFunction(x => Math.abs(Number(document.querySelector('canvas[data-mode=play]').dataset.focus.split(',')[0])-x)<0.1,x);
  console.log('Camera pan and recenter', x, y);
  // Find open ground using the actual rendered camera ray, then right-click.
  let destination;
  for (const [px,py] of [[640,384],[640,350],[712,445],[568,445],[640,500],[640,308],[779,445]]) {
    await page.mouse.move(px,py);
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))));
    const kind = await canvas.getAttribute('data-hover-kind');
    const target = await canvas.getAttribute('data-hover');
    if (target && ['grass','forest','rock'].includes(kind)) {
      destination = target.split(',').map(Number);
      await page.mouse.click(px,py,{button:'right'});
      break;
    }
  }
  assert.ok(destination,'ground tile');
  await page.waitForFunction(([x,y]) => {
    const current = document.querySelector('[data-testid="status"]').dataset;
    return Number(current.x)===x && Number(current.y)===y;
  }, destination);
  assert.deepEqual(await xy(),destination);
  console.log('Walked to', destination);
  await command('gather apple; eat');
  await page.waitForFunction(() => document.querySelector('[data-testid="satiety"]').innerText.includes('100'), null, {timeout:30000});
  await click('inventory');
  await by('item-apple').waitFor();
  await click('craft');
  await by('craft-axe').waitFor();
  await click('queue');
  await by('log').waitFor();
  await click('auto');
  await click('auto-wood');
  await page.locator('[data-testid="auto-wood"][aria-pressed=true]').waitFor();
  await click('queue');
  await click('cancel');
  await page.waitForFunction(() => !document.querySelector('[data-testid="auto"] .active-dot'));
  await command('not-a-command');
  await until(() => packets.some(p => p.code==='invalid_command'),'rejection');
  await by('feedback').waitFor();
  await leave();
  console.log('HUD, meal, queue, automation, errors and practice verified');
  if (local) {
    await click('guest');
    await game();
    await leave();
    await click('register');
    await by('username').fill('browser-test');
    await by('password').fill('test-only-123');
    await click('submit-auth');
    await click('create-character');
    await game();
    const id = packets.filter(p => p.type==='auth_ok').at(-1).unit_id;
    await page.reload();
    await click('continue');
    await game();
    assert.equal(packets.filter(p => p.type==='auth_ok').at(-1).unit_id,id);
    await leave();
    console.log('Guest, registration, character creation, refresh and resume verified');
  }
  assert.ok(loaded>0, 'model loading');
  assert.deepEqual(errors,[]);
  console.log('GLB responses',loaded,'no script or resource errors');
}

try {
  await exercise();
} catch (e) {
  console.error(errors.slice(0,5), packets.slice(-3), results.slice(-3), (await page.locator('body').innerText()).slice(0,450));
  throw e;
} finally { await browser.close(); }
