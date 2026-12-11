export function mount(container, { settings, slotSettings }) {
  const notice = document.createElement('p')
  notice.className = 'gf-sidebar-notice'
  notice.toggleAttribute('data-compact', slotSettings.compact)
  notice.textContent = settings.message
  container.append(notice)
  return () => notice.remove()
}
