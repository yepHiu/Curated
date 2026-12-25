import { shallowRef } from "vue"

// The next selection item is submitted only after the previous scrape finishes.
export const batchScrapeProgress = shallowRef<{ current: number; total: number } | null>(null)
