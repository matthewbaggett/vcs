const { test, expect } = require('@playwright/test');

const views = ['forecast', 'pulls', 'sessions', 'requests', 'limits', 'store', 'design'];
let problems;

test.beforeEach(async ({ page, baseURL }) => {
  problems = [];
  page.on('pageerror', (e) => problems.push(e.message));
  page.on('console', (m) => { if (m.type() === 'error') problems.push(m.text()); });
  // The page loads nothing from another place.
  page.on('request', (r) => {
    const url = r.url();
    if (url !== baseURL && !url.startsWith('data:') && !url.startsWith(new URL('.', baseURL).href)) problems.push('loads ' + url);
  });
  await page.goto(baseURL);
});

test.afterEach(() => expect(problems).toEqual([]));

const open = async (page, view) => {
  await page.goto(page.url().split('#')[0] + '#' + view);
  await expect(page.locator('#' + view)).toBeVisible();
};

test('each view opens from the side menu', async ({ page }) => {
  for (const view of views) {
    await page.locator(`nav a[href="#${view}"]`).click();
    await expect(page.locator('#' + view)).toBeVisible();
    await expect(page.locator('.view:visible')).toHaveCount(1);
    await expect(page.locator('nav a[aria-current="page"]')).toHaveAttribute('href', '#' + view);
  }
});

test('the theme follows the system, and a choice overrides it', async ({ page }) => {
  const canvas = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor);
  await page.emulateMedia({ colorScheme: 'light' });
  const light = await canvas();
  await page.emulateMedia({ colorScheme: 'dark' });
  const dark = await canvas();
  expect(dark).not.toBe(light);
  await page.selectOption('#theme', 'light');
  expect(await canvas()).toBe(light);
  await page.selectOption('#theme', 'system');
  expect(await canvas()).toBe(dark);
});

test('the filter narrows the waiting table', async ({ page }) => {
  await open(page, 'pulls');
  const rows = page.locator('#waiting tbody tr:visible');
  await expect(rows).toHaveCount(6);
  await page.fill('#filter', 'maria');
  await expect(rows).toHaveCount(2);
  await page.fill('#filter', '');
  await expect(rows).toHaveCount(6);
});

test('the timeline is live, and its controls stay hidden', async ({ page }) => {
  await page.clock.install();
  await page.reload();
  await open(page, 'requests');
  await expect(page.locator('#transport')).toBeHidden();
  const before = await page.locator('#mode').textContent();
  await page.clock.runFor(3000);
  await expect(page.locator('#mode')).toContainText('Live');
  await expect(page.locator('#mode')).not.toHaveText(before);

  await page.click('#reveal');
  await page.click('#back');
  await page.click('#back');
  await expect(page.locator('#mode')).toContainText('Paused at');
  await expect(page.locator('#answer')).toContainText('504');

  await page.click('#reveal');
  await expect(page.locator('#transport')).toBeHidden();
  await expect(page.locator('#mode')).toContainText('Live');
});

