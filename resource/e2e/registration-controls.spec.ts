import AxeBuilder from '@axe-core/playwright';
import type { Page } from '@playwright/test';
import { expect, test } from './fixtures';

async function mockSecuritySettings(page: Page) {
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    component: 'admin.shell', props: {}, url: new URL(route.request().url()).pathname.replace('/__goose_page', '') + '?lang=en', version: '1.0', meta: { title: 'Security' },
    layout: { site: { name: 'GooseForum', description: '', logo: '', favicon: '', brandType: 'default', brandText: '', brandImage: '' }, viewer: { id: 1, username: 'admin', email: 'admin@example.com', avatarUrl: '', isAuthenticated: true, canAccessAdmin: true, isModerator: false, requiresEmailVerification: false, adminPermissions: [0] }, header: [], sidebar: { activeKey: 'topics', categories: [] }, footer: { links: [], primary: [] }, unread: { notifications: false, messages: false }, theme: { enabled: false, current: 'gf-light', themeColor: '#fbfdff' } },
  } }));
  await page.route('**/api/admin/ip-location', route => route.fulfill({ json: { code: 0, result: { provider: '', revision: '', files: null, state: 'off' } } }));
  await page.route('**/api/admin/security-settings', route => route.fulfill({ json: { code: 0, result: { enableSignup: true, enableEmailVerification: true, allowedDomains: ['example.com'], registrationIPLimit: 5, registrationEmailLimit: 3, registrationGlobalLimit: 100 } } }));
}

test('edits hourly registration controls in the flat security settings', async ({ page }, testInfo) => {
  await mockSecuritySettings(page);
  let saved: Record<string, unknown> | undefined;
  await page.route('**/api/admin/save-security-settings', route => {
    saved = route.request().postDataJSON();
    return route.fulfill({ json: { code: 0, result: true } });
  });
  await page.goto('/admin/settings/security?lang=en');
  await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeInViewport();
  await expect(page.getByRole('heading', { name: 'Registration limits' })).toBeVisible();
  await page.getByLabel('Per IP address').fill('0');
  await page.getByLabel('All registrations').fill('200');
  expect(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)).toBe(false);
  await testInfo.attach('registration-security-settings', { body: await page.screenshot({ fullPage: true, path: `/tmp/gooseforum-registration-${testInfo.project.name}.png` }), contentType: 'image/png' });
  const accessibility = await new AxeBuilder({ page }).include('main').withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
  expect(accessibility.violations).toEqual([]);
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect.poll(() => saved).toMatchObject({ settings: { registrationIPLimit: 0, registrationEmailLimit: 3, registrationGlobalLimit: 200 } });
});

test('configures a hosted registration captcha', async ({ page }) => {
  await mockSecuritySettings(page);
  let saved: Record<string, unknown> | undefined;
  await page.route('**/api/admin/save-security-settings', route => {
    saved = route.request().postDataJSON();
    return route.fulfill({ json: { code: 0, result: true } });
  });
  await page.goto('/admin/settings/security?lang=en');
  const captcha = page.getByRole('combobox', { name: 'Login, registration and password recovery verification' });
  await expect(captcha).toHaveText('Numeric image CAPTCHA');
  await captcha.click();
  await expect(page.getByRole('option')).toHaveCount(6);
  await page.getByRole('option', { name: 'Proof of work (ALTCHA)' }).click();
  const difficulty = page.getByRole('combobox', { name: 'Verification difficulty' });
  await expect(difficulty).toHaveText('Medium');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect.poll(() => saved).toMatchObject({ settings: { registrationCaptcha: { provider: 'altcha', difficulty: 'medium' } } });
  await difficulty.click();
  await expect(page.getByRole('option')).toHaveText(['Low', 'Medium', 'High']);
  await page.getByRole('option', { name: 'High' }).click();
  await expect(page.getByLabel('Site Key', { exact: true })).toHaveCount(0);
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect.poll(() => saved).toMatchObject({ settings: { registrationCaptcha: { provider: 'altcha', difficulty: 'high' } } });
  await captcha.click();
  await page.getByRole('option', { name: 'reCAPTCHA v3 (score)' }).click();
  await expect(page.getByLabel('Secret Key', { exact: true })).toHaveAccessibleDescription('Enter the secret from your verification provider.');
  await expect(difficulty).toHaveCount(0);
  await page.getByLabel('Site Key', { exact: true }).fill('public-key');
  await page.getByLabel('Secret Key', { exact: true }).fill('test-secret');
  await page.getByLabel('Minimum passing score').fill('0.7');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect.poll(() => saved).toMatchObject({ settings: { registrationCaptcha: { provider: 'recaptcha_v3', siteKey: 'public-key', secret: 'test-secret', scoreThreshold: 0.7 } } });
  await expect(page.getByLabel('Secret Key', { exact: true })).toHaveAccessibleDescription('Already configured. Leave blank to keep the current secret.');
  await page.getByLabel('Site Key', { exact: true }).fill('another-key');
  await expect(page.getByLabel('Secret Key', { exact: true })).toHaveAccessibleDescription('Enter the secret from your verification provider.');
  await captcha.click();
  await page.getByRole('option', { name: 'Off for login and registration (password recovery uses an image captcha)' }).click();
  await expect(page.getByLabel('Secret Key', { exact: true })).toHaveCount(0);
});

