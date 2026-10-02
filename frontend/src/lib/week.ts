export const DAY_NAMES = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']

export function formatDate(date: Date): string {
  const y = date.getUTCFullYear()
  const m = String(date.getUTCMonth() + 1).padStart(2, '0')
  const d = String(date.getUTCDate()).padStart(2, '0')
  return `${y}-${m}-${d}`
}

export function parseDate(dateStr: string): Date {
  const [y, m, d] = dateStr.split('-').map(Number)
  return new Date(Date.UTC(y, m - 1, d))
}

export function startOfWeek(date: Date): Date {
  const day = date.getUTCDay()
  const start = new Date(date)
  start.setUTCDate(date.getUTCDate() - day)
  return start
}

export function addWeeks(dateStr: string, weeks: number): string {
  const date = parseDate(dateStr)
  date.setUTCDate(date.getUTCDate() + weeks * 7)
  return formatDate(date)
}

export function todayWeekStart(): string {
  return formatDate(startOfWeek(new Date()))
}

const MONTH_NAMES = [
  'Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec',
]

export function formatDayLabel(weekStart: string, dayOfWeek: number): string {
  const date = parseDate(weekStart)
  date.setUTCDate(date.getUTCDate() + dayOfWeek)
  return `${DAY_NAMES[dayOfWeek]}, ${MONTH_NAMES[date.getUTCMonth()]} ${date.getUTCDate()}`
}
