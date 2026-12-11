import { useEffect, useRef, useState } from 'react'

interface SidebarSlot {
  contract: number
  settings: { compact?: boolean }
  plugins: Array<{ id: string; entry: string; styles: string[]; settings: Record<string, unknown> }>
}

function readSidebar(): SidebarSlot | undefined {
  const data = typeof document !== 'undefined' && document.getElementById('goose-site-bundle')?.textContent
  if (!data) return
  const slot = JSON.parse(data).slots?.sidebar
  if (slot?.contract === 1 && slot.plugins?.length) return slot
}

export function SidebarPlugin() {
  const [slot] = useState(readSidebar)
  const host = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!slot || !host.current) return
    const plugin = slot.plugins[0]
    const container = document.createElement('div')
    host.current.append(container)
    const links: HTMLLinkElement[] = []
    const controller = new AbortController()
    let dispose: (() => void) | undefined

    function clear() {
      controller.abort()
      container.remove()
      links.forEach(link => link.remove())
      try { dispose?.() } catch (error) { console.warn('Sidebar plugin cleanup failed', plugin.id, error) }
    }

    async function start() {
      try {
        await Promise.all(plugin.styles.map(href => new Promise<void>((resolve, reject) => {
          const link = document.createElement('link')
          link.rel = 'stylesheet'
          link.href = href
          link.onload = () => resolve()
          link.onerror = reject
          links.push(link)
          document.head.append(link)
        })))
        if (controller.signal.aborted) return
        const module = await import(/* @vite-ignore */ plugin.entry)
        if (controller.signal.aborted) return
        const cleanup = await module.mount(container, {
          settings: plugin.settings, slotSettings: slot!.settings, signal: controller.signal,
        })
        if (typeof cleanup === 'function') {
          if (controller.signal.aborted) cleanup()
          else dispose = cleanup
        }
      } catch (error) {
        if (!controller.signal.aborted) {
          clear()
          console.warn('Sidebar plugin failed', plugin.id, error)
        }
      }
    }
    void start()
    return clear
  }, [slot])
  if (!slot) return null
  return <div ref={host} className="min-w-0 wrap-anywhere empty:hidden" />
}
