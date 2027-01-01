import { GooseClientError, GooseProtocolError } from '../http/error.js'
import { appendQuery, type GooseHttpClient } from '../http/client.js'
import type { GooseSiteApi } from './types.js'
import { siteApiRoutes } from './routes.js'

// Both layouts subscribe to site events and support signing out.
export function createSessionApi(http: GooseHttpClient): Pick<GooseSiteApi, 'events' | 'status'> & {
  auth: Pick<GooseSiteApi['auth'], 'logout'>
} {
  return {
    async events(notifications, signal, known) {
      const url = appendQuery(siteApiRoutes.siteEvents[1], { notifications, ...known })
      const response = await http.fetch(url, { signal, cache: 'no-store', headers: { Accept: 'application/json' } })
      if (!response.ok) throw new GooseClientError(`Site events returned HTTP ${response.status}`, { status: response.status })
      // Older nodes may ignore viewerId during a rolling release.
      if (known?.viewerId !== undefined && response.headers.get('X-Goose-Event-Viewer') !== String(known.viewerId)) {
        throw new GooseProtocolError('Site events did not confirm the requested viewer', { status: response.status })
      }
      const payload = await response.json()
      if (!Array.isArray(payload)) {
        throw new GooseProtocolError('Expected an array of site events', { status: response.status })
      }
      return payload
    },
    status: (signal) => http.request(siteApiRoutes.siteStatus[1], { signal, cache: 'no-store' }),
    auth: { logout: () => http.request(siteApiRoutes.authLogout[1], { method: 'POST' }) },
  }
}
