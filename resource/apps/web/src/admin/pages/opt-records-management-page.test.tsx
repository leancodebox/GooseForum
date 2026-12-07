import { act, cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, onTestFinished, vi } from 'vitest'
import type { GooseAdminApi } from '@gooseforum/client'
import { OptRecordsManagementPage } from './opt-records-management-page'

afterEach(cleanup)

it('keeps the selected page size when an older response arrives last', async () => {
  let finish!: () => void
  const old = new Promise(resolve => { finish = () => resolve({ page: 0, pageSize: 20, total: 200, list: [] }) })
  const records = vi.fn().mockReturnValueOnce(old).mockResolvedValue({ page: 0, pageSize: 10, total: 300, list: [] })
  const api = { audit: { records } } as unknown as GooseAdminApi
  const scroll = Object.getOwnPropertyDescriptor(HTMLElement.prototype, "scrollIntoView")
  Object.defineProperty(HTMLElement.prototype, "scrollIntoView", { configurable: true, value: vi.fn() })
  onTestFinished(() => { if (scroll) Object.defineProperty(HTMLElement.prototype, "scrollIntoView", scroll); else Reflect.deleteProperty(HTMLElement.prototype, "scrollIntoView") })
  const user = userEvent.setup()
  render(<OptRecordsManagementPage api={api} text={key => key} locale="en" />)
  screen.getByRole('combobox').focus()
  await user.keyboard('{ArrowDown}')
  await user.click(await screen.findByRole('option', { name: '10' }))
  await screen.findByText('300')
  await act(async () => { finish(); await old })
  expect(records.mock.calls.map(([query]) => query.pageSize)).toEqual([20, 10])
  expect(screen.getByRole('combobox').textContent).toContain('10')
  expect(screen.getByText('300')).toBeTruthy()
})
