import { useEffect, useState } from 'react'
import { BookOpen, X } from 'lucide-react'
import type { PluginSlot } from '@gooseforum/client'
import type { AuthLocale } from '@gooseforum/runtime/i18n/auth'
import { Button } from '@gooseforum/ui/components/button'
import { Sheet, SheetClose, SheetContent, SheetDescription, SheetHeader, SheetTitle, SheetTrigger } from '@gooseforum/ui/components/sheet'
import { Spinner } from '@gooseforum/ui/components/spinner'
import { createAdminText } from '../i18n'
import { AuthorLink, repo } from './package-about'

const guides = import.meta.glob<string>('../docs/package-*.md', { query: '?raw', import: 'default' })
type Props = {
  locale: AuthLocale
  kind: 'theme' | 'plugin'
  target?: { theme: string; slot: PluginSlot }
  docs?: string
}

function GuideBody({ locale, kind, target }: Props) {
  const t = createAdminText(locale)
  const [html, setHtml] = useState<string>()
  const [attempt, retry] = useState(0)
  const theme = target?.theme ?? 'official-site'
  const slot = target?.slot.id ?? 'sidebar'
  const contract = target?.slot.contract ?? 1
  useEffect(() => {
    let disposed = false
    const prefix = '../docs/package-' + kind + '.'
    const load = guides[prefix + locale + '.md'] ?? guides[prefix + 'en.md']
    Promise.all([load(), import('@gooseforum/markdown'), import('../docs/package-examples')])
      .then(([source, { renderMarkdown }, { example }]) => {
        if (!disposed) setHtml(renderMarkdown(example(source, kind, { theme, slot, contract })))
      }).catch(() => { if (!disposed) setHtml('') })
    return () => { disposed = true }
  }, [locale, kind, theme, slot, contract, attempt])
  if (html === undefined) return <Spinner className="mx-auto my-8" />
  if (!html) return <div role="alert" className="flex items-center gap-3">{t('loadFailed')}
    <Button size="sm" variant="outline" onClick={() => { setHtml(undefined); retry(n => n + 1) }}>{t('themeTryAgain')}</Button>
  </div>
  return <article lang={locale} className="typeset min-w-0 wrap-anywhere [&_pre]:overflow-x-auto [&_pre]:text-xs" dangerouslySetInnerHTML={{ __html: html }} />
}

export function PackageGuide({ locale, kind, target, docs }: Props) {
  const t = createAdminText(locale)
  const plugin = kind === 'plugin'
  return <Sheet>
    <SheetTrigger asChild>
      <Button size="sm" variant="ghost" className="text-muted-foreground"><BookOpen />{t('aboutDevelop')}</Button>
    </SheetTrigger>
    <SheetContent showCloseButton={false} className="gap-0 data-[side=right]:w-full data-[side=right]:sm:max-w-2xl">
      <SheetHeader className="gap-1 border-b pr-12 sm:pl-6">
        <SheetTitle className="flex items-center gap-2"><BookOpen className="size-4" />{t('aboutDevelop')}</SheetTitle>
        <SheetDescription className="line-clamp-2 wrap-anywhere" title={target?.slot.name}>
          {t(plugin ? 'plugins' : 'siteThemes')}
          {target && ' · ' + target.theme + ' / ' + target.slot.id + ' · v' + target.slot.contract + ' · ' + target.slot.name}
        </SheetDescription>
        <SheetClose asChild>
          <Button variant="ghost" size="icon-sm" className="absolute top-3 right-3" aria-label={t('close')}><X /></Button>
        </SheetClose>
      </SheetHeader>
      <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-4 sm:p-6">
        <GuideBody key={locale} locale={locale} kind={kind} target={target} />
      </div>
      <footer className="flex flex-wrap gap-x-5 gap-y-2 border-t p-4 sm:px-6">
        <AuthorLink href={repo + '/tree/dev/resource/' + (plugin ? 'examples/notice' : 'packages/theme-default')} label={t('aboutSource')} />
        <AuthorLink href={docs} label={t('aboutDocs')} />
      </footer>
    </SheetContent>
  </Sheet>
}
