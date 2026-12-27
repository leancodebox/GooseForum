import type { ComponentProps, ReactNode } from 'react'
import { cn } from '@gooseforum/ui/lib/utils'

export function AdminPageHeader({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <header className="flex min-h-8 flex-wrap items-center justify-between gap-2">
      <h2 className="text-lg font-semibold">{title}</h2>
      {children}
    </header>
  )
}

export function AdminPage({
  className,
  spacing = 'compact',
  ...props
}: ComponentProps<'main'> & { spacing?: 'compact' | 'relaxed' }) {
  return (
    <main
      data-slot="admin-page"
      className={cn(
        'flex flex-1 flex-col px-4 py-3',
        spacing === 'relaxed' ? 'gap-4' : 'gap-3',
        className,
      )}
      {...props}
    />
  )
}
