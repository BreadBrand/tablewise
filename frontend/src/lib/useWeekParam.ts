import { useSearchParams } from 'react-router-dom'
import { normalizeWeekParam, todayWeekStart } from './week'

export function useWeekParam(): [string, (weekStart: string) => void] {
  const [params, setParams] = useSearchParams()
  const weekStart = normalizeWeekParam(params.get('week')) ?? todayWeekStart()

  function setWeekStart(next: string) {
    setParams(
      (current) => {
        const merged = new URLSearchParams(current)
        merged.set('week', next)
        return merged
      },
      { replace: true },
    )
  }

  return [weekStart, setWeekStart]
}
