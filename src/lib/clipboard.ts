/** Call from a user gesture so the browser can authorize the copy command. */
export async function copyTextToClipboard(text: string): Promise<void> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return
    }
  } catch {
    // Desktop can expose writeText but deny it. Use the same fallback as HTTP LAN pages.
  }

  const previousFocus = document.activeElement
  const container = previousFocus?.closest('dialog, [role="dialog"]') ?? document.body
  const field = document.createElement("textarea")
  field.value = text
  field.readOnly = true
  field.style.position = "fixed"
  field.style.opacity = "0"
  container.append(field)
  try {
    field.focus({ preventScroll: true })
    field.select()
    if (document.activeElement !== field || !document.execCommand?.("copy")) {
      throw new Error("Copy failed")
    }
  } finally {
    field.remove()
    if (previousFocus instanceof HTMLElement) previousFocus.focus({ preventScroll: true })
  }
}
