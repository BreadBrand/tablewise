import puppeteer from 'puppeteer-core'

const APP = process.env.PERF_APP_URL ?? 'http://localhost:5173'
const API = process.env.PERF_API_URL ?? 'http://localhost:8083/api/v1'
const EMAIL = process.env.PERF_EMAIL
const PASSWORD = process.env.PERF_PASSWORD
const WEEK = process.env.PERF_WEEK ?? '2026-11-01'
const CHROME = process.env.PERF_CHROME ?? '/usr/bin/chromium'
const RECIPES = [
  'Lemon-Garlic Shrimp Pasta',
  'Okinawan Takoraisu (Taco Rice)',
  'Maple-Roasted Chicken Thighs with Sweet Potato Wedges and Brussels Sprouts',
]
const PROFILES = {
  none: null,
  fast4g: { latency: 40, down: 9 * 125000, up: 9 * 125000 },
  slow4g: { latency: 150, down: 1.6 * 125000, up: 0.75 * 125000 },
  weak: { latency: 400, down: 0.4 * 125000, up: 0.2 * 125000 },
}
const PROFILE = process.env.PERF_PROFILE ?? 'slow4g'

if (!EMAIL || !PASSWORD) {
  console.error('set PERF_EMAIL and PERF_PASSWORD')
  process.exit(1)
}

async function apiCall(path, token, init = {}) {
  const res = await fetch(`${API}${path}`, {
    ...init,
    headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
  })
  if (!res.ok) throw new Error(`${init.method ?? 'GET'} ${path} -> ${res.status}`)
  return res.status === 204 ? null : res.json()
}

async function prepareWeek() {
  const { accessToken } = await apiCall('/auth/login', null, {
    method: 'POST',
    body: JSON.stringify({ email: EMAIL, password: PASSWORD }),
  })
  const plan = await apiCall(`/plans?weekStart=${WEEK}`, accessToken)
  await apiCall(`/plans/${plan.id}/mode`, accessToken, {
    method: 'PUT',
    body: JSON.stringify({ mode: 'list', clear: true }),
  })
  return { token: accessToken, planId: plan.id }
}

async function cleanWeek({ token, planId }) {
  await apiCall(`/plans/${planId}/mode`, token, {
    method: 'PUT',
    body: JSON.stringify({ mode: 'grid', clear: true }),
  })
}

function watchRequests(page) {
  const log = []
  const starts = new Map()
  page.on('request', (req) => {
    if (!req.url().startsWith(API)) return
    starts.set(req, performance.now())
  })
  page.on('requestfinished', async (req) => {
    if (!starts.has(req)) return
    const res = req.response()
    log.push({
      at: starts.get(req),
      end: performance.now(),
      label: `${req.method()} ${req.url().slice(API.length).split('?')[0].replace(/[0-9a-f-]{36}/g, ':id')}`,
      status: res?.status(),
    })
  })
  return {
    since(mark) {
      return log.filter((entry) => entry.at >= mark).sort((a, b) => a.at - b.at)
    },
  }
}

function report(name, startedAt, doneAt, requests) {
  console.log(`\n${name}: ${Math.round(doneAt - startedAt)} ms from tap to content`)
  for (const r of requests) {
    console.log(
      `  +${String(Math.round(r.at - startedAt)).padStart(5)} ms  ${String(Math.round(r.end - r.at)).padStart(5)} ms  ${r.status}  ${r.label}`,
    )
  }
  console.log(`  ${requests.length} requests`)
}

async function clickByText(page, selector, text) {
  const handle = await page.waitForFunction(
    (sel, txt) => [...document.querySelectorAll(sel)].find((el) => el.textContent.trim().startsWith(txt)),
    {},
    selector,
    text,
  )
  await handle.asElement().click()
}

const week = await prepareWeek()
const browser = await puppeteer.launch({ executablePath: CHROME, headless: true, args: ['--no-sandbox'] })
try {
  const page = await browser.newPage()
  await page.setViewport({ width: 390, height: 844, isMobile: true, hasTouch: true, deviceScaleFactor: 2 })
  await page.emulateCPUThrottling(4)

  await page.goto(`${APP}/login`, { waitUntil: 'networkidle0' })
  await page.type('input[type="email"]', EMAIL)
  await page.type('input[type="password"]', PASSWORD)
  await Promise.all([page.waitForNavigation({ waitUntil: 'networkidle0' }), page.click('button[type="submit"]')])

  await page.goto(`${APP}/planner?week=${WEEK}`, { waitUntil: 'load' })
  await page.waitForFunction(() => [...document.querySelectorAll('button')].some((b) => b.textContent.trim() === '+ Add recipe' && !b.disabled))
  await new Promise((resolve) => setTimeout(resolve, 1500))

  const client = await page.createCDPSession()
  const profile = PROFILES[PROFILE]
  if (profile) {
    await client.send('Network.emulateNetworkConditions', {
      offline: false,
      latency: profile.latency,
      downloadThroughput: profile.down,
      uploadThroughput: profile.up,
    })
  }
  const requests = watchRequests(page)
  console.log(`profile: ${PROFILE}, CPU 4x slowdown, 390x844 phone viewport, week ${WEEK}`)

  await clickByText(page, 'button', '+ Add recipe')
  for (const title of RECIPES) {
    await page.waitForFunction((t) => [...document.querySelectorAll('button')].some((b) => b.textContent.trim() === t), {}, title)
  }
  const pickerOpenedAt = performance.now()
  for (const title of RECIPES) await clickByText(page, 'button', title)

  const addStart = performance.now()
  await clickByText(page, 'button', 'Add 3 recipes')
  await page.waitForFunction(
    (titles) => titles.every((t) => [...document.querySelectorAll('ol li span')].some((s) => s.textContent.trim() === t)),
    {},
    RECIPES,
  )
  const addDone = performance.now()
  await new Promise((resolve) => setTimeout(resolve, 1500))
  report('Add 3 recipes', addStart, addDone, requests.since(addStart))
  void pickerOpenedAt

  const generateStart = performance.now()
  await clickByText(page, 'a', 'Grocery list')
  await page.waitForSelector('input[type="checkbox"][aria-label^="Check off"]')
  const generateDone = performance.now()
  await new Promise((resolve) => setTimeout(resolve, 2000))
  report('Open grocery list (generates it)', generateStart, generateDone, requests.since(generateStart))
} finally {
  await browser.close()
  await cleanWeek(week)
}
