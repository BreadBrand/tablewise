import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { clientId, eventsUrl, getEventsTicket, setAccessToken } from './api'

describe('live-sync api helpers', () => {
  let fetchMock: ReturnType<typeof vi.fn>

  beforeEach(() => {
    fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      status: 200,
      json: () => Promise.resolve({ ticket: 'abc' }),
    } as Response)
    vi.stubGlobal('fetch', fetchMock)
    setAccessToken('tok')
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    setAccessToken(null)
  })

  it('has a non-empty client id that is stable for the page', () => {
    expect(clientId).toBeTruthy()
    expect(clientId.length).toBeLessThanOrEqual(64)
  })

  it('getEventsTicket POSTs to /events/ticket and returns the ticket', async () => {
    await expect(getEventsTicket()).resolves.toEqual({ ticket: 'abc' })

    const [url, init] = fetchMock.mock.calls[0]
    expect(String(url)).toMatch(/\/events\/ticket$/)
    expect(init.method).toBe('POST')
  })

  it('sends the client id on every request so the server can tag events with their origin', async () => {
    await getEventsTicket()

    const init = fetchMock.mock.calls[0][1]
    expect((init.headers as Headers).get('X-Client-Id')).toBe(clientId)
  })

  it('eventsUrl points at the stream and URL-encodes the ticket', () => {
    expect(eventsUrl('a b')).toMatch(/\/events\?ticket=a%20b$/)
  })
})
