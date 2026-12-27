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
  await panel.getByRole('combobox').click();
  await page.getByRole('option', {name: 'ip2region'}).click();
  const v4 = await panel.locator('#ip-v4').boundingBox();
  const v6 = await panel.locator('#ip-v6').boundingBox();
  expect(v4 && v6 && (isMobile ? v4.y < v6.y : v4.y === v6.y)).toBe(true);
  await panel.screenshot({ path: `/tmp/gooseforum-ip-location-${isMobile ? 'mobile' : 'desktop'}.png`, scale: 'css' });
  for (const family of ['4', '6']) {
    await expect(panel.getByRole('link', {name: 'IPv' + family + ' · Official download'}))
      .toHaveAttribute('href', 'https://raw.githubusercontent.com/lionsoul2014/ip2region/master/data/ip2region_v' + family + '.xdb');
  }
  await panel.getByRole('combobox').click();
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
