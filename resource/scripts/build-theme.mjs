import { execFileSync } from 'node:child_process'
import { glob, mkdir, readFile, rename, rm, utimes, writeFile } from 'node:fs/promises'

const dir = new URL('../dist/theme/', import.meta.url)
const manifest = JSON.parse(await readFile(new URL('.vite/manifest.json', dir), 'utf8'))
const pkg = JSON.parse(await readFile(new URL('../packages/theme-default/package.json', import.meta.url), 'utf8'))
const entry = manifest['index.html']
const stylesheet = manifest['src/site/entry.tsx']?.assets?.find(path => path.endsWith('.css'))
if (!entry?.isEntry || !stylesheet || manifest['src/admin/entry.tsx']) {
  throw new Error('Expected a standalone site entry and stylesheet')
}
const theme = {
  format: 1,
  id: 'official-site',
  name: 'GooseForum',
  version: pkg.version,
  pageMajor: 1,
  entry: entry.file,
  styles: [stylesheet, ...(entry.css ?? [])],
  useSiteColors: true,
  fields: [{ key: 'footerNote', type: 'text', label: '侧栏页脚附言', maxLength: 100 }],
  slots: [{ id: 'sidebar', standard: true, name: '侧栏', contract: 1, fields: [
    { key: 'compact', type: 'switch', label: '紧凑布局', default: false },
  ] }],
}
await writeFile(new URL('theme.json', dir), JSON.stringify(theme, null, 2) + '\n')
for (const file of ['about.json', 'cover.png', 'desktop.png', 'mobile.png']) {
  await writeFile(new URL('assets/' + file, dir), await readFile(new URL('../examples/official-site/' + file, import.meta.url)))
}
const archive = new URL('../official-site.zip', dir)
const temporary = new URL('../official-site.tmp.zip', dir)
await rm(temporary, { force: true })
// Keep timestamps and entry order stable because the ZIP digest identifies a release.
const files = ['theme.json', ...await Array.fromAsync(glob('assets/**/*', { cwd: dir }))]
files.sort()
const timestamp = new Date('2000-01-01T00:00:00Z')
for (const file of files) await utimes(new URL(file, dir), timestamp, timestamp)
execFileSync('zip', ['-q', '-X', '../official-site.tmp.zip', ...files], {
  cwd: dir,
  env: { ...process.env, TZ: 'UTC' },
})
await rename(temporary, archive)
console.log(archive.pathname)

const plugin = new URL('../notice/', dir)
await mkdir(new URL('assets/', plugin), { recursive: true })
const pluginFiles = ['plugin.json', 'assets/about.json', 'assets/notice.js', 'assets/notice.css']
for (const file of pluginFiles) {
  const target = new URL(file, plugin)
  await writeFile(target, await readFile(new URL('../examples/notice/' + file, import.meta.url)))
  await utimes(target, timestamp, timestamp)
}
await rm(new URL('../notice.zip', plugin), { force: true })
execFileSync('zip', ['-q', '-X', '../notice.zip', ...pluginFiles], { cwd: plugin, env: { ...process.env, TZ: 'UTC' } })
console.log(new URL('../notice.zip', plugin).pathname)
