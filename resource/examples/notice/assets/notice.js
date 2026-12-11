export function mount(container, { settings }) {
  const notice = document.createElement('p')
  notice.textContent = settings.message
  container.append(notice)
  return () => notice.remove()
}
