import type { IPStatus, XDBField, XDBFormat } from '@gooseforum/client'
import { FieldLabel } from '@gooseforum/ui/components/field'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@gooseforum/ui/components/select'
import type { SystemSettingsTextKey } from '../system-settings-i18n'

const official: XDBField[] = ['country', 'region', 'city', 'isp', 'countryCode']
const geoCN: XDBField[] = ['ignore', 'country', 'region', 'city', 'district', 'isp', 'asn']
const pro: XDBField[] = [
  'ignore', 'country', 'region', 'city', 'district', 'isp',
  'ignore', 'ignore', 'ignore', 'ignore', 'ignore', 'ignore', 'ignore',
  'asn', 'ignore', 'ignore', 'ignore', 'countryCode',
]
const presets = { official, geocn: geoCN, pro }
const targets: XDBField[] = ['country', 'region', 'city', 'district', 'isp', 'asn', 'countryCode', 'organization']

export function savedFormat(status?: IPStatus): XDBFormat {
  return status?.xdbFormat ?? (status?.files?.v4 || status?.files?.v6 ? 'legacy' : 'official')
}

export interface Mapping {
  format: XDBFormat
  fields: XDBField[]
}

type Props = {
  value: Mapping
  onChange: (value: Mapping) => void
  text: (key: SystemSettingsTextKey) => string
}

export function XDBFormatControls({ value, onChange, text, legacy }: Props & { legacy: boolean }) {
  const { format, fields } = value
  function changeFormat(next: XDBFormat) {
    const base = format === 'legacy' || format === 'custom' ? official : presets[format]
    onChange({ format: next, fields: next === 'custom' && !fields.length ? base : fields })
  }
  return (
    <>
      <div className="flex flex-col gap-1 sm:flex-row sm:items-center sm:gap-2">
        <FieldLabel htmlFor="xdb-format">{text('xdbFormat')}</FieldLabel>
        <Select value={format} onValueChange={changeFormat}>
          <SelectTrigger id="xdb-format"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem value="official">{text('xdbOfficial')} · 5</SelectItem>
            <SelectItem value="pro">ip2region Pro · 18</SelectItem>
            <SelectItem value="geocn">GeoCN · 7</SelectItem>
            <SelectItem value="custom">{text('xdbCustom')}</SelectItem>
            {legacy && <SelectItem value="legacy">{text('xdbLegacy')}</SelectItem>}
          </SelectContent>
        </Select>
      </div>
      {format === 'custom' && (
        <div className="flex flex-col gap-1 sm:flex-row sm:items-center sm:gap-2">
          <FieldLabel htmlFor="xdb-count">{text('xdbCount')}</FieldLabel>
          <Select value={String(fields.length)} onValueChange={n =>
            onChange({ format, fields: Array.from({ length: Number(n) }, (_, i) => fields[i] ?? 'ignore') })}>
            <SelectTrigger id="xdb-count" className="w-16 tabular-nums"><SelectValue /></SelectTrigger>
            <SelectContent>
              {Array.from({ length: 32 }, (_, i) => <SelectItem key={i} value={String(i + 1)}>{i + 1}</SelectItem>)}
            </SelectContent>
          </Select>
        </div>
      )}
    </>
  )
}

export function XDBMapping({ value: { format, fields }, onChange, text }: Props) {
  if (format === 'legacy') return null
  const labels: Record<XDBField, string> = {
    ignore: text('xdbIgnore'), country: text('xdbCountry'), countryCode: text('xdbCountryCode'),
    region: text('xdbRegion'), city: text('xdbCity'), district: text('xdbDistrict'),
    isp: text('xdbISP'), asn: 'ASN', organization: text('xdbOrg'),
  }
  if (format !== 'custom') {
    return (
      <span className="text-sm text-muted-foreground lg:col-span-2">
        {presets[format].map((key, i) => key === 'ignore' ? null : `#${i + 1} ${labels[key]}`).filter(Boolean).join(' · ')}
      </span>
    )
  }

  function assign(target: XDBField, column: string) {
    const next = fields.map((field, i) => {
      if (i + 1 === Number(column)) return target
      return field === target ? 'ignore' : field
    })
    onChange({ format, fields: next })
  }

  return (
    <div className="grid grid-cols-[repeat(2,minmax(0,max-content))] gap-x-4 gap-y-2 sm:grid-cols-[repeat(4,minmax(0,max-content))] sm:gap-x-6 lg:col-span-2">
      {targets.map(target => {
        const column = fields.indexOf(target) + 1
        return (
          <div key={target} className="flex min-w-0 items-center justify-end gap-2">
            <FieldLabel htmlFor={`xdb-${target}`} className="min-w-0 text-right [overflow-wrap:anywhere]">{labels[target]}</FieldLabel>
            <Select value={String(column)} onValueChange={n => assign(target, n)}>
              <SelectTrigger id={`xdb-${target}`} size="sm" className="w-16 shrink-0 tabular-nums">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="0"><span aria-label={labels.ignore}>—</span></SelectItem>
                {fields.map((field, i) => (
                  <SelectItem key={i} value={String(i + 1)} disabled={field !== 'ignore' && field !== target}>
                    #{i + 1}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        )
      })}
    </div>
  )
}
