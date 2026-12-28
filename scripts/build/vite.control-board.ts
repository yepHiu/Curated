import type { Plugin } from "vite"

/** Reuse the product CSS declarations verbatim inside each test preview. */
export function controlBoardStyles(): Plugin {
  return {
    name: "curated-control-board-styles",
    enforce: "pre",
    apply: (config, env) => env.command === "serve" || config.mode === "desktop-test",
    transform(css, id) {
      if (!id.replaceAll("\\", "/").endsWith("/src/style.css")) return
      return css
        .replace("@custom-variant dark (&:is(.dark *));", "@custom-variant dark (&:is(.dark *):where(:not(.board-theme-light *)));")
        .replace(/^:root \{/gm, ":root, [data-board-theme] {")
        .replaceAll(":root, .dark {", ":root, [data-board-theme], .dark {")
        .replace(/:root:lang\((ja|en)\)/g, ":root:lang($1), [data-board-locale]:lang($1)")
    },
  }
}
