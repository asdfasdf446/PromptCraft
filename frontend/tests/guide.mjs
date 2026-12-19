import { strict as assert } from 'node:assert';
import { chromium } from 'playwright';

// Run the actual tutorial, including timed pathfinding and delivery.
const url = process.argv[2];
assert.equal(new URL(url).hostname, '127.0.0.1');
const browser = await chromium.launch({
  headless: true, args: ['--no-proxy-server','--use-gl=angle','--use-angle=swiftshader',
                         '--enable-unsafe-swiftshader','--disable-dev-shm-usage']
});
const page = await browser.newPage({viewport:{width:1024,height:720}});
const by = key => page.getByTestId(key);
const errors = [];
page.on('pageerror', err => errors.push(err.message));
try {
  await page.goto(url);
  await by('practice').click();
  await by('guide-next').waitFor();
  const progress = page.locator('progress[max="12"]');
  for (let n = 0; n < 12; n++) {
    console.log('Challenge', n+1, await page.locator('.inset code').innerText());
    await by('guide-next').click();
    await page.waitForFunction(n => document.querySelector('progress[max="12"]')?.value > n, n, {timeout:60000});
  }
  assert.equal(await progress.evaluate(el => el.value),12);
  assert.deepEqual(errors,[]);
  console.log('12/12 practice objectives complete');
} catch(e) {
  console.error(errors, (await page.locator('body').innerText()).slice(0,600));
  throw e;
} finally {
  await browser.close();
}
