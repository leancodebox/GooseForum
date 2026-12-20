import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeAll, expect, it, vi } from 'vitest'
import type { GooseAdminApi } from '@gooseforum/client'
import PluginsPage from './theme-plugins'
import ThemesPage from './themes-page'

beforeAll(() => {
  Object.defineProperty(HTMLElement.prototype, 'hasPointerCapture', { configurable: true, value: () => false })
  Object.defineProperty(HTMLElement.prototype, 'scrollIntoView', { configurable: true, value: vi.fn() })
})

afterEach(() => {
  cleanup()
  window.history.replaceState({}, '', '/')
})

it('does not substitute the live version for a removed target', async () => {
  const plugins = vi.fn()
  const api = { themes: { list: async () => ({ active: 'default', packages: [] }), plugins } } as unknown as GooseAdminApi
  render(<PluginsPage search="?digest=removed" api={api} locale="zh" />)
  await screen.findByText('此版本已不存在，请重新选择。')
  expect(plugins).not.toHaveBeenCalled()
})

it('groups releases and shows hooks only in theme details', async () => {
  const packages = ['abc', 'def'].map((digest, i) => ({ id: 'demo', name: 'Demo', version: '1.0.' + i, digest, hasSlots: true }))
  const api = {
    themes: {
      list: async () => ({ generation: 1, revision: 1, active: 'default', packages }),
      plugins: vi.fn(async () => ({ generation: 1, slots: [{ id: 'aside', name: 'Sidebar', contract: 1 }], config: { bindings: {} } })),
    },
    dashboard: { nodes: async () => ({ nodes: [{ instanceId: 'n', name: 'web-1', state: 'lost' }] }) },
  } as unknown as GooseAdminApi
  const user = userEvent.setup()
  render(<ThemesPage api={api} locale="zh" />)
  expect((await screen.findByRole('alert')).textContent).toContain('web-1')
  expect(screen.getByRole('list', { name: '主题管理' }).children).toHaveLength(2)
  expect(api.themes.plugins).not.toHaveBeenCalled()
  expect(screen.queryByText('此主题未开放插件点')).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Demo' }))
  await user.click(await screen.findByRole('combobox'))
  await user.click(await screen.findByRole('option', { name: '1.0.0' }))
  await screen.findByText('插件点 1')
  screen.getByText('aside · v1')
  expect(api.themes.plugins).toHaveBeenLastCalledWith('abc')
})

it('disables a global plugin before removing its version without a theme slot', async () => {
  const plugin = { id: 'metrics', name: 'Metrics', version: '1.0.0', target: 'global', digest: 'global-p' }
  const config = { bindings: {}, slots: {} }
  const view = { generation: 2, packages: [plugin], slots: [], config }
  const savePlugin = vi.fn().mockResolvedValueOnce(view).mockResolvedValueOnce({ ...view, generation: 3, packages: [] })
  const api = { themes: {
    list: async () => ({ active: 'default', packages: [], generation: 1 }),
    plugins: async () => ({ ...view, generation: 1, references: { 'global-p': ['@site'] } }),
    savePlugin,
  } } as unknown as GooseAdminApi
  const user = userEvent.setup()
  render(<PluginsPage api={api} locale="zh" />)
  await user.click(await screen.findByRole('button', { name: '卸载插件 Metrics 1.0.0' }))
  expect(savePlugin).not.toHaveBeenCalled()
  await user.click(screen.getByRole('button', { name: '停用此版本' }))
  expect(savePlugin).toHaveBeenCalledWith(expect.objectContaining({ generation: 1, action: 'disableAll', plugin: 'global-p' }))
  await user.click(await screen.findByRole('button', { name: '卸载插件' }))
  expect(savePlugin).toHaveBeenLastCalledWith(expect.objectContaining({ generation: 2, action: 'remove', plugin: 'global-p' }))
  expect(screen.queryByText('Metrics 1.0.0')).toBeNull()
})

it('keeps the published status when previewing a theme without a compatible sidebar', async () => {
  const api = { themes: {
    list: async () => ({ active: 'default', packages: [{ name: 'Minimal', digest: 'abc' }], generation: 1 }),
    plugins: async () => ({
      generation: 1, slots: [], published: { p: true },
      packages: [{ id: 'notice', digest: 'p', name: 'Notice', target: 'slot', slot: 'sidebar', contract: 1 }],
      config: { bindings: { p: { enabled: true, values: {} } }, slots: {} },
    }),
  } } as unknown as GooseAdminApi
  render(<PluginsPage api={api} locale="zh" search="?digest=abc" />)
  await screen.findByText('已启用')
  expect(screen.queryByText('已暂停')).toBeNull()
})

