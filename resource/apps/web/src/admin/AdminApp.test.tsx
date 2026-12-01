import type { GooseAdminApi, PagePayload } from '@gooseforum/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useAdminPageReady } from './page-ready'
import { AdminApp } from './AdminApp'
import { prepareAdminPage } from './page-registry'
import { prepareAdminListData } from './list-data'

vi.mock('./list-data', () => ({ prepareAdminListData: vi.fn() }))

const sponsorLoadError = vi.fn<() => string | undefined>()

vi.mock('./page-registry', () => ({
  prepareAdminPage: vi.fn(),
    DashboardPage: () => { useAdminPageReady(false); return <p>DashboardPage</p> },
    CategoriesManagementPage: () => <p>CategoriesManagementPage</p>,
    AccessGroupsManagementPage: () => <p>AccessGroupsManagementPage</p>,
    RolesManagementPage: () => <p>RolesManagementPage</p>,
    UsersManagementPage: () => <p>UsersManagementPage</p>,
    PostsManagementPage: () => <p>PostsManagementPage</p>,
    LinksManagementPage: () => <p>LinksManagementPage</p>,
    SponsorsManagementPage: () => { useAdminPageReady(false, sponsorLoadError()); return <p>SponsorsManagementPage</p> },
    BadgesManagementPage: () => <p>BadgesManagementPage</p>,
    FileResourcesManagementPage: () => <p>FileResourcesManagementPage</p>,
    OptRecordsManagementPage: () => <p>OptRecordsManagementPage</p>,
    SiteInfoManagementPage: () => <p>SiteInfoManagementPage</p>,
    SiteChromeManagementPage: () => <p>SiteChromeManagementPage</p>,
    MailSettingsPage: () => <p>MailSettingsPage</p>,
    SecuritySettingsPage: () => <p>SecuritySettingsPage</p>,
    PostingSettingsPage: () => <p>PostingSettingsPage</p>,
    AnnouncementSettingsPage: () => <p>AnnouncementSettingsPage</p>,
    HttpNotifySettingsPage: () => <p>HttpNotifySettingsPage</p>,
    SensitiveWordsSettingsPage: () => <p>SensitiveWordsSettingsPage</p>,
    OAuthSettingsPage: () => <p>OAuthSettingsPage</p>,
    OIDCProviderSettingsPage: () => <p>OIDCProviderSettingsPage</p>,
}))
vi.mock('./components/app-sidebar', () => ({ AppSidebar: ({ onNavigate }: { onNavigate(path: string): void }) => <nav><button onClick={() => onNavigate('/admin/users')}>Users</button><button onClick={() => onNavigate('/admin/sponsors')}>Sponsors</button></nav> }))
vi.mock('./components/site-header', () => ({ SiteHeader: ({ themePreference, onThemeChange }: { themePreference: string; onThemeChange(value: string): void }) => <div><span data-testid="theme-preference">{themePreference}</span>{['gf-light', 'gf-dark', 'system'].map(value => <button key={value} onClick={() => onThemeChange(value)}>{value}</button>)}</div> }))
vi.mock('@gooseforum/ui/components/sonner', () => ({ Toaster: () => null }))
vi.mock('../host/browser-runtime', () => ({ detectBrowserLocale: () => 'zh', detectBrowserTheme: () => 'gf-light', applyBrowserLocale: vi.fn(), applyBrowserTheme: vi.fn() }))

const prepare = vi.mocked(prepareAdminPage)
const page = { layout: { site: { name: 'GooseForum' }, theme: { colors: {} } } } as PagePayload
function mount() { render(<AdminApp page={page} api={{} as GooseAdminApi} />) }
function deferred() { let resolve!: () => void; const promise = new Promise<void>(done => { resolve = done }); return { promise, resolve } }
beforeEach(() => { window.history.replaceState(null, '', '/admin'); prepare.mockReset(); vi.mocked(prepareAdminListData).mockReset(); vi.spyOn(window, 'scrollTo').mockImplementation(() => undefined) })
afterEach(() => { cleanup(); vi.unstubAllGlobals() })