test('uploads an IP database and tests the active provider', async ({ page, isMobile }) => {
  await mockSecuritySettings(page);
  await page.route('**/api/admin/ip-location', route => {
    if (route.request().method() === 'GET') return route.fallback();
    expect(route.request().postDataBuffer()?.toString()).toContain('test.mmdb');
    return route.fulfill({json: { code: 0, result: { provider: 'maxmind', revision: '1', activeRevision: '1', files: { city: {name: 'test.mmdb', size: 1024, digest: 'abc123'} }, state: 'ready' } }});
  });
  await page.route('**/api/admin/ip-location/test', route => route.fulfill({json:{code: 0, result: {countryCode: 'GB', city: {en: 'London'}}}}));
  await page.goto('/admin/settings/security?lang=en');
  const link = page.getByRole('link', { name: 'IP location' });
  const menu = page.getByRole('button', { name: 'Open menu', exact: true });
  await expect(page.locator('#ip-source')).toHaveCount(0);
  if (isMobile) await menu.click();
  await link.click();
  await expect(page).toHaveURL(/\/admin\/settings\/ip-location/);
  await expect(page).toHaveTitle(/IP location/);
  await page.reload();
  if (isMobile) await menu.click();
  await expect(link).toHaveAttribute('aria-current', 'page');
  if (isMobile) await page.keyboard.press('Escape');
  const panel = page.locator('main').filter({ has: page.getByRole('heading', {name:'IP location'}) }).last();
  await panel.locator('#ip-source').click();
  await page.getByRole('option', {name: 'ip2region'}).click();
  const v4 = await panel.locator('#ip-v4').boundingBox();
  const v6 = await panel.locator('#ip-v6').boundingBox();
  expect(v4 && v6 && (isMobile ? v4.y < v6.y : v4.y === v6.y)).toBe(true);
  await panel.screenshot({ path: `/tmp/gooseforum-ip-location-${isMobile ? 'mobile' : 'desktop'}.png`, scale: 'css' });
  for (const family of ['4', '6']) {
    await expect(panel.getByRole('link', {name: 'IPv' + family + ' · Official download'}))
      .toHaveAttribute('href', 'https://raw.githubusercontent.com/lionsoul2014/ip2region/master/data/ip2region_v' + family + '.xdb');
  }
  await panel.locator('#ip-source').click();
  await page.getByRole('option', {name: 'MaxMind'}).click();
  await expect(panel.getByRole('link', {name: /City · Official download/})).toHaveAttribute('href', 'https://www.maxmind.com/en/accounts/current/geoip/downloads');
  const save = panel.getByRole('button', {name:'Save'});
  await expect(save).toBeDisabled();
  await panel.locator('#ip-city').setInputFiles({name:'test.mmdb',mimeType:'application/octet-stream',buffer:Buffer.from('test')});
  await save.click();
  await panel.getByLabel('IP', {exact:true}).fill('81.2.69.142');
  await panel.getByRole('button',{name:'Test lookup'}).click();
  await expect(panel.getByText('United Kingdom / London')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)).toBe(false);
});

