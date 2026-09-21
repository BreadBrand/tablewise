import { screen, within } from '@testing-library/react'

// A button inside the open dialog. Needed because the page behind a
// confirmation dialog often has a button with the same label ("Delete list"),
// so a plain screen.getByRole would match both.
export function dialogButton(name: string): HTMLElement {
  return within(screen.getByRole('dialog')).getByRole('button', { name })
}