it('switches between plugin empty states without activating a theme', async () => {
  const list = async () => ({ generation: 1, active: 'abc', packages: [{ name: 'Demo', digest: 'abc', version: '1.0.0' }] })
  const plugins = vi.fn(async (digest: string) => ({
    generation: 1, slots: digest === 'abc' ? [{ id: 'aside', name: 'Sidebar', contract: 1 }] : [],
    packages: [], config: { bindings: {}, slots: {} },
  }))
  const change = vi.fn()
  const api = { themes: { list, plugins, change } } as unknown as GooseAdminApi
  const user = userEvent.setup()
  render(<PluginsPage api={api} locale="zh" />)
  await screen.findByText('尚未安装插件。')
  expect(screen.queryByText('Sidebar')).toBeNull()
  const select = screen.getByRole('combobox')
  await user.click(select)
  await user.click(await screen.findByRole('option', { name: /内嵌主题/ }))
  await screen.findByText('尚未安装插件。')
  expect(screen.getByRole('button', { name: '安装插件' }).hasAttribute('disabled')).toBe(false)
  expect(screen.queryByText('Sidebar')).toBeNull()
  await user.click(select)
  await user.click(await screen.findByRole('option', { name: /Demo/ }))
  await screen.findByText('尚未安装插件。')
  expect(screen.queryByText('Sidebar')).toBeNull()
  expect(plugins.mock.calls.flat()).toEqual(['abc', 'default', 'abc'])
  expect(change).not.toHaveBeenCalled()
})

it('lists each installed package once and only lets compatible plugins publish', async () => {
  const view = {
    generation: 1, slots: [{ id: 'aside', name: 'Sidebar', contract: 1 }],
    packages: [
      { id: 'notice', name: 'Notice', digest: 'p', slot: 'aside', contract: 1 },
      { id: 'old', name: 'Old', digest: 'q', slot: 'aside', contract: 2 },
      { id: 'other', name: 'Other', digest: 'r', slot: 'footer', contract: 1 },
    ],
    config: { slots: {}, bindings: {} },
  }
  const savePlugin = vi.fn().mockResolvedValue({ ...view, config: { slots: {}, bindings: { p: { enabled: true } } } })
  const api = { themes: {
    list: async () => ({ generation: 1, active: 'abc', packages: [{ name: 'Demo', digest: 'abc' }] }),
    plugins: async () => view, savePlugin,
  } } as unknown as GooseAdminApi
  const user = userEvent.setup()
  render(<PluginsPage api={api} locale="zh" />)
  await screen.findByText('已停用')
  expect(screen.getAllByRole('listitem')).toHaveLength(3)
  screen.getByText('插件点协议版本不匹配')
  screen.getByText('插件点不存在')
  await user.click(screen.getByRole('button', { name: '设置' }))
  await user.click(screen.getByLabelText('启用插件'))
  await user.click(screen.getByRole('button', { name: '保存' }))
  await screen.findByText('已启用')
  expect(savePlugin).toHaveBeenCalledWith(expect.objectContaining({ digest: 'abc', plugin: 'p', enabled: true }))
})

it('blocks editing when the catalog changes while plugin settings load', async () => {
  const api = { themes: {
    list: async () => ({ generation: 1, active: 'default', packages: [] }),
    plugins: async () => ({ generation: 2, slots: [{ id: 'aside', name: 'Sidebar', contract: 1 }] }),
  } } as unknown as GooseAdminApi
  render(<PluginsPage api={api} locale="zh" />)
  await screen.findByRole('alert')
  expect(screen.queryByText('Sidebar')).toBeNull()
})

