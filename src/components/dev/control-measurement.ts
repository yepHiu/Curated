const controls = [
  "button", "a[href]", "input", "textarea", "select", "label", "summary",
  "[role=button]", "[role=link]", "[role=checkbox]", "[role=switch]", "[role=tab]",
  "[role=combobox]", "[role=option]", "[role=slider]", "[role^=menuitem]",
].join(",")

export function controlAt(element: Element) {
  return element.closest(controls) ?? element.closest("svg") ?? element
}

// Buttons often disable pointer events on their SVG. Keep the actual icon
// available for inspection even when the browser reports the button as the hit.
export function innerAt(hit: Element, x: number, y: number) {
  const svg = hit.closest("svg")
  if (svg) return svg
  if (hit.matches(controls)) {
    for (const icon of hit.querySelectorAll("svg, img")) {
      const rect = icon.getBoundingClientRect()
      if (rect.width && rect.height && x >= rect.left && x <= rect.right && y >= rect.top && y <= rect.bottom) return icon
    }
  }
  return hit
}

export function elementName(element: Element) {
  const labelledBy = element.getAttribute("aria-labelledby")?.trim().split(/\s+/)
    .map(id => document.getElementById(id)?.textContent).filter(Boolean).join(" ")
  const name = labelledBy || element.getAttribute("aria-label") || element.getAttribute("alt")
    || element.getAttribute("title") || (element.matches(controls) && element.textContent)
    || element.getAttribute("data-slot") || element.getAttribute("role") || element.localName
  return name.trim().replace(/\s+/g, " ").slice(0, 80) || element.localName
}

// Generate the locator only when copying. Scope repeated controls to their
// ancestors, adding a sibling position only when the attribute is ambiguous.
export function controlSelector(element: Element) {
  const doc = element.ownerDocument
  let path = ""
  for (let node: Element | null = element; node; node = node.parentElement) {
    let segment = CSS.escape(node.localName)
    if (node.id) segment = "#" + CSS.escape(node.id)
    else {
      for (const key of ["data-testid", "name", "aria-label", "data-slot"]) {
        const value = node.getAttribute(key)
        if (value) {
          segment += `[${key}="${CSS.escape(value)}"]`
          break
        }
      }
    }
    const siblings = node.parentElement?.children
    if (siblings && Array.from(siblings).some(other => other !== node && other.matches(segment))) {
      segment += `:nth-child(${Array.from(siblings).indexOf(node) + 1})`
    }
    path = path ? segment + " > " + path : segment
    if (doc.querySelectorAll(path).length === 1) break
  }
  return path
}

export function cssPixels(value: number) {
  return Number(value.toFixed(2))
}
