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

export function cssPixels(value: number) {
  return Number(value.toFixed(2))
}