it('keeps theme rows in place after activation without showing sync details when healthy', async () => {
  const catalog = { generation: 1, active: 'default', packages: [{ id: 'demo', name: 'Demo', version: '1', digest: 'abc' }] }
  const api = { themes: {
    list: async () => catalog,
    check: async () => ({ before: { digest: 'default' }, after: { digest: 'abc' }, revision: 2 }),
    change: async () => ({ ...catalog, generation: 2, active: 'abc' }),
  }, dashboard: { nodes: async () => ({ nodes: [] }) } } as unknown as GooseAdminApi
  const user = userEvent.setup()
  render(<ThemesPage api={api} locale="zh" />)
  const list = await screen.findByRole('list', { name: '主题管理' })
  const [builtin, demo] = Array.from(list.children)
  expect(builtin.textContent).toContain('使用中')
  await user.click(screen.getByRole('button', { name: '启用' }))
  await user.click(await screen.findByRole('button', { name: '启用' }))
  await screen.findByText('使用中')
  expect(list.children[0]).toBe(builtin)
  expect(list.children[1]).toBe(demo)
  expect(demo.textContent).toContain('使用中')
  expect(screen.queryByText('回滚')).toBeNull()
  await user.click(screen.getByRole('button', { name: 'Demo' }))
  await screen.findByRole('dialog')
  expect(screen.queryByText('回滚')).toBeNull()
})

it('saves an explicit false when a default-on theme switch is turned off', async () => {
  const catalog = { generation: 1, active: 'abc', packages: [{ id: 'simple', name: 'Simple', digest: 'abc', hasFields: true }] }
  const saveProfile = vi.fn().mockResolvedValue(catalog)
  const api = { themes: {
    list: async () => catalog, saveProfile,
    profile: async () => ({
      generation: 1, digest: 'abc', active: true, values: {},
      fields: [{ key: 'sidebar', label: '显示侧栏', type: 'switch', default: true }],
    }),
  }, dashboard: { nodes: async () => ({ nodes: [] }) } } as unknown as GooseAdminApi
  const user = userEvent.setup()
  render(<ThemesPage api={api} locale="zh" />)
  await user.click(await screen.findByRole('button', { name: '设置' }))
  await user.click(await screen.findByRole('switch', { name: '显示侧栏', checked: true }))
  await user.click(screen.getByRole('button', { name: '保存' }))
  expect(saveProfile).toHaveBeenCalledWith(expect.objectContaining({ values: { sidebar: false } }))
})

it('keeps the generation shown before a concurrent refresh when activating a theme', async () => {
  const catalog = { generation: 4, active: 'default', packages: [{ id: 'demo', name: 'Demo', version: '1.0.0', digest: 'abc' }] }
  const change = vi.fn().mockRejectedValue({ status: 409 })
  let refresh!: (nodes: unknown) => void
  const nodes = new Promise(resolve => { refresh = resolve })
  const list = vi.fn().mockResolvedValueOnce(catalog).mockResolvedValue({ ...catalog, generation: 5, revision: 5 })
  const check = vi.fn().mockResolvedValue({ before: { digest: 'default' }, after: { digest: 'abc' }, revision: 5 })
  const api = { themes: { list, change, check }, dashboard: { nodes: () => nodes } } as unknown as GooseAdminApi
  const user = userEvent.setup()
  render(<ThemesPage api={api} locale="zh" />)
  await user.click(await screen.findByRole('button', { name: '启用' }))
  refresh({ nodes: [{ instanceId: 'A', state: 'ready', theme: { generation: 5 } }] })
  await screen.findByText('版本冲突，请刷新后重试')
  await user.click(screen.getByRole('button', { name: '启用' }))
  expect(check).toHaveBeenCalledWith('activate', 'abc', 4)
  expect(change).not.toHaveBeenCalled()
})

it('only installs the inspected file after confirmation', async () => {
  const catalog = { generation: 3, active: 'default', packages: [] }
  const inspect = vi.fn().mockResolvedValue({ generation: 3, digest: 'abc', name: 'Demo', version: '1' })
  const install = vi.fn().mockResolvedValue(catalog)
  const api = { themes: { list: async () => catalog, inspect, install }, dashboard: { nodes: async () => ({ nodes: [] }) } } as unknown as GooseAdminApi
  const user = userEvent.setup()
  render(<ThemesPage api={api} locale="zh" />)
  const file = new File(['zip'], 'demo.zip')
  async function start() {
    await user.click(await screen.findByRole('button', { name: '安装主题' }))
    await user.upload(screen.getByLabelText('ZIP'), file)
    await screen.findByText('检查通过')
  }
  await start()
  await user.click(screen.getByRole('button', { name: '取消' }))
  expect(install).not.toHaveBeenCalled()
  await start()
  await user.click(screen.getByRole('button', { name: '安装主题' }))
  expect(install).toHaveBeenCalledWith(file, 3, 'abc')
})
