import { useState } from 'react'
import { ArrowUpRight, BookOpen, CodeXml, History, ImageIcon, type LucideIcon } from 'lucide-react'
import type { PackageAbout } from '@gooseforum/client'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@gooseforum/ui/components/dialog'
import type { createAdminText } from '../i18n'

type Text = ReturnType<typeof createAdminText>
export const repo = 'https://github.com/leancodebox/GooseForum'
export const builtinAbout: PackageAbout = { author: 'Lean Code Box', links: { source: repo, releases: repo + '/releases' } }

export function AuthorLink({ href, label, icon: Icon = ArrowUpRight }: { href?: string; label: string; icon?: LucideIcon }) {
  if (!href || !URL.canParse(href)) return null
  const url = new URL(href)
  if (url.protocol !== 'https:' || url.username || url.password) return null
  return <a className="inline-flex min-w-0 items-center gap-1.5 text-[0.8rem] font-medium text-muted-foreground underline-offset-4 transition-colors hover:text-foreground hover:underline" href={url.href} title={url.host} target="_blank" rel="noopener noreferrer">
    <Icon className="size-3.5 shrink-0" />
    <span className="wrap-anywhere">{label}</span>
  </a>
}

export function Screenshot({ src, title, thumbnail = false }: { src: string; title: string; thumbnail?: boolean }) {
  const [open, setOpen] = useState(false)
  const [broken, setBroken] = useState(false)
  if (broken || !src.startsWith('/site-assets/')) return null
  return <>
    <button type="button" aria-label={title} title={title} className="inline-flex max-w-full cursor-zoom-in items-center gap-1 text-sm text-primary" onClick={() => setOpen(true)}>
      {thumbnail ? <img className="max-h-40 w-56 rounded-md border object-contain" loading="lazy" src={src} alt={title} onError={() => setBroken(true)} /> :
        <><ImageIcon className="size-4" />{title}</>}
    </button>
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogContent className="sm:max-w-5xl">
        <DialogHeader><DialogTitle>{title}</DialogTitle><DialogDescription className="sr-only">{title}</DialogDescription></DialogHeader>
        <img className="mx-auto max-h-[75dvh] max-w-full object-contain" src={src} alt={title} onError={() => setBroken(true)} />
      </DialogContent>
    </Dialog>
  </>
}

export function About({ info, t, full = false }: { info?: PackageAbout; t: Text; full?: boolean }) {
  if (!info) return null
  const links = info.links
  return <div className="flex min-w-0 flex-wrap items-start gap-3 text-sm">
    {info.cover && <Screenshot key={info.cover} src={info.cover} title={t('aboutShot')} thumbnail />}
    <div className="min-w-0 flex-1 basis-48 space-y-1 wrap-anywhere">
      {info.author && <p className="text-muted-foreground">{t('aboutAuthor')} · {info.author}</p>}
      {info.summary && <p>{info.summary}</p>}
      {links && full && <div className="flex flex-wrap gap-x-4 gap-y-1 pt-1">
        <AuthorLink href={links.homepage} label={t('aboutHome')} />
        <AuthorLink icon={CodeXml} href={links.source} label={t('aboutSource')} />
        <AuthorLink icon={BookOpen} href={links.docs} label={t('aboutDocs')} />
        <AuthorLink icon={History} href={links.releases} label={t('aboutReleases')} />
        <AuthorLink href={links.demo} label={t('aboutDemo')} />
        <AuthorLink href={links.plugins} label={t('aboutGet')} />
      </div>}
      {info.invalid && <p className="text-muted-foreground">{t('aboutWarning')}</p>}
    </div>
  </div>
}

export function TechnicalInfo({ t, id, digest }: { t: Text; id: string; digest?: string }) {
  return <section className="min-w-0 space-y-2 border-t pt-3 text-sm">
    <h3 className="font-medium">{t('themeTechnical')}</h3>
    <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5 text-xs leading-5">
      <dt className="text-muted-foreground">ID</dt>
      <dd className="font-mono wrap-anywhere">{id}</dd>
      {digest && <>
        <dt className="text-muted-foreground">SHA-256</dt>
        <dd className="font-mono wrap-anywhere select-all">{digest}</dd>
      </>}
    </dl>
  </section>
}
