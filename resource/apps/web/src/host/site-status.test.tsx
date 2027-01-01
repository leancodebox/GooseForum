import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { GooseSiteApi } from '@gooseforum/client'
import { SiteStatusNotice } from './site-status'

beforeEach(() => {
  vi.useFakeTimers()
  document.documentElement.lang = 'en'
  Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' })
})
afterEach(() => { cleanup(); vi.useRealTimers(); vi.restoreAllMocks() })
const snapshot = (data: object) => [{ channel: 'site', type: 'status.snapshot', data }]
const apiFor = (status: (signal?: AbortSignal) => unknown, events = vi.fn().mockResolvedValue(snapshot({ deploymentId: 'old' }))) => ({ status, events }) as unknown as GooseSiteApi
const flush = async () => { await act(async () => { await Promise.resolve() }) }

it('replays changes and advances the cursor even when the dot is unchanged', async () => {
  const unread = { notifications: true, messages: false }
  const changes = [{ id: 'b', kind: 'notifications' }, { id: 'c', kind: 'messages' }]
  const events = vi.fn().mockResolvedValue(snapshot({ unread, unreadCursor: 'c', unreadChanges: changes }))
  const listener = vi.fn()
  window.addEventListener('goose:unread-changes', listener)
  try {
    render(<SiteStatusNotice api={apiFor(() => ({ unread, unreadCursor: 'a' }), events)} />)
    await flush()
    await act(async () => { await vi.advanceTimersByTimeAsync(120) })
    expect(events.mock.calls[0][2].unreadCursor).toBe('a')
    expect(events.mock.calls[1][2].unreadCursor).toBe('c')
    expect(listener).toHaveBeenCalledOnce()
    expect(listener.mock.calls[0][0].detail).toEqual(changes)
  } finally {
    window.removeEventListener('goose:unread-changes', listener)
  }
})

it('advances site and personal positions independently in one poll', async () => {
  const initial = { deploymentId: 'old', publicMaxTopicId: 10, siteCursor: 's1', unreadCursor: 'u1', unread: { notifications: false } }
  const events = vi.fn()
    .mockResolvedValueOnce(snapshot(initial))
    .mockResolvedValueOnce([
      { channel: 'site', type: 'topics.publicMaxChanged', data: { siteCursor: 's2', publicMaxTopicId: 11 } },
      { channel: 'me', type: 'unread.changed', data: { unreadCursor: 'u2', unread: { notifications: true } } },
    ])
    .mockResolvedValueOnce([{ channel: 'site', type: 'topics.publicMaxChanged', data: { siteCursor: 's3', publicMaxTopicId: 12 } }])
    .mockResolvedValue([])
  render(<SiteStatusNotice api={apiFor(() => initial, events)} />)
  await flush()
  await act(async () => { await vi.advanceTimersByTimeAsync(310) })
  expect(events.mock.calls[1][2]).toMatchObject({ siteCursor: 's1', unreadCursor: 'u1' })
  expect(events.mock.calls[2][2]).toMatchObject({ siteCursor: 's2', unreadCursor: 'u2' })
  expect(events.mock.calls[3][2]).toMatchObject({ siteCursor: 's3', unreadCursor: 'u2' })
})

it('advances only the report cursor when the report dot stays on', async () => {
  const initial = { deploymentId: 'old', publicMaxTopicId: 10, reportCursor: 'r1', siteCursor: 's', unreadCursor: 'u', unread: { moderationReports: true } }
  const events = vi.fn().mockResolvedValueOnce(snapshot(initial))
    .mockResolvedValueOnce([{ channel: 'me', type: 'moderation.changed', data: { moderationReports: true, reportCursor: 'r2' } }])
    .mockResolvedValue([])
  render(<SiteStatusNotice api={apiFor(() => initial, events)} />)
  await flush()
  await act(async () => { await vi.advanceTimersByTimeAsync(210) })
  expect(events.mock.calls[0][0]).toBeUndefined()
  expect(events.mock.calls[0][2]).toEqual({ reportCursor: 'r1', siteCursor: 's', unreadCursor: 'u' })
  expect(events.mock.calls[1][2]).toMatchObject({ reportCursor: 'r1', siteCursor: 's', unreadCursor: 'u' })
  expect(events.mock.calls[2][2]).toMatchObject({ reportCursor: 'r2', siteCursor: 's', unreadCursor: 'u' })
})

it('keeps polling after empty timeouts and calibrates separately', async () => {
  const initial = { deploymentId: 'old', publicMaxTopicId: 10, siteCursor: 'site' }
  const events = vi.fn().mockImplementation(() => new Promise(resolve => setTimeout(() => resolve([]), 25_000)))
  render(<SiteStatusNotice api={apiFor(() => initial, events)} />)
  await flush()
  await act(async () => { await vi.advanceTimersByTimeAsync(75_400) })
  expect(events.mock.calls.map(call => call[2])).toEqual([
    { siteCursor: 'site' }, { siteCursor: 'site' }, { siteCursor: 'site' }, undefined,
  ])
})

