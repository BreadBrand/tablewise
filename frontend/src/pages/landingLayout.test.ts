/// <reference types="node" />
import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const css = readFileSync('src/pages/LandingPage.module.css', 'utf8')
const landingSource = readFileSync('src/pages/LandingPage.tsx', 'utf8')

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

describe('landing page hero screenshot', () => {
  it('declares the dimensions of the image file so its box is reserved before it loads', () => {
    const header = readFileSync('public/hero-grocery-list.png')
    const fileWidth = header.readUInt32BE(16)
    const fileHeight = header.readUInt32BE(20)
    const declared = landingSource.match(/src="\/hero-grocery-list\.png"[\s\S]*?width="(\d+)"\s+height="(\d+)"/)

    expect(declared).not.toBeNull()
    expect([Number(declared![1]), Number(declared![2])]).toEqual([fileWidth, fileHeight])
  })
})
