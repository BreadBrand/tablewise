const KEY = 'tablewise.hasSession'

export function rememberSession(): void {
  try {
    localStorage.setItem(KEY, '1')
  } catch {
    return
  }
}

export function forgetSession(): void {
  try {
    localStorage.removeItem(KEY)
  } catch {
    return
  }
}

export function hasRememberedSession(): boolean {
  try {
    return localStorage.getItem(KEY) === '1'
  } catch {
    return false
  }
}
