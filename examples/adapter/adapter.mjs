// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.
//
// Smallest adapter: runs a command only when Jerformance has room for it.
// Usage: node adapter.mjs <path to jerformance> <program> [arguments]
import { spawnSync } from "node:child_process"
import { randomUUID } from "node:crypto"

const [bin, program, ...args] = process.argv.slice(2)
if (!program) {
  console.error("usage: node adapter.mjs <path to jerformance> <program> [arguments]")
  process.exit(64)
}
const job = { session: randomUUID(), call: "1", command: [program, ...args].join(" ") }
const tell = (event) => spawnSync(bin, ["hook", "generic"], { input: JSON.stringify({ event, ...job }), encoding: "utf8" })

const answer = tell("before")
if (answer.status === 2) {
  console.error(answer.stderr.trim())
  process.exit(75) // try again later
}
const result = spawnSync(program, args, { stdio: "inherit" })
tell("after")
process.exit(result.status ?? 1)