describe('prepared admin navigation', () => {
  it('retries an initial failure without adding a duplicate history entry', async () => {
    window.history.replaceState(null, '', '/admin/sponsors')
    sponsorLoadError.mockReturnValue('Sponsors unavailable')
    mount()
    expect(await screen.findByRole('alert')).toHaveProperty('textContent', 'Sponsors unavailable')
    const length = window.history.length
    sponsorLoadError.mockReturnValue(undefined)
    fireEvent.click(screen.getByRole('button', { name: 'Sponsors' }))
    await waitFor(() => expect(screen.queryByRole('alert')).toBeNull())
    await waitFor(() => expect(screen.queryByRole('progressbar')).toBeNull())
    expect(screen.getByText('SponsorsManagementPage').closest('[hidden]')).toBeNull()
    expect(window.history.length).toBe(length)
  })
  it('keeps the current page until fresh list data is ready and shows navigation progress', async () => {
    const data = deferred()
    vi.mocked(prepareAdminListData).mockImplementation(async () => { await data.promise; return undefined })
    prepare.mockResolvedValue(undefined)
    mount()
    fireEvent.click(screen.getByText('Users'))
    await act(async () => { await Promise.resolve() })
    expect(screen.getByText('DashboardPage')).toBeTruthy()
    expect(screen.getByRole('progressbar')).toBeTruthy()
    expect(window.location.pathname).toBe('/admin')
    await act(async () => { data.resolve(); await data.promise })
    expect(screen.getByText('UsersManagementPage')).toBeTruthy()
    expect(screen.queryByRole('progressbar')).toBeNull()
  })
  it('preserves the current page when the target data request fails', async () => {
    prepare.mockResolvedValue(undefined)
    vi.mocked(prepareAdminListData).mockRejectedValueOnce(new Error('List unavailable'))
    mount()
    fireEvent.click(screen.getByText('Users'))
    expect(await screen.findByRole('alert')).toHaveProperty('textContent', 'List unavailable')
    expect(screen.getByText('DashboardPage')).toBeTruthy()
    expect(window.location.pathname).toBe('/admin')
    expect(screen.queryByRole('progressbar')).toBeNull()
  })
  it('retains the current page and URL until the target module is ready', async () => {
    const load = deferred(); prepare.mockReturnValue(load.promise); mount()
    fireEvent.click(screen.getByText('Users'))
    expect(screen.getByText('DashboardPage')).toBeTruthy()
    expect(screen.queryByText('UsersManagementPage')).toBeNull()
    expect(window.location.pathname).toBe('/admin')
    await act(async () => { load.resolve(); await load.promise })
    expect(screen.getByText('UsersManagementPage')).toBeTruthy()
    expect(window.location.pathname).toBe('/admin/users')
  })
  it('does not let an older module load override the latest menu selection', async () => {
    const users = deferred(); const sponsors = deferred(); prepare.mockImplementation(path => path === '/admin/users' ? users.promise : sponsors.promise); mount()
    fireEvent.click(screen.getByText('Users')); fireEvent.click(screen.getByText('Sponsors'))
    await act(async () => { sponsors.resolve(); await sponsors.promise })
    await act(async () => { users.resolve(); await users.promise })
    expect(screen.getByText('SponsorsManagementPage')).toBeTruthy()
    expect(screen.queryByText('UsersManagementPage')).toBeNull()
    expect(window.location.pathname).toBe('/admin/sponsors')
  })
  it('preserves the current page on failure and supports retrying the menu', async () => {
    prepare.mockRejectedValueOnce(new Error('Module unavailable')).mockResolvedValue(undefined); mount()
    fireEvent.click(screen.getByText('Users'))
    expect(await screen.findByRole('alert')).toHaveProperty('textContent', 'Module unavailable')
    expect(screen.getByText('DashboardPage')).toBeTruthy()
    fireEvent.click(screen.getByText('Users'))
    await waitFor(() => expect(screen.getByText('UsersManagementPage')).toBeTruthy())
    expect(screen.queryByRole('alert')).toBeNull()
  })
  it('also prepares browser history destinations before replacing the rendered page', async () => {
    const load = deferred(); prepare.mockReturnValue(load.promise); mount()
    window.history.replaceState(null, '', '/admin/users')
    fireEvent(window, new PopStateEvent('popstate'))
    expect(screen.getByText('DashboardPage')).toBeTruthy()
    await act(async () => { load.resolve(); await load.promise })
    expect(screen.getByText('UsersManagementPage')).toBeTruthy()
    expect(prepare).toHaveBeenCalledWith('/admin/users')
  })
  it('cancels a pending history navigation when selecting the still-rendered page', async () => {
    prepare.mockResolvedValue(undefined)
    mount()
    fireEvent.click(screen.getByText('Users'))
    await screen.findByText('UsersManagementPage')
    fireEvent.click(screen.getByText('Sponsors'))
    await screen.findByText('SponsorsManagementPage')
    const users = deferred()
    prepare.mockReturnValueOnce(users.promise)
    act(() => window.history.back())
    await screen.findByRole('progressbar')
    expect(window.location.pathname).toBe('/admin/users')
    fireEvent.click(screen.getByText('Sponsors'))
    await waitFor(() => expect(window.location.pathname).toBe('/admin/sponsors'))
    await act(async () => { users.resolve(); await users.promise })
    expect(screen.getByText('SponsorsManagementPage')).toBeTruthy()
    expect(screen.queryByRole('progressbar')).toBeNull()
    fireEvent.click(screen.getByText('Users'))
    await screen.findByText('UsersManagementPage')
    expect(window.location.pathname).toBe('/admin/users')
  })
})

