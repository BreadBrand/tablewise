import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import * as api from './api'

interface AuthState {
  // Present with a known email after signup/login in this tab; true but
  // null after a page-reload session restore, since POST /auth/refresh
  // only returns a new access token, not the user's profile.
  user: api.User | null
  isAuthenticated: boolean
  isLoading: boolean
  signup: (email: string, password: string) => Promise<void>
  login: (email: string, password: string) => Promise<void>
  logout: () => Promise<void>
  deleteAccount: (password: string) => Promise<void>
}

const AuthContext = createContext<AuthState | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<api.User | null>(null)
  const [isAuthenticated, setIsAuthenticated] = useState(false)
  const [isLoading, setIsLoading] = useState(true)

  // FR3: restore the session on page load via the httpOnly refresh cookie.
  useEffect(() => {
    api
      .refresh()
      .then(() => setIsAuthenticated(true))
      .catch(() => api.setAccessToken(null))
      .finally(() => setIsLoading(false))
  }, [])

  async function signup(email: string, password: string) {
    const result = await api.signup(email, password)
    api.setAccessToken(result.accessToken)
    setUser(result.user)
    setIsAuthenticated(true)
  }

  async function login(email: string, password: string) {
    const result = await api.login(email, password)
    api.setAccessToken(result.accessToken)
    setUser(result.user)
    setIsAuthenticated(true)
  }

  async function logout() {
    await api.logout().catch(() => {
      // a stale/missing cookie shouldn't block clearing local state
    })
    api.setAccessToken(null)
    setUser(null)
    setIsAuthenticated(false)
  }

  // The server has already ended every session for this account, so unlike
  // logout() there is nothing to tell it. A rejected call (wrong password)
  // propagates and leaves the session untouched.
  async function deleteAccount(password: string) {
    try {
      await api.deleteAccount(password)
    } catch (err) {
      // A 404 means a first attempt already deleted the account and only its
      // response was lost, so this retry is a success.
      if (!(err instanceof api.ApiError && err.status === 404)) throw err
    }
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
