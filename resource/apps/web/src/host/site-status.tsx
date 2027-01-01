import { Button } from "@gooseforum/ui/components/button"
import { ConfirmDialog } from "@gooseforum/ui/components/confirm-dialog"
import { RefreshCw, TriangleAlert } from "lucide-react"
import { useEffect, useState } from 'react'
import type { GooseSiteApi, SiteEventsPayload, UnreadStatusPayload } from '@gooseforum/client'
import { announceUnreadStatus, unreadStatusEvent, announcePublicTopicMax } from '@gooseforum/runtime'
import { coordinateSiteEvents } from './site-event-coordination'

export function SiteStatusNotice({ api, initialDeployment, viewerId, admin = false }: {
  api: Pick<GooseSiteApi, "events" | "status">
  initialDeployment?: string
  viewerId?: number
  admin?: boolean
}) {
  const [available, setAvailable] = useState('')
  const [dismissed, setDismissed] = useState('')
  const [loadFailed, setLoadFailed] = useState(false)
  const [confirmRefresh, setConfirmRefresh] = useState(false)
  const [language, setLanguage] = useState(document.documentElement.lang)
  const zh = language.toLowerCase().startsWith('zh')
  useEffect(() => {
    const update = () => setLanguage(document.documentElement.lang)
    const observer = new MutationObserver(update)
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['lang'] })
    update()
    return () => observer.disconnect()
  }, [])
  useEffect(() => {
    // Development HTML has no deployment meta; its first successful response
    // supplies a baseline. Production always compares with the original HTML.
    let baseline = initialDeployment
    let stopped = false
    let unreadGeneration = 0
    let lastUnreadActionAt = 0
    let applyingPollUnread = false
    let suspended = false
    const now = () => performance.timeOrigin + performance.now()
    let initialized = false
    let unreadCursor: string | undefined
    let siteCursor: string | undefined
    let reportCursor: string | undefined
    let catchUp = false
    let notifications: boolean | undefined
    let publicMaxTopicId: number | undefined
    let moderationReports: boolean | undefined
    const invalidateUnread = (event: Event) => {
      const detail = (event as CustomEvent<{ notifications?: boolean; moderationReports?: boolean }>).detail
      if (typeof detail?.notifications === 'boolean') notifications = detail.notifications
      if (typeof detail?.moderationReports === 'boolean') moderationReports = detail.moderationReports
      unreadGeneration++
      if (!applyingPollUnread) lastUnreadActionAt = now()
    }
    let retryWindow = 3_000
    let nextSnapshot = 0
    let lastFastSnapshot: string | undefined
    let timer: number | undefined
    let request: AbortController | undefined
    function applyEvents(events: SiteEventsPayload, acceptUnread: boolean) {
      let receivedUpdate = false
      const unread: Partial<UnreadStatusPayload> = {}
      for (const event of events) {
        switch (event.type) {
          case 'unread.changed':
          case 'status.snapshot': {
            if (event.type === 'status.snapshot') {
              if (acceptUnread && event.data.unread) reportCursor = event.data.reportCursor
              const { deploymentId, publicMaxTopicId: maximum } = event.data
              if (deploymentId) {
                baseline ??= deploymentId
                if (deploymentId !== baseline) setAvailable(deploymentId)
              }
              if (typeof maximum === 'number') {
                publicMaxTopicId = maximum
                siteCursor = event.data.siteCursor ?? siteCursor
              }
            }
            if (acceptUnread && event.data.unread && event.data.unreadCursor) {
              if (event.data.unreadChanges?.length && unreadCursor !== event.data.unreadCursor) {
                window.dispatchEvent(new CustomEvent('goose:unread-changes', { detail: event.data.unreadChanges }))
              }
              unreadCursor = event.data.unreadCursor
            }
            Object.assign(unread, event.data.unread)
            receivedUpdate ||= Boolean(event.data.unread)
            break
          }
          case 'topics.publicMaxChanged':
            publicMaxTopicId = event.data.publicMaxTopicId
            siteCursor = event.data.siteCursor ?? siteCursor
            break
          case 'moderation.changed':
            if (acceptUnread) reportCursor = event.data.reportCursor
            unread.moderationReports = event.data.moderationReports
            receivedUpdate = true
            break
          case 'notifications.changed':
            Object.assign(unread, event.data)
            receivedUpdate = true
            break
        }
      }
      if (publicMaxTopicId !== undefined) announcePublicTopicMax(publicMaxTopicId)
      if (acceptUnread && Object.keys(unread).length) {
        applyingPollUnread = true
        announceUnreadStatus(unread)
        applyingPollUnread = false
      }
      return receivedUpdate
    }

    const sharing = coordinateSiteEvents(viewerId, () => {
      nextSnapshot = 0
      void check()
    }, ({ startedAt, events, fromCursor }) => {
      if (suspended) return
      // A shared response only covers the leader's interval, not necessarily ours.
      if (startedAt <= lastUnreadActionAt || (fromCursor && fromCursor !== unreadCursor)) {
        catchUp = true
        void check()
        return
      }
      applyEvents(events, true)
    })
    const canPoll = () => sharing?.canPoll() ?? true
    const isHidden = () => suspended || document.visibilityState === 'hidden'
    const check = async () => {
      if (stopped || request || isHidden() || (initialized && !catchUp && !canPoll())) return
      window.clearTimeout(timer)
      const initializing = !initialized
      const recovering = catchUp
      catchUp = false
      const fromCursor = unreadCursor
      let delay = 3_000
      const generation = unreadGeneration
      const startedAt = now()
      const controller = new AbortController()
      request = controller
      const timeout = window.setTimeout(() => controller.abort(), initializing ? 10_000 : 35_000)
      try {
        const calibrate = recovering || Date.now() >= nextSnapshot
        const events = initializing
          ? [{ channel: 'site' as const, type: 'status.snapshot' as const, data: await api.status(controller.signal) }]
          : await api.events(calibrate || unreadCursor ? undefined : notifications, controller.signal, calibrate && !sharing && !unreadCursor ? undefined : {
              ...(unreadCursor ? { unreadCursor } : undefined),
              ...(calibrate ? undefined : siteCursor ? { siteCursor } : { publicMaxTopicId }),
              ...(calibrate ? undefined : reportCursor ? { reportCursor } : { moderationReports }),
              ...(sharing ? { viewerId } : undefined),
            })
        if (stopped || controller.signal.aborted) return
        initialized = true
        retryWindow = 3_000
        if (events.some(event => event.type === 'status.snapshot')) nextSnapshot = Date.now() + 60_000
        const acceptUnread = generation === unreadGeneration
        if (recovering && !acceptUnread) catchUp = true
        const receivedUpdate = applyEvents(events, acceptUnread)
        if (!initializing && !recovering && events.length) sharing?.publish({ startedAt, events, fromCursor })
        delay = initializing ? 0 : (receivedUpdate || publicMaxTopicId !== undefined) ? 100 : 30_000
        // Some servers answer a long poll immediately with the same snapshot.
        // Avoid a tight retry loop without delaying changes or cursor recovery.
        const snapshot = delay === 100 && !recovering && !catchUp && now() - startedAt < 500 &&
          events.length === 1 && events[0].type === 'status.snapshot'
          ? JSON.stringify(events[0].data) : undefined
        if (snapshot && snapshot === lastFastSnapshot) delay = 1_000
        lastFastSnapshot = snapshot
      } catch {
        catchUp ||= recovering
        if (!stopped && !isHidden()) {
          delay = retryWindow * (0.5 + Math.random() * 0.5)
          retryWindow = Math.min(retryWindow * 2, 30_000)
        }
      } finally {
        window.clearTimeout(timeout)
        request = undefined
        if (!stopped && !isHidden() && (!initialized || catchUp || canPoll())) {
          timer = window.setTimeout(() => void check(), delay)
        }
      }
    }
    const visible = () => {
      if (isHidden()) {
        window.clearTimeout(timer)
        request?.abort()
        sharing?.pause()
      } else {
        sharing?.resume()
        void check()
      }
    }
    const pageHide = () => {
      suspended = true
      visible()
    }
    const pageShow = () => {
      suspended = false
      visible()
    }
    const preloadFailed = () => setLoadFailed(true)
    window.addEventListener(unreadStatusEvent, invalidateUnread)
    document.addEventListener('visibilitychange', visible)
    window.addEventListener('pagehide', pageHide)
    window.addEventListener('pageshow', pageShow)
    window.addEventListener('online', visible)
    window.addEventListener('vite:preloadError', preloadFailed)
    // Skip the initial fetch if this effect is cleaned up in the same turn.
    void Promise.resolve().then(() => { if (!stopped) visible() })
    return () => {
      stopped = true
      request?.abort()
      sharing?.close()
      window.clearTimeout(timer)
      window.removeEventListener(unreadStatusEvent, invalidateUnread)
      document.removeEventListener('visibilitychange', visible)
      window.removeEventListener('pagehide', pageHide)
      window.removeEventListener('pageshow', pageShow)
      window.removeEventListener('online', visible)
      window.removeEventListener('vite:preloadError', preloadFailed)
    }
  }, [api, initialDeployment, viewerId])
  if (!loadFailed && (!available || available === dismissed)) return null
  const failed = loadFailed
  const Icon = failed ? TriangleAlert : RefreshCw
  const title = zh ? (failed ? '页面需要刷新' : '网站已更新') : (failed ? 'Refresh needed' : 'Update available')
  const later = zh ? '稍后' : 'Later'
  const refresh = zh ? '刷新页面' : 'Refresh page'
  return <>
    <aside data-slot="site-notice" role="status" aria-live="polite"
      className="fixed bottom-[max(1rem,env(safe-area-inset-bottom))] left-1/2 z-40 w-[calc(100%-2rem)] max-w-[25rem] -translate-x-1/2 p-4 sm:p-5">
      <div className="flex items-start gap-2.5">
        <Icon aria-hidden="true" className={failed ? "mt-0.5 size-5 shrink-0 text-warning-ink" : "mt-0.5 size-5 shrink-0 text-primary"} />
        <div className="min-w-0 flex-1">
          <p className="text-base font-semibold">{title}</p>
          <p className="mt-1 text-sm leading-relaxed text-muted-foreground">{zh
            ? (failed ? '页面资源加载失败，请保存未完成的内容后刷新重试。' : '请先保存未完成的内容，再刷新页面使用最新版本。')
            : (failed ? 'Page resources failed to load. Save your work, then refresh to retry.' : 'The site has been updated. Save your work, then refresh.')}</p>
        </div>
      </div>
      <div className="mt-4 flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" className="text-muted-foreground" onClick={() => {
          setDismissed(available)
          setLoadFailed(false)
        }}>{later}</Button>
        <Button type="button" onClick={() => admin ? setConfirmRefresh(true) : window.location.reload()}>{refresh}</Button>
      </div>
    </aside>
    {admin && confirmRefresh && <ConfirmDialog open title={title} cancel={later} confirm={refresh}
      description={zh ? '刷新会丢失未保存的修改，请确认已保存。现在刷新？' : 'Refreshing discards unsaved changes. Have you saved your work?'}
      onClose={() => setConfirmRefresh(false)}
      onConfirm={() => { setConfirmRefresh(false); window.location.reload() }} />}
  </>
}
