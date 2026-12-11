import { execFileSync } from 'node:child_process'
import { glob, readFile, rename, rm, utimes, writeFile } from 'node:fs/promises'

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
}
await writeFile(new URL('theme.json', dir), JSON.stringify(theme, null, 2) + '\n')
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
