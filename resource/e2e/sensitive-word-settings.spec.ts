import { expect, test } from './fixtures'

test('switches to HTTP detection and saves the endpoint', async ({page}) => {
  const url = '/admin/settings/sensitive-words?lang=en'
  await page.route('**/__goose_page/**', route => route.fulfill({json:{
    component:'admin.shell', props:{}, url, version:'1.0', meta:{title:'Sensitive words'},
    layout: { site: { name: 'GooseForum', description: '', logo: '', favicon: '', brandType: 'default', brandText: '', brandImage: '' }, viewer: { id: 1, username: 'admin', email: 'admin@example.com', avatarUrl: '', isAuthenticated: true, canAccessAdmin: true, isModerator: false, requiresEmailVerification: false, adminPermissions: [0] }, header: [], sidebar: { activeKey: 'topics', categories: [] }, footer: { links: [], primary: [] }, unread: { notifications: false, messages: false }, theme: { enabled: false, current: 'gf-light', themeColor: '#fbfdff' } },
  }}))
  let settings = { provider: 'local', enabled:false, mode:'after_review', url:'https://old.example/check' }
  let hasToken = true
  await page.route('**/api/admin/sensitive-word-settings', route => route.fulfill({json:{code:0,result:{settings, hasToken}}}))
  await page.route('**/api/admin/sensitive-words', route => route.fulfill({json:{code:0,result:{words:[]}}}))
  await page.route('**/api/admin/save-sensitive-word-settings', route => {
    const body = route.request().postDataJSON()
    hasToken = Boolean(body.settings.token || (!body.clearToken && hasToken && settings.url === body.settings.url))
    const {token, ...rest} = body.settings
    settings = rest
    return route.fulfill({json:{code:0}})
  })
  await page.goto(url)
  const method = page.getByRole('combobox', {name:'Detection method'})
  const choose = async (name: string) => {
    await method.click()
    await page.getByRole('option', {name, exact:true}).click()
  }
  await expect(method).toContainText('Off')
  await expect(page.getByRole('combobox', {name:'Publication timing'})).toHaveCount(0)
  await choose('External HTTP service')
  await page.getByText('View integration protocol').click()
  await expect(page.locator('pre').filter({hasText:'"decision": "sensitive"'})).toBeVisible()
  await expect(page.getByText('Configured', {exact:true})).toBeVisible()
  await page.getByRole('button', {name:'Change',exact:true}).click()
  await page.getByLabel('Bearer token (optional)').fill('new-token')
  await page.getByLabel('URL', {exact:true}).fill('https://example.com/check')
  await expect(page.getByText(/The service URL changed/)).toBeVisible()
  await page.getByRole('button', {name:'Save',exact:true}).click()
  await expect.poll(() => settings.provider).toBe('external')
  expect(settings.url).toBe('https://example.com/check')
  await page.getByRole('button', {name:'Remove',exact:true}).click()
  await page.getByRole('button', {name:'Save',exact:true}).click()
  await expect.poll(() => hasToken).toBe(false)
  await choose('Built-in dictionary')
  await expect(page.locator('table')).toBeVisible()
  await expect(page.getByLabel('URL', {exact:true})).toHaveCount(0)
  await choose('Off')
  await page.getByRole('button', {name:'Save',exact:true}).click()
  await expect.poll(() => settings.enabled).toBe(false)
  expect(settings.provider).toBe('local')
})
