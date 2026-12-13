import assert from 'node:assert/strict'
import test from 'node:test'
import { scanColors } from './audit-colors.mjs'

test('flags fixed utility colors and inconsistent outlines, including variants', () => {
  const issues = scanColors('page.tsx', 'border ring-border bg-success/10\nring-foreground/10 dark:text-emerald-400 after:border-border/80')
  assert.deepEqual(issues.map(i => i.value).sort(), ['border-border/80', 'ring-foreground/10', 'text-emerald-400'])
  assert.ok(issues.every(i => i.severity === 'error' && i.line === 2))
})

test('permits only the known outline defaults in upstream components', () => {
  const card = 'packages/ui/src/components/card.tsx'
  assert.deepEqual(scanColors(card, 'ring-foreground/10'), [])
  assert.deepEqual(scanColors(card.replaceAll('/', '\\'), 'ring-foreground/10'), [])
  assert.equal(scanColors(card, 'ring-foreground/20')[0].severity, 'error')
  assert.equal(scanColors('apps/web/src/card.tsx', 'ring-foreground/10')[0].severity, 'error')
})

test('reports rather than blocks custom palettes, overlays and inline literals', () => {
  const issues = scanColors('components/forum-badge.tsx', 'bg-blue-500 bg-black/40 #abcdef rgb(0 0 0 / 50%)')
  assert.equal(issues.length, 4)
  assert.ok(issues.every(i => i.severity === 'review'))
})
