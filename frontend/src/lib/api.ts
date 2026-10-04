const API_BASE = import.meta.env.VITE_API_BASE_URL ?? 'http://localhost:8083/api/v1'

let accessToken: string | null = null

export function setAccessToken(token: string | null) {
  accessToken = token
}

export function getAccessToken() {
  return accessToken
}

function newClientId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`
}

export const clientId: string = newClientId()

export class ApiError extends Error {
  status: number
  code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

interface ErrorBody {
  error?: { code: string; message: string }
}

async function readErrorBody(res: Response): Promise<ErrorBody> {
  try {
    return await res.json()
  } catch {
    return {}
  }
}

async function request<T>(path: string, options: RequestInit = {}, retry = true): Promise<T> {
  const headers = new Headers(options.headers)
  if (options.body) headers.set('Content-Type', 'application/json')
  if (accessToken) headers.set('Authorization', `Bearer ${accessToken}`)
  headers.set('X-Client-Id', clientId)

  const res = await fetch(`${API_BASE}${path}`, {
    ...options,
    headers,
    credentials: 'include',
  })

  if (res.status === 401 && retry && path !== '/auth/refresh') {
    const refreshed = await refresh().catch(() => null)
    if (refreshed) {
      return request<T>(path, options, false)
    }
  }

  if (!res.ok) {
    const body = await readErrorBody(res)
    throw new ApiError(
      res.status,
      body.error?.code ?? 'unknown_error',
      body.error?.message ?? `Request failed with status ${res.status}`,
    )
  }

  if (res.status === 204) return undefined as T
  return res.json() as Promise<T>
}

export interface User {
  id: string
  email: string
}

export interface AuthResult {
  accessToken: string
  user: User
}

export function signup(email: string, password: string) {
  return request<AuthResult>('/auth/signup', {
    method: 'POST',
    body: JSON.stringify({ email, password }),
  })
}

export function login(email: string, password: string) {
  return request<AuthResult>('/auth/login', {
    method: 'POST',
    body: JSON.stringify({ email, password }),
  })
}

export async function refresh(): Promise<string> {
  const { accessToken: token } = await request<{ accessToken: string }>('/auth/refresh', {
    method: 'POST',
  })
  setAccessToken(token)
  return token
}

export function logout() {
  return request<void>('/auth/logout', { method: 'POST' })
}

export interface Ingredient {
  ingredientId?: string
  ingredientName: string
  quantity: number
  unit: string
}

export interface Recipe {
  id: string
  title: string
  instructions: string[]
  instructionsNotNeeded: boolean
  servings: number
  sourceType: 'starter' | 'manual' | 'imported'
  sourceUrl: string | null
  attributionName: string | null
  attributionUrl: string | null
  mealTypes: string[]
  ingredients: Ingredient[]
}

export interface RecipeInput {
  title: string
  instructions: string[]
  instructionsNotNeeded: boolean
  servings: number
  mealTypes: string[]
  ingredients: Ingredient[]
  attributionName?: string | null
  attributionUrl?: string | null
}

export function listRecipes(params: { mealType?: string; search?: string } = {}) {
  const query = new URLSearchParams()
  if (params.mealType) query.set('mealType', params.mealType)
  if (params.search) query.set('search', params.search)
  const qs = query.toString()
  return request<Recipe[]>(`/recipes${qs ? `?${qs}` : ''}`)
}

export function getRecipe(id: string) {
  return request<Recipe>(`/recipes/${id}`)
}

export function createRecipe(input: RecipeInput) {
  return request<Recipe>('/recipes', { method: 'POST', body: JSON.stringify(input) })
}

export function updateRecipe(id: string, input: RecipeInput) {
  return request<Recipe>(`/recipes/${id}`, { method: 'PUT', body: JSON.stringify(input) })
}

export function deleteRecipe(id: string) {
  return request<void>(`/recipes/${id}`, { method: 'DELETE' })
}

export function importRecipeFromURL(url: string) {
  return request<Recipe>('/recipes/import', { method: 'POST', body: JSON.stringify({ url }) })
}

export interface IngredientMatch {
  id: string
  name: string
}

export function searchIngredients(query: string) {
  if (!query.trim()) return Promise.resolve<IngredientMatch[]>([])
  return request<IngredientMatch[]>(`/ingredients/search?query=${encodeURIComponent(query)}`)
}

export type PlanMode = 'grid' | 'list'

export interface PlanSlot {
  id: string
  dayOfWeek: number | null
  mealType: string | null
  slotOrder: number
  recipe: { id: string; title: string }
  servingsMultiplier: number
  isLeftover?: boolean
}

export interface WeeklyPlan {
  id: string
  weekStartDate: string
  mode: PlanMode
  modeLocked: boolean
  hasGroceryList: boolean
  slots: PlanSlot[]
}

export interface WeeklyPlanSummary {
  id: string
  weekStartDate: string
}

export function getWeekPlan(weekStart: string) {
  return request<WeeklyPlan>(`/plans?weekStart=${weekStart}`)
}

export function listWeeks() {
  return request<WeeklyPlanSummary[]>('/plans')
}

export interface AddSlotInput {
  dayOfWeek?: number
  mealType?: string
  slotOrder: number
  recipeId: string
  servingsMultiplier: number
  isLeftover?: boolean
}

export function addSlot(planId: string, input: AddSlotInput) {
  return request<PlanSlot>(`/plans/${planId}/slots`, { method: 'POST', body: JSON.stringify(input) })
}

export interface AddRecipesInput {
  recipeIds: string[]
  servingsMultiplier: number
}

export function addRecipes(planId: string, input: AddRecipesInput) {
  return request<PlanSlot[]>(`/plans/${planId}/recipes`, { method: 'POST', body: JSON.stringify(input) })
}

export function updateSlotServings(planId: string, slotId: string, servingsMultiplier: number) {
  return request<PlanSlot>(`/plans/${planId}/slots/${slotId}`, {
    method: 'PUT',
    body: JSON.stringify({ servingsMultiplier }),
  })
}

export function moveSlot(planId: string, slotId: string, dayOfWeek: number, mealType: string, slotOrder: number) {
  return request<PlanSlot>(`/plans/${planId}/slots/${slotId}/move`, {
    method: 'PUT',
    body: JSON.stringify({ dayOfWeek, mealType, slotOrder }),
  })
}

export function removeSlot(planId: string, slotId: string) {
  return request<void>(`/plans/${planId}/slots/${slotId}`, { method: 'DELETE' })
}

export function resetWeek(planId: string) {
  return request<void>(`/plans/${planId}/slots`, { method: 'DELETE' })
}

export function setPlanMode(planId: string, mode: PlanMode, clear: boolean) {
  return request<WeeklyPlan>(`/plans/${planId}/mode`, {
    method: 'PUT',
    body: JSON.stringify({ mode, clear }),
  })
}

export interface Preferences {
  planMode: PlanMode
}

export function getPreferences() {
  return request<Preferences>('/preferences')
}

export function setPreferences(planMode: PlanMode) {
  return request<Preferences>('/preferences', {
    method: 'PUT',
    body: JSON.stringify({ planMode }),
  })
}

export interface GroceryListItem {
  id: string
  ingredientName: string
  quantity: number
  unit: string
  isChecked: boolean
  isManual: boolean
  quantityUpdatedSinceChecked: boolean
}

export interface AutoMerge {
  foldedIngredientId: string
  foldedName: string
  keptName: string
  source: 'rules' | 'llm'
}

export interface GroceryList {
  id: string
  generatedAt: string
  status: 'unresolved' | 'approved'
  approvedAt: string | null
  stale: boolean
  autoRegenerate: boolean
  autoMerges: AutoMerge[]
  items: GroceryListItem[]
}

export interface AmbiguousPair {
  id: string
  ingredientA: { id: string; name: string }
  ingredientB: { id: string; name: string }
  hint?: string
}

export interface JudgeStatus {
  enabled: boolean
  healthy: boolean
  message: string
}

export function getJudgeStatus() {
  return request<JudgeStatus>('/judge/status')
}

export function generateGroceryList(planId: string) {
  return request<GroceryList>(`/plans/${planId}/grocery-list`, { method: 'POST' })
}

export function getGroceryList(planId: string) {
  return request<GroceryList>(`/plans/${planId}/grocery-list`)
}

export function deleteGroceryList(listId: string) {
  return request<void>(`/grocery-lists/${listId}`, { method: 'DELETE' })
}

export function undoAutoMerge(listId: string, foldedIngredientId: string) {
  return request<GroceryList>(`/grocery-lists/${listId}/auto-merges/${foldedIngredientId}/undo`, { method: 'POST' })
}

export function listAmbiguities(listId: string) {
  return request<AmbiguousPair[]>(`/grocery-lists/${listId}/ambiguities`)
}

export function resolveAmbiguity(
  listId: string,
  pairId: string,
  decision: 'merge' | 'separate',
  keepIngredientId?: string,
) {
  return request<void>(`/grocery-lists/${listId}/ambiguities/${encodeURIComponent(pairId)}/resolve`, {
    method: 'POST',
    body: JSON.stringify({ decision, keepIngredientId }),
  })
}

export interface Unit {
  id: string
  name: string
  abbreviation: string
  unitType: 'volume' | 'weight' | 'count'
}

export function listUnits() {
  return request<Unit[]>('/units')
}

export interface UnitConflict {
  ingredientId: string
  ingredientName: string
}

export function listUnitConflicts(listId: string) {
  return request<UnitConflict[]>(`/grocery-lists/${listId}/unit-conflicts`)
}

export function resolveUnitConflict(
  listId: string,
  ingredientId: string,
  referenceUnit: string,
  referenceGrams: number,
  preferredUnit: string,
) {
  return request<void>(`/grocery-lists/${listId}/unit-conflicts/${encodeURIComponent(ingredientId)}/resolve`, {
    method: 'POST',
    body: JSON.stringify({ referenceUnit, referenceGrams, preferredUnit }),
  })
}

export function approveGroceryList(listId: string) {
  return request<GroceryList>(`/grocery-lists/${listId}/approve`, { method: 'POST' })
}

export function setGroceryItemChecked(itemId: string, isChecked: boolean) {
  return request<GroceryListItem>(`/grocery-list-items/${itemId}`, {
    method: 'PATCH',
    body: JSON.stringify({ isChecked }),
  })
}

export function addManualGroceryItem(listId: string, customName: string, quantity: number, unit: string) {
  return request<GroceryListItem>(`/grocery-lists/${listId}/items`, {
    method: 'POST',
    body: JSON.stringify({ customName, quantity, unit }),
  })
}

export function removeGroceryItem(itemId: string) {
  return request<void>(`/grocery-list-items/${itemId}`, { method: 'DELETE' })
}

export function getEventsTicket() {
  return request<{ ticket: string }>('/events/ticket', { method: 'POST' })
}

export function eventsUrl(ticket: string) {
  return `${API_BASE}/events?ticket=${encodeURIComponent(ticket)}`
}

export interface HouseholdMember {
  userId: string
  email: string
}

export interface HouseholdInvite {
  id: string
  invitingEmail: string
  invitedEmail: string
  status: 'pending' | 'accepted' | 'declined' | 'canceled'
}

export async function getHouseholdMembers() {
  const { members } = await request<{ members: HouseholdMember[] }>('/household')
  return members
}

export function getHouseholdInvites() {
  return request<{ sent: HouseholdInvite[]; received: HouseholdInvite[] }>('/household/invites')
}

export function sendHouseholdInvite(email: string) {
  return request<HouseholdInvite>('/household/invites', {
    method: 'POST',
    body: JSON.stringify({ email }),
  })
}

export function acceptHouseholdInvite(id: string) {
  return request<HouseholdInvite>(`/household/invites/${id}/accept`, { method: 'POST' })
}

export function declineHouseholdInvite(id: string) {
  return request<void>(`/household/invites/${id}/decline`, { method: 'POST' })
}

export function cancelHouseholdInvite(id: string) {
  return request<void>(`/household/invites/${id}`, { method: 'DELETE' })
}

export function leaveHousehold() {
  return request<void>('/household/leave', { method: 'POST' })
}

export function deleteAccount(password: string) {
  return request<void>('/account', { method: 'DELETE', body: JSON.stringify({ password }) })
}
