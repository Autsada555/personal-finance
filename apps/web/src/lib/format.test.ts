import { describe, expect, it } from 'vitest'
import { formatDate, formatMoney } from './format'

describe('financial formatting', () => {
  it('formats backend decimal strings without changing source data', () => {
    const source = '4250.00'
    expect(formatMoney(source, 'THB', 'en-US')).toContain('4,250.00')
    expect(source).toBe('4250.00')
  })

  it('formats local financial dates without a UTC day shift', () => {
    expect(formatDate('2026-08-24', 'en-GB')).toContain('24')
  })
})

