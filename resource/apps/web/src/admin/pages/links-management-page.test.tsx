import { act, cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'
import type { GooseAdminApi } from '@gooseforum/client'
import { LinksManagementPage } from './links-management-page'

afterEach(() => { cleanup(); vi.unstubAllGlobals() })

it.each(['Group', 'Link'])('preserves the %s draft when the interface language changes', async name => {
  vi.stubGlobal("ResizeObserver", class { observe() {} unobserve() {} disconnect() {} })
  const links = vi.fn().mockResolvedValue([{ name: 'Group', links: [{ name: 'Link', url: '/example' }] }])
  const api = { pages: { links } } as unknown as GooseAdminApi
  const user = userEvent.setup()
  const { rerender } = render(<LinksManagementPage api={api} text={key => key} />)
  const buttons = await screen.findAllByTitle('edit')
  await user.click(buttons[name === 'Group' ? 0 : 1])
  await user.type(screen.getByDisplayValue(name), ' draft')
  await act(async () => { rerender(<LinksManagementPage api={api} text={key => 'translated ' + key} />); await Promise.resolve() })
  await screen.findAllByTitle('translated edit')
  expect(screen.getByDisplayValue(name + ' draft')).toBeTruthy()
  expect(links).toHaveBeenCalledTimes(1)
})
