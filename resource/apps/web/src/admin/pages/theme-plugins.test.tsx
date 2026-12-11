import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'
import type { GooseAdminApi } from '@gooseforum/client'
import PluginsPage from './theme-plugins'

afterEach(cleanup)

it('browses installed and built-in plugin slots without activating a theme', async () => {
  const list = async () => ({ generation: 1, active: 'abc', packages: [{ name: 'Demo', digest: 'abc', version: '1.0.0' }] })
  const plugins = vi.fn(async (digest: string) => ({
    generation: 1, slots: digest === 'abc' ? [{ id: 'aside', name: 'Sidebar', contract: 1 }] : [],
    packages: [], config: { bindings: {}, slots: {} },
  }))
  const change = vi.fn()
  const api = { themes: { list, plugins, change } } as unknown as GooseAdminApi
  const user = userEvent.setup()
  render(<PluginsPage api={api} locale="zh" />)
  await screen.findByText('Sidebar')
  const select = screen.getByRole('combobox')
  await user.selectOptions(select, 'default')
  await screen.findByText('此主题未开放插件点')
  expect(screen.queryByText('Sidebar')).toBeNull()
  await user.selectOptions(select, 'abc')
  await screen.findByText('Sidebar')
  expect(plugins.mock.calls.flat()).toEqual(['abc', 'default', 'abc'])
  expect(change).not.toHaveBeenCalled()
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