describe('admin theme preference', () => {
  const listeners = new Set<() => void>()
  let dark = false
  const media = {
    get matches() { return dark },
    addEventListener: vi.fn((_event: string, listener: () => void) => listeners.add(listener)),
    removeEventListener: vi.fn((_event: string, listener: () => void) => listeners.delete(listener)),
  }
  beforeEach(() => {
    dark = false
    listeners.clear()
    media.addEventListener.mockClear()
    media.removeEventListener.mockClear()
    document.cookie = 'goose-site-theme=; path=/; max-age=0'
    localStorage.removeItem('goose-site-theme')
    vi.stubGlobal('matchMedia', () => media)
  })
  afterEach(() => {
    document.cookie = 'goose-site-theme=; path=/; max-age=0'
    localStorage.removeItem('goose-site-theme')
  })
  function systemChange(value: boolean) {
    act(() => { dark = value; listeners.forEach(listener => listener()) })
  }
  it('follows system changes without replacing the saved system preference', () => {
    mount()
    expect(screen.getByTestId('theme-preference').textContent).toBe('system')
    systemChange(true)
    expect(document.documentElement.dataset.theme).toBe('gf-dark')
    fireEvent.click(screen.getByText('system', { selector: 'button' }))
    systemChange(false)
    expect(document.documentElement.dataset.theme).toBe('gf-light')
    expect(localStorage.getItem('goose-site-theme')).toBe('system')
    expect(document.cookie).toContain('goose-site-theme=system')
  })
  it('keeps a manual choice across system changes and resumes following when selected', () => {
    mount()
    fireEvent.click(screen.getByText('gf-dark', { selector: 'button' }))
    systemChange(false)
    expect(document.documentElement.dataset.theme).toBe('gf-dark')
    expect(localStorage.getItem('goose-site-theme')).toBe('gf-dark')
    fireEvent.click(screen.getByText('system', { selector: 'button' }))
    expect(document.documentElement.dataset.theme).toBe('gf-light')
    systemChange(true)
    expect(document.documentElement.dataset.theme).toBe('gf-dark')
    cleanup()
    expect(listeners.size).toBe(0)
  })
  it('restores an explicit theme saved by the site', () => {
    document.cookie = 'goose-site-theme=gf-dark; path=/'
    localStorage.setItem('goose-site-theme', 'gf-dark')
    mount()
    expect(screen.getByTestId('theme-preference').textContent).toBe('gf-dark')
    expect(media.addEventListener).not.toHaveBeenCalled()
  })
})
