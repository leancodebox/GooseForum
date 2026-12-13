// Keep executable snippets identical across translations.
const themeEntry = `const read = id => JSON.parse(
  document.getElementById(id).textContent
)
const page = read('goose-payload')
const bundle = read('goose-site-bundle')
const root = document.getElementById('goose-app')
root.textContent = bundle.settings?.title || page.meta.title
document.getElementById('goose-splash')?.remove()`

const pluginEntry = `export function mount(container, { settings, signal }) {
  const node = document.createElement('p')
  node.textContent = settings.message
  container.append(node)
  return () => node.remove()
}`

export function example(source: string, kind: 'theme' | 'plugin', target: { theme: string; slot: string; contract: number }) {
  const theme = kind === 'theme'
  const manifest = {
    format: 1,
    id: theme ? 'plain' : 'my-notice',
    name: theme ? 'Plain' : 'Notice',
    version: '1.0.0',
    entry: 'assets/main.js',
    ...theme ? {
      pageMajor: 1,
      fields: [{ key: 'title', type: 'text', label: 'Title' }],
    } : {
      ...target,
      fields: [{ key: 'message', type: 'text', label: 'Message', required: true }],
    },
  }
  return source.replace('{{manifest}}', () => JSON.stringify(manifest, null, 2))
    .replace('{{entry}}', () => theme ? themeEntry : pluginEntry)
}