it('recovers a follower gap using its own cursor', async () => {
  const original = Object.getOwnPropertyDescriptor(navigator, 'locks')
  Object.defineProperty(navigator, 'locks', { configurable: true, value: { request: () => new Promise(() => {}) } })
  let receive!: (message: unknown) => void
  vi.stubGlobal('BroadcastChannel', class {
    set onmessage(handler: typeof receive) { receive = handler }
    close() {}
  })
  try {
    const unread = { notifications: true, messages: false }
    const events = vi.fn().mockResolvedValue(snapshot({ unread, unreadCursor: 'c' }))
    events.mockImplementationOnce(async () => {
      window.dispatchEvent(new CustomEvent('goose:unread-status', { detail: { notifications: false } }))
      return snapshot({ unread, unreadCursor: 'b' })
    })
    const { unmount } = render(<SiteStatusNotice viewerId={42} api={apiFor(() => ({ unread, unreadCursor: 'a' }), events)} />)
    await flush()
    receive({ data: { fromCursor: 'b', startedAt: Date.now(), events: snapshot({ unread, unreadCursor: 'c' }) } })
    await flush()
    expect(events.mock.calls[0][2]).toEqual({ viewerId: 42, unreadCursor: 'a' })
    await act(async () => { await vi.advanceTimersByTimeAsync(120) })
    expect(events.mock.calls[1][2]).toEqual({ viewerId: 42, unreadCursor: 'a' })
    unmount()
  } finally {
    vi.unstubAllGlobals()
    if (original) Object.defineProperty(navigator, 'locks', original)
    else Reflect.deleteProperty(navigator, 'locks')
  }
})

it('uses initial HTML baseline, emits unread, and suppresses the same dismissed version', async () => {
  const status = vi.fn().mockResolvedValue({ deploymentId: 'new', unread: { notifications: true } })
  const unread = vi.fn()
  window.addEventListener('goose:unread-status', unread)
  const events = vi.fn().mockResolvedValue(snapshot({ deploymentId: 'new' }))
  render(<SiteStatusNotice api={apiFor(status, events)} initialDeployment="old" />)
  await flush()
  expect(screen.getByRole('status').textContent).toContain('site has been updated')
  expect(unread).toHaveBeenCalledTimes(1)
  fireEvent.click(screen.getByText('Later'))
  await act(async () => { await vi.advanceTimersByTimeAsync(30_000) })
  expect(screen.queryByRole('status')).toBeNull()
  events.mockResolvedValue(snapshot({ deploymentId: 'newer' }))
  await act(async () => { await vi.advanceTimersByTimeAsync(30_000) })
  expect(screen.getByRole('status')).toBeTruthy()
  window.removeEventListener('goose:unread-status', unread)
})

it('pauses hidden tabs, checks on return, and never overlaps requests', async () => {
  let resolve!: (value: unknown) => void
  const status = vi.fn((_signal?: AbortSignal) => new Promise(r => { resolve = r }))
  const events = vi.fn().mockResolvedValue(snapshot({ deploymentId: 'old' }))
  const { unmount } = render(<SiteStatusNotice api={apiFor(status, events)} initialDeployment="old" />)
  await flush()
  fireEvent(document, new Event('visibilitychange'))
  expect(status).toHaveBeenCalledTimes(1)
  Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'hidden' })
  resolve({ deploymentId: 'old' })
  await flush()
  await act(async () => { await vi.advanceTimersByTimeAsync(30_000) })
  expect(status).toHaveBeenCalledTimes(1)
  Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' })
  fireEvent(document, new Event('visibilitychange'))
  expect(status).toHaveBeenCalledOnce()
  expect(events).toHaveBeenCalledOnce()
  const signal = events.mock.calls[0][1] as AbortSignal
  unmount()
  expect(signal.aborted).toBe(true)
})

it('does not mistake network failure for an update; resource errors offer recovery', async () => {
  render(<SiteStatusNotice api={apiFor(vi.fn().mockRejectedValue(new Error('offline')))} initialDeployment="old" admin />)
  await flush()
  expect(screen.queryByRole('status')).toBeNull()
  fireEvent(window, new Event('vite:preloadError'))
  expect(screen.getByRole('status').textContent).toContain('resources failed to load')
  fireEvent.click(screen.getByText('Refresh page'))
  expect(screen.getByRole('dialog').textContent).toContain('unsaved changes')
  fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Later' }))
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(screen.getByRole('status').textContent).toContain('resources failed to load')
})

