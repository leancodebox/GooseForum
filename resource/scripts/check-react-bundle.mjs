#!/usr/bin/env node
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { brotliCompressSync, gzipSync } from 'node:zlib'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const resourceRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const outputRoot = join(resourceRoot, 'static/dist/react')
const manifestPath = join(outputRoot, '.vite/manifest.json')
const manifest = JSON.parse(readFileSync(manifestPath, 'utf8'))
// These budgets cover static imports. Browser measurements also include
// requests triggered by rendering, such as the dashboard chart.
const scenarios = {
  'site shell': {
    roots: ['index.html', 'src/site/entry.tsx'],
    budget: 222 * 1024,
  },
  'home route (zh)': {
    roots: [
      'index.html', 'src/site/entry.tsx',
      '../../packages/theme-default/src/site/pages/home-page.tsx',
      '../../packages/i18n/generated/zh/site.auth.json',
      '../../packages/i18n/generated/zh/shared.shell.json',
      '../../packages/i18n/generated/zh/site.home.json',
      '../../packages/i18n/generated/zh/site.userCard.json',
      '../../packages/i18n/generated/zh/site.contentCommon.json',
      '../../packages/i18n/generated/zh/shared.serverMessages.json',
    ],
    budget: 247 * 1024,
  },
  'admin shell': {
    roots: ['index.html', 'src/admin/entry.tsx'],
    budget: 195 * 1024,
  },
  'dashboard route (zh, chart deferred)': {
    roots: [
      'index.html', 'src/admin/entry.tsx',
      'src/admin/pages/dashboard-page.tsx',
      '../../packages/i18n/generated/zh/admin.shell.json',
      '../../packages/i18n/generated/zh/shared.shell.json',
      '../../packages/i18n/generated/zh/admin.dashboard.json',
    ],
    budget: 200 * 1024,
  },
}
const maxChunkBudget = 150 * 1024
// Mermaid 12 ships ELK as one optional layout engine (~450 KiB gzip).
// Keep its allowance separate from the application and other lazy chunks.
const elkChunkBudget = 500 * 1024
const elkFiles = new Set(Object.values(manifest)
  .filter(chunk => chunk.isDynamicEntry && /\/mermaid\/dist\/chunks\/mermaid\.core\/elk-[^/]+\.mjs$/.test(chunk.src || ''))
  .map(chunk => chunk.file))

let failed = false
for (const [name, { roots, budget }] of Object.entries(scenarios)) {
  const files = collectInitialFiles(roots)
  const rawBytes = files.reduce((total, file) => total + statSync(join(outputRoot, file)).size, 0)
  const gzipBytes = files.reduce(
    (total, file) => total + gzipSync(readFileSync(join(outputRoot, file))).byteLength,
    0,
  )
  const loadsElk = files.some(file => elkFiles.has(file))
  const status = gzipBytes <= budget && !loadsElk ? 'PASS' : 'FAIL'
  console.log(`${status} ${name}: ${format(gzipBytes)} gzip / ${format(budget)} budget (${format(rawBytes)} raw)`)
  if (gzipBytes > budget || loadsElk) failed = true
}

const chunks = [...new Set(Object.values(manifest).map(chunk => chunk.file))]
  .filter(file => file.endsWith('.js'))
  .map(file => ({ file, gzipBytes: gzipSync(readFileSync(join(outputRoot, file))).byteLength }))
  .sort((left, right) => right.gzipBytes - left.gzipBytes)
for (const chunk of chunks.filter(chunk => elkFiles.has(chunk.file))) {
  const status = chunk.gzipBytes <= elkChunkBudget ? 'PASS' : 'FAIL'
  console.log(`${status} optional Mermaid ELK: ${format(chunk.gzipBytes)} gzip / ${format(elkChunkBudget)} budget`)
  if (chunk.gzipBytes > elkChunkBudget) failed = true
}
const largestChunk = chunks.find(chunk => !elkFiles.has(chunk.file))
if (largestChunk) {
  const status = largestChunk.gzipBytes <= maxChunkBudget ? 'PASS' : 'FAIL'
  console.log(`${status} largest lazy chunk: ${largestChunk.file} is ${format(largestChunk.gzipBytes)} gzip / ${format(maxChunkBudget)} budget`)
  if (largestChunk.gzipBytes > maxChunkBudget) failed = true
}

const developmentMarker = 'GOOSE_DEV_ORIGIN'
const leakedDevelopmentHint = chunks.find(({ file }) =>
  readFileSync(join(outputRoot, file), 'utf8').includes(developmentMarker),
)
if (leakedDevelopmentHint) {
  console.log(`FAIL production bundle contains ${developmentMarker}: ${leakedDevelopmentHint.file}`)
  failed = true
} else {
  console.log(`PASS production bundle excludes ${developmentMarker}`)
}

if (failed) process.exitCode = 1

// Brotli at its default quality (11) is expensive. Keep the full inventory
// opt-in so the normal CI budget check stays fast.
if (process.argv.includes('--sizes')) {
  const totals = {}
  for (const file of readdirSync(outputRoot, { recursive: true })) {
    const path = join(outputRoot, file)
    if (!statSync(path).isFile()) continue
    const bytes = readFileSync(path)
    const gzip = gzipSync(bytes, { level: 9 }).length
    const brotli = brotliCompressSync(bytes).length
    const kind = file.endsWith('.js') ? 'JS' : file.endsWith('.css') ? 'CSS'
      : file === 'index.html' || path === manifestPath ? 'HTML + manifest' : 'Assets'
    for (const key of [kind, 'Total']) {
      const row = totals[key] ??= { files: 0, raw: 0, gzip: 0, brotli: 0 }
      row.files++
      row.raw += bytes.length
      row.gzip += gzip
      row.brotli += brotli
    }
  }
  console.table(totals)
}

function collectInitialFiles(roots) {
  const files = new Set()
  const visited = new Set()
  for (const root of roots) visit(root)
  return [...files]

  function visit(key) {
    if (visited.has(key)) return
    visited.add(key)
    const chunk = manifest[key]
    if (!chunk) throw new Error(`Missing ${key} in ${manifestPath}`)
    files.add(chunk.file)
    for (const file of [...chunk.css || [], ...chunk.assets || []]) {
      if (file.endsWith('.css')) files.add(file)
    }
    for (const imported of chunk.imports || []) visit(imported)
  }
}

function format(bytes) {
  return `${(bytes / 1024).toFixed(1)} KiB`
}
