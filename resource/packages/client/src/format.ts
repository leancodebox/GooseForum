export function formatCompactNumber(value: number): string {
  if (value >= 1_000_000) return `${trimCompactNumber(value / 1_000_000)}m`
  if (value >= 1_000) return `${trimCompactNumber(value / 1_000)}k`
  return String(value)
}

function trimCompactNumber(value: number) {
  return value.toFixed(value >= 10 ? 0 : 1).replace(/\.0$/, '')
}

export function formatIPLocation(value: import('./api/types.js').IPLocation | null | undefined, locale: string) {
  if (!value) return ''
  const language = locale.split('-')[0]
  const place = (names?: Record<string, string>) => {
    if (!names) return
    return names[locale]?.trim() || names[language === 'zh' ? 'zh-CN' : language]?.trim() ||
      names.en?.trim() || names.und?.trim() || Object.values(names).find(name => name.trim())?.trim()
  }
  let country = value.country
  if (value.countryCode && /^[A-Z]{2}$/.test(value.countryCode)) {
    country = new Intl.DisplayNames([locale], { type: 'region', fallback: 'none' }).of(value.countryCode) || country || value.countryCode
  }
  return [country, place(value.region), place(value.city), value.district, value.isp || value.organization, value.asn && 'AS' + value.asn]
    .filter(Boolean).join(' / ')
}
