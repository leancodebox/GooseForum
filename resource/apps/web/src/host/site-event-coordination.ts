import type { SiteEventsPayload } from '@gooseforum/client'

interface SharedEvents {
  fromCursor?: string
  startedAt: number
  events: SiteEventsPayload
}

export function coordinateSiteEvents(
  viewerId: number | undefined,
  onLeader: () => void,
  receive: (message: SharedEvents) => void,
) {
  const locks = navigator.locks
  if (viewerId === undefined || !locks?.request || typeof BroadcastChannel === 'undefined') return
  const name = `goose:site-events:v1:${viewerId}`
  let channel: BroadcastChannel
  try {
    channel = new BroadcastChannel(name)
  } catch {
    return
  }

  let waiting: AbortController | undefined
  let release: (() => void) | undefined
  let failed = false
  channel.onmessage = ({ data }: MessageEvent<SharedEvents>) => {
    if (!failed && !release && typeof data?.startedAt === 'number' && Array.isArray(data.events)) receive(data)
  }

  function pause() {
    waiting?.abort()
    waiting = undefined
    release?.()
    release = undefined
  }

  return {
    canPoll: () => failed || Boolean(release),
    resume() {
      if (failed || waiting) return
      const attempt = new AbortController()
      waiting = attempt
      void locks.request(name, { signal: attempt.signal }, async () => {
        if (attempt.signal.aborted) return
        await new Promise<void>(resolve => {
          release = resolve
          onLeader()
        })
      }).catch(() => {
        if (attempt.signal.aborted) return
        failed = true
        pause()
        channel.close()
        onLeader()
      })
    },
    publish(message: SharedEvents) {
      if (release) channel.postMessage(message)
    },
    pause,
    close() {
      pause()
      channel.close()
    },
  }
}
