import { expect, test } from './fixtures'
import type { StorageOverview } from '@gooseforum/client'

test('save an OpenList connection and select it for new attachments', async ({ page }) => {
  await page.route('**/__goose_page/**', (route) =>
    route.fulfill({
      json: {
        component: 'admin.shell',
        props: {},
        url: '/admin/settings/storage?lang=en',
        version: '1.0',
        meta: { title: 'File storage' },
        layout: {
          site: {
            name: 'GooseForum',
            description: '',
            logo: '',
            favicon: '',
            brandType: 'default',
            brandText: '',
            brandImage: '',
          },
          viewer: {
            id: 1,
            username: 'admin',
            email: '',
            avatarUrl: '',
            isAuthenticated: true,
            canAccessAdmin: true,
            isModerator: false,
            requiresEmailVerification: false,
            adminPermissions: [0],
          },
          header: [],
          sidebar: { activeKey: 'topics', categories: [] },
          footer: { links: [], primary: [] },
          unread: { notifications: false, messages: false },
          theme: { enabled: false, current: 'gf-light', themeColor: '#fbfdff' },
        },
      },
    }),
  )
  const data: StorageOverview = {
    revision: 1,
    imageConnectionId: 'database',
    attachmentConnectionId: 'database',
    connections: [],
  }
  await page.route('**/api/admin/storage/settings', async (route) => {
    if (route.request().method() === 'PUT') {
      const selection = route.request().postDataJSON()
      expect(selection).toEqual({ revision: 4, imageConnectionId: 'database', attachmentConnectionId: 'mount' })
      Object.assign(data, selection, { revision: 5 })
    }
    await route.fulfill({ json: { code: 0, result: data } })
  })
  await page.route('**/api/admin/storage/connections', async (route) => {
    const { location, driver, purpose, name, credentials } = route.request().postDataJSON()
    expect(credentials).toEqual({ username: 'fixture', password: 'test-secret' })
    expect(purpose).toBe('attachment')
    data.connections.push({
      id: 'mount',
      location,
      driver,
      purpose,
      name,
      archived: false,
      configured: { username: true, password: true, accessKey: false, secretKey: false, sessionToken: false },
    })
    data.revision++
    await route.fulfill({ json: { code: 0, result: { id: 'mount', revision: data.revision } } })
  })
  if (!test.info().project.name.includes('mobile')) await page.setViewportSize({ width: 1280, height: 640 })
  await page.goto('/admin/settings/storage?lang=en')
  await page.getByRole('button', { name: 'Add connection', exact: true }).click()
  const editor = page.getByRole('dialog')
  await expect(editor.getByLabel('Session Token')).toBeInViewport({ ratio: 1 })
  await expect(editor.getByRole('button', { name: 'Save', exact: true })).toBeInViewport({ ratio: 1 })
  await expect
    .poll(() => editor.locator('form').evaluate((form) => form.scrollHeight - form.clientHeight))
    .toBeLessThanOrEqual(1)
  const form = page.locator('form').filter({ has: page.getByLabel('Connection name', { exact: true }) })
  await form.getByLabel('Connection name', { exact: true }).fill('Private mount')
  await form.getByRole('combobox', { name: 'Storage type' }).click()
  await page.getByRole('option', { name: 'OpenList', exact: true }).click()
  const hint = page.getByRole('tooltip', { name: 'OpenList supports attachment uploads only.' })
  const trigger = editor.getByRole('button', { name: 'Purpose', exact: true })
  await expect(editor.getByRole('combobox', { name: 'Purpose' })).toBeDisabled()
  await expect(hint).toBeHidden()
  if (test.info().project.use.hasTouch) await trigger.tap()
  else await trigger.hover()
  await expect(hint).toBeVisible()
  await form.getByLabel('Service URL').fill('https://storage.example')
  await form.getByLabel('Directory', { exact: true }).fill('/private')
  await form.getByLabel('username').fill('fixture')
  await form.getByLabel('password').fill('test-secret')
  await page.getByRole('dialog').getByRole('button', { name: 'Save', exact: true }).click()
  const current = page.getByRole('region', { name: 'Current upload destinations' })
  const connections = page.getByRole('region', { name: 'Storage connection', exact: true })
  await expect(current.getByText('Forum database', { exact: true })).toHaveCount(2)
  await expect(connections.getByText('In use', { exact: true })).toHaveCount(0)
  let archiveRequests = 0
  for (const action of ['archive', 'restore']) {
    await page.route('**/api/admin/storage/connections/mount/' + action, async (route) => {
      expect(route.request().method()).toBe('POST')
      expect(route.request().postDataJSON()).toEqual({ revision: data.revision })
      if (action === 'archive') archiveRequests++
      data.connections[0].archived = action === 'archive'
      data.revision++
      if (action === 'archive') {
        await route.fulfill({ status: 503, json: { code: 1, messageCode: 'admin.config.publishFailed', message: 'Storage settings saved. Cross-instance notification failed.' } })
        return
      }
      await route.fulfill({ json: { code: 0, result: { revision: data.revision } } })
    })
  }
  const archive = connections.getByRole('button', { name: 'Archive', exact: true })
  const confirm = page.getByRole('dialog', { name: 'Confirm archive · Private mount' })
  await archive.click()
  await expect(confirm.getByRole('button', { name: 'Cancel' })).toBeFocused()
  await confirm.getByRole('button', { name: 'Cancel' }).click()
  await expect(confirm).toBeHidden()
  expect(archiveRequests).toBe(0)
  await archive.click()
  await confirm.getByRole('button', { name: 'Confirm archive', exact: true }).click()
  await expect(connections.getByText('Archived', { exact: true })).toBeVisible()
  await expect(page.getByText(/notification failed/i).first()).toBeVisible()
  expect(archiveRequests).toBe(1)
  await connections.getByRole('button', { name: 'Restore', exact: true }).click()
  await expect(connections.getByText('Archived', { exact: true })).toHaveCount(0)
  await expect(current.getByText('Forum database', { exact: true })).toHaveCount(2)
  const change = current.getByRole('button', { name: 'Change destinations' })
  const dialog = page.getByRole('dialog')
  async function chooseMount() {
    await change.click()
    await dialog.getByRole('combobox', { name: 'Attachment storage' }).click()
    await page.getByRole('option', { name: 'Private mount · OpenList' }).click()
  }
  await chooseMount()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(current.getByText('Forum database', { exact: true })).toHaveCount(2)
  await chooseMount()
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(current.getByText('Private mount · OpenList')).toBeVisible()
  await page.reload()
  await expect(current.getByText('Forum database', { exact: true })).toHaveCount(1)
  await expect(current.getByText('Private mount · OpenList')).toBeVisible()
  await expect(connections.getByText('In use', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Edit', exact: true }).click()
  await trigger.focus()
  await expect(hint).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(hint).toBeHidden()
  await expect(page.getByLabel('password')).toHaveValue('')
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true)
})
