// Site plugins live outside the theme root and survive client-side navigation.
const bundle = JSON.parse(document.getElementById('goose-site-bundle').textContent)
const plugins = bundle.slots?.['@global']?.plugins ?? []

async function mount(plugin) {
  const controller = new AbortController()
  const { signal } = controller
  const host = document.createElement('div')
  host.dataset.goosePlugin = plugin.id
  document.body.append(host)
  const styles = []
  let dispose

  function clear() {
    if (signal.aborted) return
    controller.abort()
    host.remove()
    styles.forEach(link => link.remove())
    try { dispose?.() } catch (error) { console.warn('Plugin cleanup failed', plugin.id, error) }
  }
  window.addEventListener('pagehide', clear, { signal })
  try {
    await Promise.all(plugin.styles.map(href => new Promise((resolve, reject) => {
      const link = document.createElement('link')
      link.rel = 'stylesheet'
      link.href = href
      link.onload = resolve
      link.onerror = reject
      styles.push(link)
      document.head.append(link)
    })))
    if (signal.aborted) return
    const module = await import(plugin.entry)
    if (signal.aborted) return
    const cleanup = await module.mount(host, { settings: plugin.settings, signal })
    if (typeof cleanup === 'function') {
      if (signal.aborted) cleanup()
      else dispose = cleanup
    }
  } catch (error) {
    clear()
    console.warn('Global plugin failed', plugin.id, error)
  }
}

plugins.forEach(mount)
window.addEventListener('pageshow', event => {
  if (event.persisted) plugins.forEach(mount)
})
