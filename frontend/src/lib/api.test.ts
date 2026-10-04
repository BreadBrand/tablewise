import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  ApiError,
  acceptHouseholdInvite,
  addManualGroceryItem,
  addRecipes,
  addSlot,
  approveGroceryList,
  createRecipe,
  deleteRecipe,
  generateGroceryList,
  getAccessToken,
  getGroceryList,
  getHouseholdMembers,
  getPreferences,
  getWeekPlan,
  leaveHousehold,
  deleteAccount,
  listAmbiguities,
  listRecipes,
  listWeeks,
  login,
  removeGroceryItem,
  removeSlot,
  resolveAmbiguity,
  searchIngredients,
  sendHouseholdInvite,
  setAccessToken,
  setGroceryItemChecked,
  setPlanMode,
  setPreferences,
  signup,
  updateRecipe,
  updateSlotServings,
} from './api'

function jsonResponse(status: number, body: unknown): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  } as Response
}

function noBodyResponse(status: number): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.reject(new Error('no body')),
  } as Response
}

describe('api client', () => {
  let fetchMock: ReturnType<typeof vi.fn>

  beforeEach(() => {
    fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    setAccessToken(null)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('does not attach an Authorization header when no token is set', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { accessToken: 'x' }))
    await login('a@example.com', 'password123')

    const headers = fetchMock.mock.calls[0][1].headers as Headers
    expect(headers.has('Authorization')).toBe(false)
  })

  it('attaches Authorization: Bearer <token> when a token is set', async () => {
    setAccessToken('abc123')
    fetchMock.mockResolvedValueOnce(jsonResponse(200, []))
    await listRecipes()

    const headers = fetchMock.mock.calls[0][1].headers as Headers
    expect(headers.get('Authorization')).toBe('Bearer abc123')
  })

  it('always sends credentials: include (needed for the refresh cookie)', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, []))
    await listRecipes()

    expect(fetchMock.mock.calls[0][1].credentials).toBe('include')
  })

  it('on 401, silently refreshes and retries the original request once', async () => {
    setAccessToken('stale-token')
    fetchMock
      .mockResolvedValueOnce(jsonResponse(401, { error: { code: 'unauthenticated', message: 'expired' } }))
      .mockResolvedValueOnce(jsonResponse(200, { accessToken: 'fresh-token' }))
      .mockResolvedValueOnce(jsonResponse(200, [{ id: '1' }]))

    const result = await listRecipes()

    expect(fetchMock).toHaveBeenCalledTimes(3)
    expect(fetchMock.mock.calls[1][0]).toContain('/auth/refresh')
    expect(getAccessToken()).toBe('fresh-token')
    expect(result).toEqual([{ id: '1' }])
  })

  it('on 401 with a failed refresh, throws the original 401 as ApiError', async () => {
    setAccessToken('stale-token')
    fetchMock
      .mockResolvedValueOnce(jsonResponse(401, { error: { code: 'unauthenticated', message: 'expired' } }))
      .mockResolvedValueOnce(jsonResponse(401, { error: { code: 'invalid_refresh_token', message: 'no session' } }))

    await expect(listRecipes()).rejects.toMatchObject({ status: 401, code: 'unauthenticated' })
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('does not attempt to refresh when the refresh call itself 401s', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(401, { error: { code: 'invalid_refresh_token', message: 'no session' } }),
    )

    await expect(
      (async () => {
        const { refresh } = await import('./api')
        return refresh()
      })(),
    ).rejects.toMatchObject({ status: 401 })
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('throws ApiError with the server-provided code and message on a non-ok response', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(400, { error: { code: 'validation_error', message: 'title is required' } }),
    )

    const call = createRecipe({ title: '', instructions: [''], instructionsNotNeeded: false, servings: 1, mealTypes: [], ingredients: [] })
    await expect(call).rejects.toBeInstanceOf(ApiError)
    await expect(call).rejects.toMatchObject({
      status: 400,
      code: 'validation_error',
      message: 'title is required',
    })
  })

  it('falls back to a generic message when the error response has no JSON body', async () => {
    fetchMock.mockResolvedValueOnce(noBodyResponse(500))

    await expect(listRecipes()).rejects.toMatchObject({ status: 500, code: 'unknown_error' })
  })

  it('returns undefined for a 204 No Content response', async () => {
    fetchMock.mockResolvedValueOnce(noBodyResponse(204))

    await expect(deleteRecipe('some-id')).resolves.toBeUndefined()
  })

  it('builds the query string for listRecipes with both filters', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, []))
    await listRecipes({ mealType: 'breakfast', search: 'pancakes' })

    const url = fetchMock.mock.calls[0][0] as string
    expect(url).toContain('mealType=breakfast')
    expect(url).toContain('search=pancakes')
  })

  it('omits query params entirely when no filters are given', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, []))
    await listRecipes()

    const url = fetchMock.mock.calls[0][0] as string
    expect(url.endsWith('/recipes')).toBe(true)
  })

  it('searchIngredients short-circuits on a blank query without calling fetch', async () => {
    const result = await searchIngredients('   ')
    expect(result).toEqual([])
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('updateRecipe issues a PUT to /recipes/:id', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { id: 'r1' }))
    await updateRecipe('r1', { title: 't', instructions: ['i'], instructionsNotNeeded: false, servings: 1, mealTypes: [], ingredients: [] })

    expect(fetchMock.mock.calls[0][0]).toContain('/recipes/r1')
    expect(fetchMock.mock.calls[0][1].method).toBe('PUT')
  })

  it('signup issues a POST to /auth/signup with the credentials as JSON', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(201, { accessToken: 't', user: { id: '1', email: 'a@example.com' } }))
    await signup('a@example.com', 'password123')

    expect(fetchMock.mock.calls[0][0]).toContain('/auth/signup')
    expect(fetchMock.mock.calls[0][1].method).toBe('POST')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toEqual({
      email: 'a@example.com',
      password: 'password123',
    })
  })

  it('getWeekPlan requests /plans with the given weekStart', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { id: 'p1', weekStartDate: '2026-09-06', slots: [] }))
    await getWeekPlan('2026-09-06')

    expect(fetchMock.mock.calls[0][0]).toContain('/plans?weekStart=2026-09-06')
  })

  it('listWeeks requests /plans with no query params', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, []))
    await listWeeks()

    const url = fetchMock.mock.calls[0][0] as string
    expect(url.endsWith('/plans')).toBe(true)
  })

  it('addSlot POSTs to /plans/:id/slots with the slot payload', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(201, {
        id: 's1',
        dayOfWeek: 1,
        mealType: 'breakfast',
        slotOrder: 0,
        recipe: { id: 'r1', title: 'Oatmeal' },
        servingsMultiplier: 1,
      }),
    )
    await addSlot('p1', { dayOfWeek: 1, mealType: 'breakfast', slotOrder: 0, recipeId: 'r1', servingsMultiplier: 1 })

    expect(fetchMock.mock.calls[0][0]).toContain('/plans/p1/slots')
    expect(fetchMock.mock.calls[0][1].method).toBe('POST')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toEqual({
      dayOfWeek: 1,
      mealType: 'breakfast',
      slotOrder: 0,
      recipeId: 'r1',
      servingsMultiplier: 1,
    })
  })

  it('addSlot sends no day or meal for a list-week recipe', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(201, {
        id: 's1',
        dayOfWeek: null,
        mealType: null,
        slotOrder: 0,
        recipe: { id: 'r1', title: 'Chili' },
        servingsMultiplier: 1,
      }),
    )
    await addSlot('p1', { slotOrder: 0, recipeId: 'r1', servingsMultiplier: 1 })

    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toEqual({
      slotOrder: 0,
      recipeId: 'r1',
      servingsMultiplier: 1,
    })
  })

  it('addRecipes POSTs the recipe ids to /plans/:id/recipes and returns the new slots', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(201, [
        { id: 's1', dayOfWeek: null, mealType: null, slotOrder: 0, recipe: { id: 'r1', title: 'Chili' }, servingsMultiplier: 1 },
        { id: 's2', dayOfWeek: null, mealType: null, slotOrder: 1, recipe: { id: 'r2', title: 'Tacos' }, servingsMultiplier: 1 },
      ]),
    )
    const slots = await addRecipes('p1', { recipeIds: ['r1', 'r2'], servingsMultiplier: 1 })

    expect(fetchMock.mock.calls[0][0]).toContain('/plans/p1/recipes')
    expect(fetchMock.mock.calls[0][1].method).toBe('POST')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toEqual({
      recipeIds: ['r1', 'r2'],
      servingsMultiplier: 1,
    })
    expect(slots.map((s) => s.recipe.title)).toEqual(['Chili', 'Tacos'])
  })

  it('setPlanMode PUTs the mode and the clear flag to /plans/:id/mode', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(200, { id: 'p1', weekStartDate: '2026-09-06', mode: 'list', modeLocked: false, hasGroceryList: false, slots: [] }),
    )
    const plan = await setPlanMode('p1', 'list', true)

    expect(fetchMock.mock.calls[0][0]).toContain('/plans/p1/mode')
    expect(fetchMock.mock.calls[0][1].method).toBe('PUT')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toEqual({ mode: 'list', clear: true })
    expect(plan.mode).toBe('list')
  })

  it('getPreferences GETs /preferences', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { planMode: 'list' }))
    const preferences = await getPreferences()

    expect(fetchMock.mock.calls[0][0]).toContain('/preferences')
    expect(preferences).toEqual({ planMode: 'list' })
  })

  it('setPreferences PUTs the plan mode to /preferences', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { planMode: 'grid' }))
    await setPreferences('grid')

    expect(fetchMock.mock.calls[0][1].method).toBe('PUT')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toEqual({ planMode: 'grid' })
  })

  it('updateSlotServings PUTs the new multiplier to /plans/:id/slots/:slotId', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(200, {
        id: 's1',
        dayOfWeek: 1,
        mealType: 'breakfast',
        slotOrder: 0,
        recipe: { id: 'r1', title: 'Oatmeal' },
        servingsMultiplier: 2,
      }),
    )
    await updateSlotServings('p1', 's1', 2)

    expect(fetchMock.mock.calls[0][0]).toContain('/plans/p1/slots/s1')
    expect(fetchMock.mock.calls[0][1].method).toBe('PUT')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toEqual({ servingsMultiplier: 2 })
  })

  it('removeSlot DELETEs /plans/:id/slots/:slotId', async () => {
    fetchMock.mockResolvedValueOnce(noBodyResponse(204))
    await removeSlot('p1', 's1')

    expect(fetchMock.mock.calls[0][0]).toContain('/plans/p1/slots/s1')
    expect(fetchMock.mock.calls[0][1].method).toBe('DELETE')
  })

  it('generateGroceryList POSTs to /plans/:id/grocery-list', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(201, { id: 'l1', generatedAt: 't', status: 'unresolved', approvedAt: null, items: [] }),
    )
    await generateGroceryList('p1')

    expect(fetchMock.mock.calls[0][0]).toContain('/plans/p1/grocery-list')
    expect(fetchMock.mock.calls[0][1].method).toBe('POST')
  })

  it('getGroceryList GETs /plans/:id/grocery-list', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(200, { id: 'l1', generatedAt: 't', status: 'unresolved', approvedAt: null, items: [] }),
    )
    await getGroceryList('p1')

    expect(fetchMock.mock.calls[0][0]).toContain('/plans/p1/grocery-list')
    expect(fetchMock.mock.calls[0][1].method).toBeUndefined()
  })

  it('listAmbiguities GETs /grocery-lists/:id/ambiguities', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, []))
    await listAmbiguities('l1')

    expect(fetchMock.mock.calls[0][0]).toContain('/grocery-lists/l1/ambiguities')
  })

  it('resolveAmbiguity POSTs the decision and URL-encodes the pair id', async () => {
    fetchMock.mockResolvedValueOnce(noBodyResponse(204))
    await resolveAmbiguity('l1', 'a1_b1', 'merge')

    expect(fetchMock.mock.calls[0][0]).toContain('/grocery-lists/l1/ambiguities/a1_b1/resolve')
    expect(fetchMock.mock.calls[0][1].method).toBe('POST')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toEqual({ decision: 'merge' })
  })

  it('approveGroceryList POSTs to /grocery-lists/:id/approve', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(200, { id: 'l1', generatedAt: 't', status: 'approved', approvedAt: 't', items: [] }),
    )
    await approveGroceryList('l1')

    expect(fetchMock.mock.calls[0][0]).toContain('/grocery-lists/l1/approve')
    expect(fetchMock.mock.calls[0][1].method).toBe('POST')
  })

  it('setGroceryItemChecked PATCHes isChecked', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(200, { id: 'i1', ingredientName: 'flour', quantity: 1, unit: 'cup', isChecked: true, isManual: false }),
    )
    await setGroceryItemChecked('i1', true)

    expect(fetchMock.mock.calls[0][0]).toContain('/grocery-list-items/i1')
    expect(fetchMock.mock.calls[0][1].method).toBe('PATCH')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toEqual({ isChecked: true })
  })

  it('addManualGroceryItem POSTs to /grocery-lists/:id/items', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(201, { id: 'i2', ingredientName: 'Napkins', quantity: 1, unit: '', isChecked: false, isManual: true }),
    )
    await addManualGroceryItem('l1', 'Napkins', 1, '')

    expect(fetchMock.mock.calls[0][0]).toContain('/grocery-lists/l1/items')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body as string)).toEqual({
      customName: 'Napkins',
      quantity: 1,
      unit: '',
    })
  })

  it('removeGroceryItem DELETEs /grocery-list-items/:id', async () => {
    fetchMock.mockResolvedValueOnce(noBodyResponse(204))
    await removeGroceryItem('i1')

    expect(fetchMock.mock.calls[0][0]).toContain('/grocery-list-items/i1')
    expect(fetchMock.mock.calls[0][1].method).toBe('DELETE')
  })

  it('getHouseholdMembers issues a GET to /household', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { members: [{ userId: 'u1', email: 'a@example.com' }] }))
    const members = await getHouseholdMembers()
    expect(fetchMock.mock.calls[0][0]).toContain('/household')
    expect(members).toEqual([{ userId: 'u1', email: 'a@example.com' }])
  })

  it('sendHouseholdInvite issues a POST to /household/invites with the email', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(201, { id: 'i1', invitingEmail: 'a@example.com', invitedEmail: 'b@example.com', status: 'pending' }))
    await sendHouseholdInvite('b@example.com')
    expect(fetchMock.mock.calls[0][0]).toContain('/household/invites')
    expect(fetchMock.mock.calls[0][1].method).toBe('POST')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ email: 'b@example.com' })
  })

  it('acceptHouseholdInvite issues a POST to /household/invites/:id/accept', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { id: 'i1', invitingEmail: 'a@example.com', invitedEmail: 'b@example.com', status: 'accepted' }))
    await acceptHouseholdInvite('i1')
    expect(fetchMock.mock.calls[0][0]).toContain('/household/invites/i1/accept')
  })

  it('leaveHousehold issues a POST to /household/leave', async () => {
    fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }))
    await leaveHousehold()
    expect(fetchMock.mock.calls[0][0]).toContain('/household/leave')
  })

  it('deleteAccount sends the password in a DELETE to /account', async () => {
    fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }))
    await deleteAccount('hunter2hunter2')
    expect(fetchMock.mock.calls[0][0]).toContain('/account')
    expect(fetchMock.mock.calls[0][1].method).toBe('DELETE')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ password: 'hunter2hunter2' })
  })

  it('deleteAccount surfaces a wrong password as an ApiError without refreshing', async () => {
    fetchMock.mockResolvedValueOnce(
      new Response(JSON.stringify({ error: { code: 'invalid_password', message: 'password is incorrect' } }), { status: 403 }),
    )
    await expect(deleteAccount('nope')).rejects.toMatchObject({ status: 403, code: 'invalid_password' })
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })
})
