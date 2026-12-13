import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'
import type { GooseAdminApi } from '@gooseforum/client'
import { LinksManagementPage } from './links-management-page'

afterEach(() => { cleanup(); vi.unstubAllGlobals(); vi.restoreAllMocks() })

it.each([false, true])('moves a link into another group (empty: %s) without changing duplicate URLs', async empty => {
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  const first = { name: 'First', url: '/same', status: 0 }
  const rest = empty ? [] : [{ name: 'Other', url: '/same', status: 1 }]
  const saveLinks = vi.fn().mockResolvedValue(undefined)
  const links = async () => [{ name: 'A', links: [first] }, { name: 'B', links: rest }]
  const api = { pages: { links, saveLinks } } as unknown as GooseAdminApi
  render(<LinksManagementPage api={api} text={key => key} />)
  const handle = await screen.findByRole('button', { name: 'First' })
  const group = screen.getByText('B').closest('section')!
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
    const top = group.contains(this) ? 200 : 0
    return this.tagName === 'ARTICLE' ? new DOMRect(0, top + 40, 240, 60) : new DOMRect(0, top, 500, 120)
  })
  const pointer = { pointerId: 1, isPrimary: true, button: 0, clientX: 10 }
  fireEvent.pointerDown(handle, { ...pointer, clientY: 60 })
  fireEvent.pointerMove(document, { ...pointer, clientY: 80 })
  fireEvent.pointerMove(document, { ...pointer, clientY: 260 })
  // dnd-kit keeps its document click guard for 50ms after pointerup.
  vi.useFakeTimers()
  try {
    fireEvent.pointerUp(document, { ...pointer, clientY: 260 })
    act(() => vi.advanceTimersByTime(50))
  } finally {
    vi.useRealTimers()
  }
  await waitFor(() => expect(saveLinks).toHaveBeenCalledWith([{ name: 'A', links: [] }, { name: 'B', links: [first, ...rest] }]))
})

it('toggles visibility directly without changing the link or its position', async () => {
  const link = { name: 'Demo', url: '/demo', status: 1 }
  const saveLinks = vi.fn().mockResolvedValue(undefined)
  const api = { pages: { links: async () => [{ name: 'Group', links: [link] }], saveLinks } } as unknown as GooseAdminApi
  render(<LinksManagementPage api={api} text={key => key} />)
  const user = userEvent.setup()
  await user.click(await screen.findByRole('button', { name: 'visible Demo', pressed: true }))
  expect(saveLinks).toHaveBeenCalledWith([{ name: 'Group', links: [{ ...link, status: 0 }] }])
  await user.click(screen.getByRole('button', { name: 'visible Demo', pressed: false }))
  expect(saveLinks).toHaveBeenLastCalledWith([{ name: 'Group', links: [link] }])
})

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
