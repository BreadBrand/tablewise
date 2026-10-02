import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import * as api from './api'
import { forgetSession, hasRememberedSession, rememberSession } from './sessionHint'

interface AuthState {
  user: api.User | null
  isAuthenticated: boolean
  isLoading: boolean
  signup: (email: string, password: string) => Promise<void>
  login: (email: string, password: string) => Promise<void>
  logout: () => Promise<void>
  deleteAccount: (password: string) => Promise<void>
}

const AuthContext = createContext<AuthState | null>(null)

const ignoreFailedLogout = () => undefined

function isSessionRejected(err: unknown): boolean {
  return err instanceof api.ApiError && (err.status === 401 || err.status === 403)
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<api.User | null>(null)
  const [isAuthenticated, setIsAuthenticated] = useState(false)
  const [isLoading, setIsLoading] = useState(true)

  useEffect(() => {
    api
      .refresh()
      .then(() => {
        rememberSession()
        setIsAuthenticated(true)
      })
      .catch((err) => {
        const rejected = isSessionRejected(err)
        if (rejected) forgetSession()
        if (!rejected && hasRememberedSession()) {
          setIsAuthenticated(true)
          return
        }
        api.setAccessToken(null)
      })
      .finally(() => setIsLoading(false))
  }, [])

  async function signup(email: string, password: string) {
    const result = await api.signup(email, password)
    rememberSession()
    api.setAccessToken(result.accessToken)
    setUser(result.user)
    setIsAuthenticated(true)
  }

  async function login(email: string, password: string) {
    const result = await api.login(email, password)
    rememberSession()
    api.setAccessToken(result.accessToken)
    setUser(result.user)
    setIsAuthenticated(true)
  }

  async function logout() {
    await api.logout().catch(ignoreFailedLogout)
    forgetSession()
    api.setAccessToken(null)
    setUser(null)
    setIsAuthenticated(false)
  }

  async function deleteAccount(password: string) {
    try {
      await api.deleteAccount(password)
    } catch (err) {
      if (!(err instanceof api.ApiError && err.status === 404)) throw err
    }
    forgetSession()
    api.setAccessToken(null)
    setUser(null)
    setIsAuthenticated(false)
  }

  return (
    <AuthContext.Provider value={{ user, isAuthenticated, isLoading, signup, login, logout, deleteAccount }}>
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}
