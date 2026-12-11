import { useEffect, useState } from 'react'
import type { GooseAdminApi } from '@gooseforum/client'
import type { AuthLocale } from '@gooseforum/runtime/i18n/auth'
import { Badge } from '@gooseforum/ui/components/badge'
import { Spinner } from '@gooseforum/ui/components/spinner'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@gooseforum/ui/components/table'
import { AdminPage } from '../components/admin-page'
import { createAdminText } from '../i18n'
import { useAdminPageReady } from '../page-ready'

type Overview = Awaited<ReturnType<GooseAdminApi['dashboard']['nodes']>>

const states = {
  starting: 'nodeStarting',
  ready: 'nodeReady',
  draining: 'nodeDraining',
  stopped: 'nodeStopped',
  lost: 'nodeLost',
} as const

export default function ClusterPage({ api, locale }: { api: GooseAdminApi; locale: AuthLocale }) {
  const t = createAdminText(locale)
  const [data, setData] = useState<Overview>()
  const [failed, setFailed] = useState(false)
  useAdminPageReady(!data && !failed, failed ? t('loadFailed') : undefined)

  useEffect(() => {
    let disposed = false
    let timer: number
    async function refresh() {
      try {
        const next = await api.dashboard.nodes()
        if (disposed) return
        setData(next)
        setFailed(false)
      } catch {
        if (!disposed) setFailed(true)
      }
      if (!disposed) timer = window.setTimeout(refresh, 10000)
    }
    void refresh()
    return () => {
      disposed = true
      window.clearTimeout(timer)
    }
  }, [api])

  const relative = new Intl.RelativeTimeFormat(locale)
  const shared = data?.mode === 'redis'
  return <AdminPage className="min-w-0">
    <header className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex items-center gap-3">
        <h2 className="text-xl font-semibold">{t('clusterNodes')}</h2>
        {data && <span className="text-sm text-muted-foreground">{shared ? 'Redis' : t('nodeLocal')}</span>}
      </div>
      {data && <time className="text-xs text-muted-foreground tabular-nums" dateTime={data.observedAt}>
        {t('nodeUpdated')} {new Date(data.observedAt).toLocaleTimeString(locale)}
      </time>}
    </header>
    {failed && <p role="alert" className="text-sm text-destructive">{t('loadFailed')}</p>}
    {!data && !failed && <Spinner className="mx-auto my-8" />}
    {data?.incomplete && <p role="alert" className="text-sm text-destructive">{t('nodePartial')}</p>}
    {data && <section className="min-w-0 overflow-hidden rounded-md border bg-background">
      <Table className="max-lg:block">
        <TableHeader className="bg-muted/30 max-lg:sr-only">
          <TableRow className="[&>th]:px-4">
            <TableHead>{t('nodeName')}</TableHead>
            <TableHead>{t('status')}</TableHead>
            {shared && <TableHead>{t('nodeHeartbeat')}</TableHead>}
            <TableHead>{t('nodeVersion')}</TableHead>
            <TableHead>{t('themeSync')}</TableHead>
            <TableHead>{t('nodeStart')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody className="max-lg:block">
          {data.nodes.map(node => <TableRow key={node.instanceId}
            className="max-lg:grid max-lg:grid-cols-[minmax(0,1fr)_auto] max-lg:gap-2 max-lg:p-3 lg:[&>td]:px-4 lg:[&>td]:py-3 max-lg:[&>td]:p-0">
            <TableCell className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-medium whitespace-normal wrap-anywhere">{node.name}</span>
                {shared && node.instanceId === data.instanceId && <Badge variant="outline">{t('nodeCurrent')}</Badge>}
              </div>
              <NodeID label={t('nodeInstance')} value={node.instanceId} />
            </TableCell>
            <TableCell>
              <Badge variant={node.state === 'lost' ? 'destructive' : 'secondary'}
                className={node.state === 'ready' ? 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-400' : undefined}>
                {t(states[node.state])}
              </Badge>
            </TableCell>
            {shared && <TableCell className="max-lg:col-span-2">
              <span className="text-muted-foreground lg:hidden">{t('nodeHeartbeat')} </span>
              {node.ageSeconds == null ? '—' : relative.format(-node.ageSeconds, 'second')}
            </TableCell>}
            <TableCell className="whitespace-normal wrap-anywhere max-lg:col-span-2">
              <span className="text-muted-foreground lg:hidden">{t('nodeVersion')} </span>
              {node.version}
              <NodeID label={t('nodeDeployment')} value={node.deploymentId} />
            </TableCell>
            <TableCell className="whitespace-normal wrap-anywhere max-lg:col-span-2">
              <span className="text-muted-foreground lg:hidden">{t('themeSync')} </span>
              {node.theme ? <>
                {node.theme.id} {node.theme.version} · r{node.theme.revision}
                <div className="text-xs text-muted-foreground">{t('themeAssets')} {node.theme.ready}/{node.theme.total}</div>
                {node.theme.error && <span className="text-xs text-destructive">{t('themeSyncFailed')} · {node.theme.error}</span>}
              </> : '—'}
            </TableCell>
            <TableCell className="whitespace-normal tabular-nums max-lg:col-span-2">
              <span className="text-muted-foreground lg:hidden">{t('nodeStart')} </span>
              {new Date(node.startedAt).toLocaleString(locale)}
            </TableCell>
          </TableRow>)}
        </TableBody>
      </Table>
    </section>}
  </AdminPage>
}

function NodeID({ label, value }: { label: string; value: string }) {
  return <div className="mt-1 text-xs text-muted-foreground">
    {label} <code title={value}>{value.slice(0, 12)}</code>
  </div>
}
