import { expect, test } from './fixtures'

test('manages group members and inspects explicit category grants', async ({ page }) => {
  await page.route('**/__goose_page/**', route => route.fulfill({ json: {
    component: 'admin.shell', props: {}, url: '/admin/access-groups?lang=en', version: '1.0', meta: { title: 'Access groups' },
    layout: { site: { name: 'GooseForum', description: '', logo: '', favicon: '', brandType: 'default', brandText: '', brandImage: '' }, viewer: { id: 1, username: 'admin', email: 'admin@example.com', avatarUrl: '', isAuthenticated: true, canAccessAdmin: true, isModerator: false, requiresEmailVerification: false, adminPermissions: [4] }, header: [], sidebar: { activeKey: 'topics', categories: [] }, footer: { links: [], primary: [] }, unread: { notifications: false, messages: false }, theme: { enabled: false, current: 'gf-light', themeColor: '#fbfdff' } },
  } }))

  const userId = '9007199254740993'
  let saved = false
  await page.route('**/api/admin/user-lookup', route => {
    const { query, byId } = route.request().postDataJSON()
    expect(byId).toBe(query === userId)
    return route.fulfill({ json: { code: 0, result: [{ id: userId, username: 'alice', nickname: '小王' }] } })
  })
  await page.route('**/api/admin/access-group/member-save', route => {
    expect(route.request().postDataJSON()).toEqual({ groupId: 2, userId, memberRole: 'manager' })
    saved = true
    return route.fulfill({ json: { code: 0, result: 8 } })
  })
  let reviewed = false
  await page.route('**/api/admin/access-control/overview', route => route.fulfill({json: {code: 0, result: {
    categories: [{id: 9, name: 'Public forum', isRestricted: false}],
    groups: [
      {id: 1, systemKey: 'everyone', name: 'Everyone', status: 1, grants: [], members: []},
      {id: 2, name: 'Editors', joinMode: 'application', status: 1, grants: [], members: [
        {id: 7, userId: 7, username: 'Alex', memberRole: 'member', status: reviewed ? 1 : 2},
      ]},
    ],
  }}}))
  await page.route('**/api/admin/access-group/application-review', route => {
    expect(route.request().postDataJSON()).toEqual({groupId: 2, memberId: 7, approve: true})
    reviewed = true
    return route.fulfill({json: {code: 0}})
  })
  await page.goto('/admin/access-groups?lang=en')
  await expect(page.getByRole('heading', {name: 'Everyone'})).toBeVisible()
  const sidebar = page.locator('aside').filter({has: page.locator('#access-group-picker')})
  const details = page.getByRole('heading', {name: 'Everyone'}).locator('xpath=ancestor::section[1]/parent::*')
  const sidebarBox = await sidebar.boundingBox()
  const detailBox = await details.boundingBox()
  if (!sidebarBox || !detailBox) throw new Error('Group layout is missing')
  const desktop = await page.evaluate(() => matchMedia('(min-width: 48rem)').matches)
  expect(detailBox.height).toBeGreaterThanOrEqual(desktop ? 384 : 288)
  if (desktop) expect(Math.abs(sidebarBox.y + sidebarBox.height - detailBox.y - detailBox.height)).toBeLessThan(1)
  await expect(page.getByRole('tab')).toHaveCount(0)
  await expect(page.getByText('Public forum')).toHaveCount(0)
  await page.getByRole('combobox').click()
  await page.getByRole('option', {name: 'All categories'}).click()
  await expect(page.getByText('No explicit grant')).toBeVisible()
  const groups = page.getByRole('navigation', {name: 'Groups', exact:true})
  if (!await groups.isVisible()) await page.getByRole('button', {name: 'Everyone', exact:true}).click()
  await groups.getByRole('button', {name: /Editors.*1 pending/}).click()
  await expect(page.getByRole('tab', {name: /Members/})).toHaveAttribute('aria-selected','true')
  await expect(page.getByRole('textbox', {name:'Username or user ID'})).toHaveCount(0)
  const trigger = page.getByRole('button', {name:'Add member', exact:true})
  await trigger.click()
  const dialog = page.getByRole('dialog', {name:'Add member'})
  const picker = dialog.locator('#access-member')
  const input = page.getByRole('combobox', {name:'Member', exact:true})
  const submit = dialog.getByRole('button', {name:'Add member', exact:true})
  await picker.click()
  await input.fill('alice')
  await input.press('Escape')
  await expect(dialog).toBeVisible()
  await dialog.getByRole('button', {name:'Cancel'}).click()
  await expect(dialog).toHaveCount(0)
  await expect(trigger).toBeFocused()
  await trigger.click()
  const before = await dialog.evaluate(element => element.clientHeight)
  await picker.click()
  await expect(input).toHaveValue('')
  await input.fill('小王')
  const candidate = page.getByRole('option', { name: /小王.*@alice/ })
  await expect(candidate).toBeVisible()
  expect(await dialog.evaluate(element => element.clientHeight)).toBe(before)
  await expect(candidate).not.toContainText(userId)
  await input.press('ArrowDown')
  await input.press('Enter')
  await expect(picker).toContainText('小王')
  await expect(picker).not.toContainText(userId)
  await picker.click()
  await input.fill(userId)
  await candidate.click()
  await page.locator('form').getByRole('combobox').click()
  await page.getByRole('option', {name:'Manager', exact:true}).click()
  await submit.click()
  await expect(input).toHaveCount(0)
  expect(saved).toBe(true)
  await page.getByRole('button', {name:'Approve'}).click()
  await expect(page.getByRole('button', {name:'Approve'})).toHaveCount(0)
  await page.getByRole('button', {name:'Actions', exact:true}).click()
  await page.getByRole('menuitem', {name:'Delete'}).click()
  await expect(page.getByRole('dialog', {name:/Delete access group.*Editors/})).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth > innerWidth + 1)).toBe(false)
})
