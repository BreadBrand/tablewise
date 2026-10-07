import { describe, expect, it } from 'vitest'
import { contrastRatio, WCAG_AA_NORMAL_TEXT, WCAG_AA_UI_COMPONENT } from './contrast'

describe('brand palette WCAG AA contrast', () => {
  const normalText: [string, string, string][] = [
    ['body text (walnut) on page background (oat)', '#4e3a2e', '#ede3d0'],
    ['body text (walnut) on light surface (oat-light)', '#4e3a2e', '#f7f2e8'],
    ['muted text on page background (oat)', '#6a5a4e', '#ede3d0'],
    ['link text (rust-dark) on page background (oat)', '#99401f', '#ede3d0'],
    ['menu drawer text (oat) on drawer (walnut)', '#ede3d0', '#4e3a2e'],
    ['menu drawer text (oat) on current-page strip (walnut-light)', '#ede3d0', '#6b5343'],
    ['primary button text (white) on accent (rust)', '#ffffff', '#b5502d'],
    ['secondary text (olive-text) on page background (oat)', '#815d1a', '#ede3d0'],
    ['success text (moss-text) on page background (oat)', '#5d6a49', '#ede3d0'],
    ['danger text on page background (oat)', '#a6412b', '#ede3d0'],
    ['danger text (RecipeListPage variant) on page background (oat)', '#7a301f', '#ede3d0'],
    ['recipe badge text (walnut) on olive fill', '#4e3a2e', '#d9a441'],
    ['reversed-lockup text (oat) on walnut background', '#ede3d0', '#4e3a2e'],
    ['active planning switch label (moss-text) on plan panel header (oat-light)', '#5d6a49', '#f7f2e8'],
    ['lock icon (moss-text) on switch knob (surface)', '#5d6a49', '#fffdf9'],
  ]

  it.each(normalText)('%s meets 4.5:1', (_label, fg, bg) => {
    expect(contrastRatio(fg, bg)).toBeGreaterThanOrEqual(WCAG_AA_NORMAL_TEXT)
  })

  const uiComponents: [string, string, string][] = [
    ['feature icon (white) on moss-ui fill', '#ffffff', '#728259'],
    ['moss-ui checkbox accent on surface', '#728259', '#fffdf9'],
    ['planning switch track (moss-ui) on plan panel header (oat-light)', '#728259', '#f7f2e8'],
    ['planning switch knob (surface) on track (moss-ui)', '#fffdf9', '#728259'],
    ['menu drawer current-page bar (oat) on strip (walnut-light)', '#ede3d0', '#6b5343'],
  ]

  it.each(uiComponents)('%s meets 3:1', (_label, fg, bg) => {
    expect(contrastRatio(fg, bg)).toBeGreaterThanOrEqual(WCAG_AA_UI_COMPONENT)
  })
})
