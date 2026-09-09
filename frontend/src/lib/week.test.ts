import { describe, expect, it } from 'vitest'
import { addWeeks, formatDate, formatDayLabel, startOfWeek } from './week'

describe('startOfWeek', () => {
  it('returns the same date when given a Sunday (day_of_week 0)', () => {
    // 2026-09-06 is a Sunday.
    expect(formatDate(startOfWeek(new Date('2026-09-06T12:00:00Z')))).toBe('2026-09-06')
  })

  it('rolls a mid-week date back to that week\'s Sunday', () => {
    // 2026-09-09 is a Wednesday.
    expect(formatDate(startOfWeek(new Date('2026-09-09T12:00:00Z')))).toBe('2026-09-06')
  })

  it('rolls a Saturday back to the same week\'s Sunday', () => {
    // 2026-09-12 is a Saturday.
    expect(formatDate(startOfWeek(new Date('2026-09-12T12:00:00Z')))).toBe('2026-09-06')
  })
})

describe('addWeeks', () => {
  it('advances a YYYY-MM-DD string by 7 days per week', () => {
    expect(addWeeks('2026-09-06', 1)).toBe('2026-09-13')
    expect(addWeeks('2026-09-06', -1)).toBe('2026-08-30')
  })

  it('handles month/year boundaries', () => {
    expect(addWeeks('2026-12-28', 1)).toBe('2027-01-04')
  })
})

describe('formatDate', () => {
  it('formats as YYYY-MM-DD regardless of local timezone', () => {
    expect(formatDate(new Date('2026-01-05T23:00:00Z'))).toBe('2026-01-05')
  })
})

describe('formatDayLabel', () => {
  it('names the day of the week and its calendar date, for a given offset from a week start', () => {
    // 2026-09-06 is a Sunday.
    expect(formatDayLabel('2026-09-06', 0)).toBe('Sunday, Sep 6')
    expect(formatDayLabel('2026-09-06', 2)).toBe('Tuesday, Sep 8')
  })

  it('crosses a month boundary correctly', () => {
    // 2026-09-27 is a Sunday; day offset 5 (Friday) lands in October.
    expect(formatDayLabel('2026-09-27', 5)).toBe('Friday, Oct 2')
  })
})
