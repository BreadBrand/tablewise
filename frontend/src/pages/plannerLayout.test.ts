/// <reference types="node" />
import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const css = readFileSync('src/pages/PlannerPage.module.css', 'utf8')

describe('planner week buttons on a phone', () => {
  it('hides the words visually below 640px so only the arrows show', () => {
    const phoneRules = css.match(/@media \(max-width: 639px\)\s*\{([\s\S]*?)\n\}/g) ?? []
    const hidesLabel = phoneRules.some(
      (rule) => /\.weekButtonLabel\s*\{[^}]*clip:\s*rect\(0,\s*0,\s*0,\s*0\)/.test(rule),
    )

    expect(hidesLabel).toBe(true)
  })
})
