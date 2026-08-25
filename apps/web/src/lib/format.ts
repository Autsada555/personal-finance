export function formatMoney(amount: string, currency: string, locale = 'th-TH'): string {
  const numeric = Number(amount)
  if (!Number.isFinite(numeric)) return `${amount} ${currency}`
  return new Intl.NumberFormat(locale, {
    style: 'currency',
    currency,
    minimumFractionDigits: currency === 'JPY' ? 0 : undefined,
    maximumFractionDigits: currency === 'BTC' ? 8 : undefined,
  }).format(numeric)
}

export function formatDate(value: string, locale = 'th-TH'): string {
  return new Intl.DateTimeFormat(locale, { day: '2-digit', month: 'short', year: 'numeric' }).format(
    new Date(`${value.slice(0, 10)}T00:00:00`),
  )
}

