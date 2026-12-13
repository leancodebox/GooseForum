import { readdirSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

const roots = ['apps/web/src', 'packages/ui/src', 'packages/theme-default/src', 'packages/runtime/src']
const palette = /\b(?:text|bg|border|ring|divide|fill|stroke|outline|from|via|to)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d+\b/g
const outline = /\b(?:ring-foreground(?:\/\d+)?|border-border\/\d+)\b/g
const literal = /#(?:[\da-f]{8}|[\da-f]{6}|[\da-f]{4}|[\da-f]{3})\b|\b(?:rgba?|hsla?|oklch|oklab)\([^)]*\)|\b(?:bg|text|border|ring)-(?:black|white)\b/gi

// These upstream defaults are overridden by packages/ui/src/styles/gf-components.css.
const upstreamOutlines = new Map([
  ...['card', 'dialog', 'dropdown-menu', 'popover', 'select'].map(name => [name, 'ring-foreground/10']),
  ['avatar', 'border-border/80'],
  ['chart', 'border-border/50'],
  ['color-picker', 'border-border/80'],
].map(([name, value]) => ['packages/ui/src/components/' + name + '.tsx', value]))

export function scanColors(file, source) {
  file = file.replaceAll('\\', '/')
  const findings = []
  for (const [i, line] of source.split('\n').entries()) {
    const report = (pattern, severity) => {
      for (const [value] of line.matchAll(pattern)) findings.push({ file, line: i + 1, value, severity })
    }
    for (const [value] of line.matchAll(outline)) {
      if (value !== upstreamOutlines.get(file)) findings.push({ file, line: i + 1, value, severity: 'error' })
    }
    // The badge palette is user-selectable content, not application chrome.
    report(palette, file.endsWith('/forum-badge.tsx') ? 'review' : 'error')
    // Keep brand marks, image overlays and user-provided color defaults visible in the audit.
    if (!file.endsWith('/theme-presets.ts') && !file.endsWith('/tokens.css')) report(literal, 'review')
  }
  return findings
}

if (import.meta.url === pathToFileURL(process.argv[1]).href) {
  const findings = []
  let files = 0
  for (const root of roots) {
    const dir = resolve(import.meta.dirname, '..', root)
    for (const name of readdirSync(dir, { recursive: true }).sort()) {
      if (!/\.(?:tsx?|css)$/.test(name) || /\.(?:test|spec)\./.test(name)) continue
      files++
      findings.push(...scanColors(root + '/' + name, readFileSync(resolve(dir, name), 'utf8')))
    }
  }
  const errors = findings.filter(item => item.severity === 'error')
  for (const item of process.argv.includes('--check') ? errors : findings) {
    console.log(item.file + ':' + item.line, item.severity, item.value)
  }
  console.log(files, 'files,', errors.length, 'errors,', findings.length - errors.length, 'review candidates')
  if (errors.length) process.exitCode = 1
}
