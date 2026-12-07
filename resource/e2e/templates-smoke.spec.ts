import { expect, test } from './fixtures'

test('displays the email template manager', async ({ page }) => {
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    component: 'admin.shell', props: {}, url: '/admin/settings/templates?lang=en', version: '1.0', meta: { title: 'Templates' },
    layout: { site: { name: 'GooseForum', description: '', logo: '', favicon: '', brandType: 'default', brandText: '', brandImage: '' }, viewer: { id: 1, username: 'admin', email: 'admin@example.com', avatarUrl: '', isAuthenticated: true, canAccessAdmin: true, isModerator: false, requiresEmailVerification: false, adminPermissions: [5] }, header: [], sidebar: { activeKey: 'topics', categories: [] }, footer: { links: [], primary: [] }, unread: { notifications: false, messages: false }, theme: { enabled: false, current: 'gf-light', themeColor: '#fbfdff' } },
  } }))

  await page.route('**/api/admin/templates/list', route => route.fulfill({json: {code: 0, result: [{id:'activation', name:'Account activation',group:'email',body:'',default:'Default body',revision:0,expressions:['{{.Username}}']}]}}))
  await page.route('**/api/admin/templates/preview', route => route.fulfill({json: {code: 0, result: route.request().postDataJSON().source}}))
  await page.goto('/admin/settings/templates?lang=en')
  await expect(page.getByRole('heading',{name:'Template management'}).first()).toBeVisible()
  await page.getByLabel('HTML', {exact:true}).fill('<p>Edited body</p>')
  await page.getByRole('combobox').click()
  await page.getByRole('option', {name:'日本語'}).click()
  await expect(page.frameLocator('iframe').getByText('Edited body')).toBeVisible()
  await expect(page.getByRole('button',{name:'Save', exact:true})).toBeEnabled()
  expect(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)).toBe(false)
})