it('does not overwrite a newer read action with an old poll response', async () => {
  let resolve!: (value: unknown) => void
  const status = vi.fn(() => new Promise(r => { resolve = r }))
  const unread = vi.fn()
  window.addEventListener('goose:unread-status', unread)
  render(<SiteStatusNotice api={apiFor(status)} initialDeployment="old" />)
  await flush()
  fireEvent(window, new CustomEvent('goose:unread-status', { detail: { notifications: false } }))
  resolve({ deploymentId: 'new', unread: { notifications: true } })
  await flush()
  expect(unread).toHaveBeenCalledTimes(1)
  // Discard only stale unread data; deployment detection still works.
  expect(screen.getByRole('status').textContent).toContain('site has been updated')
  window.removeEventListener('goose:unread-status', unread)
})

it('initializes once and applies notification on and off events using the last displayed value', async () => {
  const status = vi.fn().mockResolvedValue({ deploymentId: 'a', unread: { notifications: false } })
  const events = vi.fn().mockResolvedValueOnce(snapshot({ deploymentId: 'a', unread: {} }))
  for (const value of [true, false]) {
    events.mockResolvedValueOnce([{ channel: 'me', type: 'notifications.changed', data: { notifications: value } }])
  }
  const unread = vi.fn()
  window.addEventListener('goose:unread-status', unread)
  try {
    render(<SiteStatusNotice api={{ status, events }} />)
    await flush()
    await act(async () => { await vi.advanceTimersByTimeAsync(100) })
    expect(events).toHaveBeenCalledTimes(2)
    expect(events).toHaveBeenLastCalledWith(false, expect.any(AbortSignal), expect.any(Object))
    expect(unread.mock.lastCall?.[0].detail.notifications).toBe(true)
    await act(async () => { await vi.advanceTimersByTimeAsync(100) })
    expect(events).toHaveBeenLastCalledWith(true, expect.any(AbortSignal), expect.any(Object))
    expect(unread.mock.lastCall?.[0].detail.notifications).toBe(false)
    expect(events).toHaveBeenCalledTimes(3)
    expect(status).toHaveBeenCalledTimes(1)
  } finally {
    window.removeEventListener('goose:unread-status', unread)
  }
})

it('carries the updated moderator flag into the next poll alongside the public maximum', async () => {
  const status = vi.fn().mockResolvedValue({ publicMaxTopicId: 10, unread: { moderationReports: false } })
  const events = vi.fn()
    .mockResolvedValueOnce(snapshot({ publicMaxTopicId: 10, unread: { moderationReports: false } }))
    .mockResolvedValueOnce([{ channel: 'site', type: 'topics.publicMaxChanged', data: { publicMaxTopicId: 11 } },
      { channel: 'me', type: 'moderation.changed', data: { moderationReports: true } }])
    .mockImplementation(() => new Promise(() => {}))
  render(<SiteStatusNotice api={apiFor(status, events)} />)
  await flush()
  await act(async () => { await vi.advanceTimersByTimeAsync(200) })
  expect(events).toHaveBeenNthCalledWith(2, undefined, expect.any(AbortSignal), { publicMaxTopicId: 10, moderationReports: false })
  expect(events).toHaveBeenNthCalledWith(3, undefined, expect.any(AbortSignal), { publicMaxTopicId: 11, moderationReports: true })
})

it('paces repeated immediate snapshots and resumes polling promptly on change', async () => {
  const initial = { unread: { notifications: false }, unreadCursor: 'a' }
  const events = vi.fn().mockResolvedValue(snapshot(initial))
  render(<SiteStatusNotice api={apiFor(() => initial, events)} />)
  await flush()
  await act(async () => { await vi.advanceTimersByTimeAsync(1_000) })
  expect(events).toHaveBeenCalledTimes(2)
  events.mockResolvedValue(snapshot({ unread: { notifications: true }, unreadCursor: 'b' }))
  await act(async () => { await vi.advanceTimersByTimeAsync(210) })
  expect(events).toHaveBeenCalledTimes(4)
  expect(events.mock.calls[3][2].unreadCursor).toBe('b')
})

it('backs off consecutive failures and resets the retry window after a successful response', async () => {
  vi.spyOn(Math, 'random').mockReturnValue(0)
  const status = vi.fn()
    .mockRejectedValueOnce(new Error('offline'))
    .mockRejectedValueOnce(new Error('offline'))
    .mockResolvedValue({ deploymentId: 'old' })
  const events = vi.fn().mockRejectedValue(new Error('offline'))
  render(<SiteStatusNotice api={apiFor(status, events)} />)
  await flush()
  const advance = (ms: number) => act(async () => { await vi.advanceTimersByTimeAsync(ms) })
  await advance(1499)
  expect(status).toHaveBeenCalledTimes(1)
  await advance(3000)
  expect(status).toHaveBeenCalledTimes(2)
  await advance(2)
  expect(status).toHaveBeenCalledTimes(3)
  expect(events).toHaveBeenCalledTimes(1)
  await advance(1500)
  expect(events).toHaveBeenCalledTimes(2)
})
