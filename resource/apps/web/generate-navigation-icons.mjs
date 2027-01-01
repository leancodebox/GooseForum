import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { createRequire } from 'node:module'
import { dirname, join } from 'node:path'
import iconImports from 'lucide-react/dynamicIconImports'

const require = createRequire(import.meta.url)
const root = dirname(require.resolve('lucide-react/package.json'))
const license = await readFile(join(root, 'LICENSE'), 'utf8')
const entries = await Promise.all(Object.entries(iconImports).map(async ([name, load]) =>
  [name, (await load()).__iconData],
))
// One icon per line keeps library updates reviewable.
const icons = []
const picker = {}
const aliases = {}
for (const [name, data] of entries) {
  if (name !== data.name) {
    aliases[name] = data.name
    continue
  }
  // Children never reorder within a glyph, so sibling indexes are stable keys.
  const icon = {
    ...data,
    node: data.node.map(([tag, attrs, ...children], key) => [tag, { ...attrs, key }, ...children]),
  }
  icons.push(JSON.stringify(name) + ':' + JSON.stringify(icon))
  // Most nodes are plain paths. Preserve other tags and any extra attributes.
  const { name: canonical, size, node, ...metadata } = icon
  picker[canonical] = {
    ...metadata,
    size: size === 24 ? undefined : size,
    node: node.map(part => {
      const [tag, attrs, children] = part
      return tag === 'path' && !children && Object.keys(attrs).length === 2 && typeof attrs.d === 'string'
        ? attrs.d : part
    }),
  }
}
const catalog = '{"license":' + JSON.stringify(license) + ',"aliases":' + JSON.stringify(aliases)
  + ',"icons":{\n' + icons.join(',\n') + '\n}}\n'
const output = new URL('../../icons/lucide.json', import.meta.url)
if (await readFile(output, 'utf8').catch(() => '') !== catalog) await writeFile(output, catalog)

const browser = new URL('./generated/lucide.json', output)
const compact = JSON.stringify({ license, aliases, icons: picker })
await mkdir(new URL('.', browser), { recursive: true })
if (await readFile(browser, 'utf8').catch(() => '') !== compact) await writeFile(browser, compact)
