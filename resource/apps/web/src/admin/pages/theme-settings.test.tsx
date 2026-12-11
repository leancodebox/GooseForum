import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'
import type { GooseAdminApi, ThemeCatalog } from '@gooseforum/client'
import { ThemeSettings } from './theme-settings'

afterEach(cleanup)

it.each([true, false])('pins generation and retains the input on conflict (active: %s)', async active => {
  const theme = { id: 'demo', name: 'Demo', version: '1.0.0', digest: 'abc' }
  const catalog: ThemeCatalog = { generation: 2, revision: 1, active: active ? 'abc' : 'default', previous: '', packages: [theme] }
  const profile = async () => ({ generation: 2, active, digest: 'abc', values: {}, fields: [
    { key: 'author', label: 'Author', type: 'switch', default: true },
    { key: 'items', label: 'Items', type: 'list', fields: [{ key: 'title', type: 'text', label: 'Title' }] },
  ] })
  const saveProfile = vi.fn().mockRejectedValue({ status: 409 })
  const api = { themes: { profile, saveProfile } } as unknown as GooseAdminApi
  const close = vi.fn()
  const user = userEvent.setup()
  render(<ThemeSettings theme={theme} catalog={catalog} api={api} t={key => key} close={close} />)
  await user.click(await screen.findByLabelText('Author'))
  await user.click(screen.getByText('create'))
  await user.type(screen.getByLabelText('Title'), 'Hello')
  await user.click(screen.getByText(active ? 'themePublish' : 'save'))
  expect(saveProfile).toHaveBeenCalledWith({ generation: 2, digest: 'abc', mode: active ? 'publish' : 'save', values: { author: false, items: [{ title: 'Hello' }] } })
  expect(await screen.findByText('themeConflict')).toBeTruthy()
  expect(screen.getByDisplayValue('Hello')).toBeTruthy()
  expect(close).not.toHaveBeenCalled()
})
