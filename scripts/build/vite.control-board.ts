import type { Plugin } from "vite"

/** Reuse the product CSS declarations verbatim inside each test preview. */
export function controlBoardStyles(): Plugin {
  return {
    name: "curated-control-board-styles",
    enforce: "pre",
    apply: (config, env) => env.command === "serve" || config.mode === "desktop-test",
    transform(source, id) {
      // Heavy controls run in their own document. Select the existing Mock
      // adapters before service modules initialize, even on Web API builds.
      const file = id.replaceAll("\\", "/")
      if (/\/src\/(services|components|composables|lib|views|layouts)\/.*\.(ts|vue)$/.test(file)
        && source.includes("import.meta.env.VITE_USE_WEB_API")) {
        return source.replaceAll("import.meta.env.VITE_USE_WEB_API",
          '(globalThis.frameElement?.hasAttribute("data-board-preview") ? "false" : import.meta.env.VITE_USE_WEB_API)')
      }
      if (!file.endsWith("/src/style.css")) return
      return source
        .replace("@custom-variant dark (&:is(.dark *));", "@custom-variant dark (&:is(.dark *):where(:not(.board-theme-light *)));")
        .replace(/^:root \{/gm, ":root, [data-board-theme] {")
        .replaceAll(":root, .dark {", ":root, [data-board-theme], .dark {")
        .replace(/:root:lang\((ja|en)\)/g, ":root:lang($1), [data-board-locale]:lang($1)")
    },
  }
}
