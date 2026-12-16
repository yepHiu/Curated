/// <reference types="node" />
import { existsSync, readFileSync } from "node:fs"
import { resolve } from "node:path"
import { describe, expect, it } from "vitest"
import { MESSAGE_POLICIES, type MessagePolicyId } from "./message-policy"

function parseCatalogIds(csv: string): string[] {
  const lines = csv.split(/\r?\n/).filter((line) => line.trim().length > 0)
  return lines.slice(1).map((line) => {
    const first = line.split(",")[0]?.replace(/^\ufeff/, "").trim() ?? ""
    return first
  })
}

// Public IDs stay under test even in a checkout without the local product ledger.
const catalogIds = [
  "MSG-0001", "MSG-0002", "MSG-0003", "MSG-0010", "MSG-0011", "MSG-0012", "MSG-0013",
  "MSG-0020", "MSG-0021", "MSG-0022", "MSG-0023", "MSG-0024", "MSG-0025", "MSG-0026",
  "MSG-0027", "MSG-0028", "MSG-0040", "MSG-0041", "MSG-0042", "MSG-0043", "MSG-0044",
  "MSG-0045", "MSG-0046", "MSG-0047", "MSG-0048", "MSG-0049", "MSG-0050", "MSG-0051",
]
const ledgerPath = resolve(process.cwd(), "docs/prd/message-catalog.csv")

describe("message policy catalog", () => {
  it("keeps the runtime policy IDs stable", () => {
    expect(Object.keys(MESSAGE_POLICIES).sort()).toEqual(catalogIds)
  })

  it.runIf(existsSync(ledgerPath))("matches the local CSV ledger", () => {
    expect(parseCatalogIds(readFileSync(ledgerPath, "utf8")).sort()).toEqual(catalogIds)
  })

  it("does not let notify policies light the badge", () => {
    const notifyIds = (Object.keys(MESSAGE_POLICIES) as MessagePolicyId[]).filter(
      (id) => MESSAGE_POLICIES[id].level === "notify",
    )
    expect(notifyIds.length).toBeGreaterThan(0)
    for (const id of notifyIds) {
      expect(MESSAGE_POLICIES[id].badge).toBe("none")
      expect(MESSAGE_POLICIES[id].center).toBe("recent")
    }
  })
})
