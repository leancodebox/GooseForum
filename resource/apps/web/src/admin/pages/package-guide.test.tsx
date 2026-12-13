import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it } from 'vitest'
import { PackageGuide } from './package-guide'

afterEach(cleanup)

const headings = {
  zh: ['从一个最小主题开始', '为一个插件点开发'],
  en: ['Start with a minimal theme', 'Build for a slot'],
  ja: ['最小のテーマを作る', '設置場所に合わせて開発する'],
  ko: ['최소 테마 만들기', '슬롯에 맞는 플러그인 만들기'],
  it: ['Crea un tema minimo', 'Crea un plugin per uno slot'],
  fr: ['Créer un thème minimal', 'Créer une extension'],
  ru: ['Минимальная тема', 'Плагин для слота'],
}

for (const kind of ['theme', 'plugin'] as const) {
  it('loads localized ' + kind + ' examples in place', async () => {
    const user = userEvent.setup()
    const target = kind === 'plugin' ? { theme: 'demo', slot: { id: 'aside', contract: 3, name: 'Aside' } } : undefined
    const { rerender } = render(<PackageGuide kind={kind} locale="zh" target={target} />)
    expect(screen.queryByRole('article')).toBeNull()
    await user.click(screen.getByRole('button'))
    for (const locale of Object.keys(headings) as (keyof typeof headings)[]) {
      rerender(<PackageGuide kind={kind} locale={locale} target={target} />)
      await screen.findByRole('heading', { name: headings[locale][target ? 1 : 0] })
      const article = screen.getByRole('article')
      const json = JSON.parse(article.querySelector('code.language-json')!.textContent!)
      expect(json).toMatchObject(target ? { theme: 'demo', slot: 'aside', contract: 3 } : { pageMajor: 1 })
      expect(article.querySelector('code.language-js')?.textContent).toContain(target ? 'export function mount' : 'goose-payload')
    }
    await user.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).toBeNull()
  })
}
