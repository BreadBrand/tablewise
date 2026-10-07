import { describe, expect, it } from 'vitest'
import indexHtml from '../index.html?raw'
import robots from '../public/robots.txt?raw'
import sitemap from '../public/sitemap.xml?raw'

describe('search engine files', () => {
  it('describes the site in a meta description of search-result length', () => {
    const description = indexHtml.match(/<meta name="description" content="([^"]*)"/)?.[1]

    expect(description).toBeDefined()
    expect(description!.length).toBeGreaterThanOrEqual(50)
    expect(description!.length).toBeLessThanOrEqual(160)
  })

  it('serves a robots.txt that keeps crawlers out of the API and points at the sitemap', () => {
    expect(robots).toMatch(/^User-agent: \*$/m)
    expect(robots).toMatch(/^Disallow: \/api\/$/m)
    expect(robots).toMatch(/^Sitemap: https:\/\/tablewise\.org\/sitemap\.xml$/m)
  })

  it('lists the landing page in the sitemap', () => {
    expect(sitemap).toContain('<loc>https://tablewise.org/</loc>')
  })

  it('preloads the hero screenshot on the landing page only', () => {
    expect(indexHtml).toMatch(/location\.pathname === '\/'[\s\S]*rel = 'preload'[\s\S]*\/hero-grocery-list\.webp/)
    expect(Object.keys(import.meta.glob('../public/hero-grocery-list.webp'))).toHaveLength(1)
  })
})