test('previews and edits XDB columns before saving', async ({ page, isMobile }) => {
  await mockSecuritySettings(page);
  let saved = false;
  await page.route('**/api/admin/ip-location/preview', route => {
    const body = route.request().postDataBuffer()?.toString() ?? '';
    expect(body).toContain('ipv4.xdb');
    const mismatch = body.includes('official');
    return route.fulfill({ json: { code: 0, result: {
      raw: 'Asia|China|Zhejiang|Hangzhou||ISP|AS123', mismatch,
      location: mismatch ? null : { country: 'China', city: { und: 'Hangzhou' }, isp: 'ISP', asn: 123 },
    } } });
  });
  await page.route('**/api/admin/ip-location', route => {
    if (route.request().method() === 'GET' && !saved) return route.fallback();
    if (route.request().method() === 'POST') {
      const body = route.request().postDataBuffer()?.toString() ?? '';
      expect(body).toContain('custom');
      expect(body.match(/name="xdbField"/g)).toHaveLength(7);
      expect(body).toContain('organization');
      saved = true;
    }
    return route.fulfill({ json: { code: 0, result: {
      provider: 'ip2region', revision: '1', state: 'ready', xdbFormat: 'custom',
      xdbFields: ['ignore','country','region','city','district','organization','asn'],
      files: { v4: { name: 'ipv4.xdb', size: 1024, digest: 'abc' } },
    } } });
  });
  await page.goto('/admin/settings/ip-location?lang=en');
  await page.locator('#ip-source').click();
  await page.getByRole('option', { name: 'ip2region' }).click();
  const format = page.locator('#xdb-format');
  await expect(format).toContainText('Official');
  await format.click();
  await page.getByRole('option', { name: 'ip2region Pro · 18' }).click();
  await expect(page.getByText(/#14 ASN · #18 Country code/)).toBeVisible();
  await format.click();
  await page.getByRole('option', { name: /Official · 5/ }).click();
  await page.locator('#ip-v4').setInputFiles({ name: 'ipv4.xdb', mimeType: 'application/octet-stream', buffer: Buffer.from('xdb') });
  await page.getByLabel('IP', { exact: true }).fill('8.8.8.8');
  const preview = page.getByRole('button', { name: 'Preview lookup' });
  await preview.click();
  await expect(page.getByText(/Column count does not match/)).toBeVisible();
  const save = page.getByRole('button', { name: 'Save', exact: true });
  await expect(save).toBeDisabled();
  await page.getByLabel('IP', { exact: true }).fill('1.1.1.1');
  await expect(save).toBeDisabled();
  await expect(page.getByText(/Column count does not match/)).toBeVisible();
  await format.click();
  await page.getByRole('option', { name: /GeoCN/ }).click();
  await preview.click();
  await expect(page.getByText('#7 AS123')).toBeVisible();
  await expect(page.getByText('#5 —')).toBeVisible();
  await expect(page.locator('output')).toContainText('China / Hangzhou / ISP / AS123');
  await format.click();
  await page.getByRole('option', { name: 'Custom' }).click();
  const country = await page.locator('#xdb-country').boundingBox();
  const label = await page.locator('label[for="xdb-country"]').boundingBox();
  expect(country && label && Math.round(country.x - label.x - label.width)).toBe(8);
  const below = await page.locator(isMobile ? '#xdb-city' : '#xdb-isp').boundingBox();
  expect(below?.x).toBe(country?.x);
  const count = page.locator('#xdb-count');
  await expect(count).toHaveText('7');
  const source = await page.locator('#ip-source').boundingBox();
  expect((await format.boundingBox())?.y).toBe(source?.y);
  await count.click();
  await page.getByRole('option', { name: '32', exact: true }).click();
  await expect(page.locator('[id^="xdb-"][role=combobox]')).toHaveCount(10);
  await count.click();
  await page.getByRole('option', { name: '7', exact: true }).click();
  const org = page.locator('#xdb-organization');
  await org.click();
  await expect(page.getByRole('option', { name: '#6', exact: true })).toBeDisabled();
  await page.keyboard.press('Escape');
  await page.locator('#xdb-isp').click();
  await page.getByRole('option', { name: 'Ignore' }).click();
  await org.click();
  await page.getByRole('option', { name: '#6', exact: true }).click();
  await expect(page.getByText('#7 AS123')).toBeVisible();
  await expect(page.locator('output')).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)).toBe(false);
  await save.click();
  await expect(save).toBeDisabled();
  await expect(page.getByText(/ipv4.xdb/)).toBeVisible();
  await page.reload();
  await expect(org).toContainText('#6');
});