for (const scheme of ['light', 'dark']) {
  test(`badges and text have enough contrast in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    for (const view of views) {
      await open(page, view);
      const weak = await page.evaluate(() => {
        const rgb = (s) => s.match(/[\d.]+/g).map(Number);
        const lum = ([r, g, b]) => [r, g, b].map((c) => {
          c /= 255;
          return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
        }).reduce((sum, c, i) => sum + c * [0.2126, 0.7152, 0.0722][i], 0);
        const behind = (el) => {
          for (; el; el = el.parentElement) {
            const c = rgb(getComputedStyle(el).backgroundColor);
            if (c[3] !== 0) return c;
          }
          return [255, 255, 255];
        };
        const out = [];
        for (const el of document.querySelectorAll('body *')) {
          const own = [...el.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim());
          if (!own || !el.checkVisibility() || el.closest(':disabled, option')) continue;
          const [a, b] = [lum(rgb(getComputedStyle(el).color)), lum(behind(el))];
          const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
          if (ratio < 4.5) out.push(`${el.textContent.trim().slice(0, 30)}: ${ratio.toFixed(2)}`);
        }
        return out;
      });
      expect(weak, view).toEqual([]);
    }
  });
}

for (const width of [390, 768, 1280]) {
  test(`no view scrolls sideways at ${width} pixels`, async ({ page }) => {
    await page.setViewportSize({ width, height: 800 });
    for (const view of views) {
      await open(page, view);
      expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), view).toBeLessThanOrEqual(0);
    }
  });
}

test('each field and button has a name, and the keyboard reaches the menu', async ({ page }) => {
  for (const view of views) {
    await open(page, view);
    for (const control of await page.locator('button:visible, input:visible, select:visible').all()) {
      await expect(control).toHaveAccessibleName(/\S/);
    }
  }
  await open(page, 'pulls');
  await page.locator('nav a').first().focus();
  await page.keyboard.press('Tab');
  await expect(page.locator('nav a').nth(1)).toBeFocused();
});

test('a write shows its method, what it sent, and that it ran once', async ({ page }) => {
  await open(page, 'requests');
  await expect(page.locator('#log .method.write').first()).toBeVisible();
  await page.locator('#rows tr', { hasText: 'POST' }).first().locator('button').click();
  await expect(page.locator('#what')).toContainText('POST');
  await expect(page.locator('#sent')).toContainText('"title"');
  await expect(page.locator('#answer')).toContainText('"number"');
  await expect(page.locator('#note')).toContainText('once');

  await page.locator('#rows tr', { hasText: 'PATCH' }).first().locator('button').click();
  await expect(page.locator('#note')).toContainText('refused');

  await page.locator('#rows tr', { hasText: 'GET' }).first().locator('button').click();
  await expect(page.locator('#sentbox')).toBeHidden();
});

test('the page starts compact, and the density menu changes and keeps the row height', async ({ page }) => {
  await open(page, 'pulls');
  const height = () => page.locator('#waiting tbody tr').first().evaluate((el) => el.getBoundingClientRect().height);
  await expect(page.locator('#density')).toHaveValue('compact');
  const compact = await height();
  expect(compact).toBeLessThanOrEqual(24);
  await page.selectOption('#density', 'comfortable');
  expect(await height()).toBeGreaterThan(compact + 5);
  await page.reload();
  await expect(page.locator('#density')).toHaveValue('comfortable');
});

test('each token shows a light and a dark swatch', async ({ page }) => {
  await open(page, 'design');
  const values = await page.locator('#swatches .chip code').allTextContents();
  expect(values.length).toBeGreaterThan(60);
  for (const v of values) expect(v).toMatch(/^#[0-9a-f]{6}$/);
});

test('the forecast is the first view, and names who, where, and when', async ({ page }) => {
  await expect(page.locator('#forecast')).toBeVisible();
  await expect(page.locator('#agents tbody tr')).toHaveCount(3);
  const sure = page.locator('#clashes tbody tr').first();
  await expect(sure).toContainText('Will conflict');
  await expect(sure).toContainText('agent A');
  await expect(sure).toContainText('agent B');
  await expect(sure).toContainText('fetch.go');
  await expect(page.locator('#plan b')).toHaveCount(2);
});

test('a session opens with its news, commands, and files', async ({ page }) => {
  await open(page, 'sessions');
  await page.getByRole('link', { name: 'agent C' }).click();
  await expect(page.locator('#s-name')).toHaveText('agent C');
  await expect(page.locator('#s-news')).toContainText('forecast');
  await expect(page.locator('#s-news')).toContainText('Waits for the next command');
  await expect(page.locator('#s-cmds tbody tr')).toHaveCount(1);
  await expect(page.locator('#s-files')).toContainText('fetch.go');
  await expect(page.locator('nav a[aria-current="page"]')).toHaveAttribute('href', '#sessions');
  for (const width of [390, 1280]) {
    await page.setViewportSize({ width, height: 800 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
  }
});
