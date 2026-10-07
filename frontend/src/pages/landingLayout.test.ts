/// <reference types="node" />
import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const css = readFileSync('src/pages/LandingPage.module.css', 'utf8')

function keyframesBody(name: string): string {
  const match = css.match(new RegExp(`@keyframes ${name}\\s*\\{([\\s\\S]*?)\\n\\}`))
  if (!match) throw new Error(`no @keyframes ${name}`)
  return match[1]
}

describe('landing page animation', () => {
  it('moves the hero shimmer with transform only, so it never shifts layout', () => {
    const body = keyframesBody('glisten')

    expect(body).toMatch(/transform:\s*translateX\(/)
    expect(body).not.toMatch(/\b(left|right|top|bottom|width|height|margin|padding)\s*:/)
  })
})
