import { createLucideIcon } from "lucide-vue-next"

export const Unicorn = createLucideIcon("unicorn", [
  ["path", { d: "M6 9 2 2l8 4 4-4v5", key: "horn" }],
  ["path", { d: "m6 9-3.5 5a2 2 0 0 0 .3 2.6l1.1 1a2 2 0 0 0 2.3.3L12 15l-2 7", key: "face" }],
  ["path", { d: "M14 5c5 1 7 5 8 10l-4-2c2 3 2 6 1 9", key: "mane" }],
  ["path", { d: "M10 10h.01", key: "eye" }],
])

export const ComicBook = createLucideIcon("comic-book", [
  ["path", { d: "M12 7Q12 3 7 3H3a1 1 0 0 0-1 1v13a1 1 0 0 0 1 1h4q4 0 5 3", key: "left" }],
  ["path", { d: "M12 7q0-4 5-4h4a1 1 0 0 1 1 1v13a1 1 0 0 1-1 1h-4q-4 0-5 3Z", key: "right" }],
  ["path", { d: "m2 12 10-3m0 5 10-4", key: "panels" }],
])
