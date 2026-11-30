import { createHmac, randomUUID } from "node:crypto"
import { readFileSync } from "node:fs"
import { createServer } from "node:http"

const {
  REPLY_BASE_URL = "http://127.0.0.1:8083",
  REPLY_CHANNEL_ID: channelId,
  REPLY_WIDGET_SECRET: signingSecret,
  PORT = "3000",
} = process.env

if (!channelId || !signingSecret) {
  throw new Error("Set REPLY_CHANNEL_ID and REPLY_WIDGET_SECRET before starting the demo.")
}

const replyUrl = new URL(REPLY_BASE_URL)
if (!["http:", "https:"].includes(replyUrl.protocol)) {
  throw new Error("REPLY_BASE_URL must be an HTTP or HTTPS URL.")
}

const assets = new Map([
  ["/", ["index.html", "text/html; charset=utf-8"]],
  ["/styles.css", ["styles.css", "text/css; charset=utf-8"]],
  ["/widget.js", ["widget.js", "text/javascript; charset=utf-8"]],
].map(([route, [filename, type]]) => [
  route,
  { body: readFileSync(new URL(filename, import.meta.url)), type },
]))

// The mock store creates a synthetic account per browser. A real store looks
// up its authenticated customer through the existing server-side session.
const sessions = new Map()
const cookieName = "northbank_demo"

function ensureDemoSession(request, response) {
  if (sessions.has(readSessionId(request))) return

  const sessionId = randomUUID()
  sessions.set(sessionId, {
    userId: `northbank-${sessionId}`,
    name: `北岸顾客 ${sessionId.slice(0, 8)}`,
  })
  response.setHeader("Set-Cookie", `${cookieName}=${sessionId}; HttpOnly; SameSite=Strict; Path=/`)
}

function readSessionId(request) {
  return request.headers.cookie?.match(/(?:^|;\s*)northbank_demo=([^;]+)/)?.[1]
}

function signWidgetToken(customer) {
  const encode = (value) => Buffer.from(JSON.stringify(value)).toString("base64url")
  const iat = Math.floor(Date.now() / 1000)
  const header = encode({ alg: "HS256", typ: "JWT" })
  const payload = encode({ ...customer, aud: channelId, iat, exp: iat + 300 })
  const unsigned = `${header}.${payload}`
  const signature = createHmac("sha256", signingSecret).update(unsigned).digest("base64url")
  return `${unsigned}.${signature}`
}

function sendJson(response, status, data) {
  response.writeHead(status, { "Content-Type": "application/json; charset=utf-8" })
  response.end(JSON.stringify(data))
}

createServer((request, response) => {
  response.setHeader("Cache-Control", "no-store")
  response.setHeader("X-Content-Type-Options", "nosniff")

  if (request.method !== "GET") {
    response.writeHead(405, { Allow: "GET" }).end()
    return
  }

  const path = request.url.split("?")[0]
  const asset = assets.get(path)
  if (asset) {
    if (path === "/") ensureDemoSession(request, response)
    response.writeHead(200, { "Content-Type": asset.type }).end(asset.body)
    return
  }

  if (path === "/api/reply/config") {
    sendJson(response, 200, { channelId, baseUrl: replyUrl.origin })
    return
  }

  if (path === "/api/reply/widget-token") {
    const customer = sessions.get(readSessionId(request))
    if (!customer) {
      sendJson(response, 401, { error: "demo_session_required" })
      return
    }
    sendJson(response, 200, { userToken: signWidgetToken(customer) })
    return
  }

  response.writeHead(404).end()
}).listen(Number(PORT), "127.0.0.1", () => {
  console.log(`Northbank order demo: http://127.0.0.1:${PORT}`)
})
