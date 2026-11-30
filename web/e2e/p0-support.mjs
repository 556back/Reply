import assert from "node:assert/strict"
import { spawn } from "node:child_process"
import { createHmac, randomBytes } from "node:crypto"
import { once } from "node:events"
import { createServer } from "node:http"
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises"
import { tmpdir } from "node:os"
import { join, resolve } from "node:path"
import { fileURLToPath, pathToFileURL } from "node:url"
import { setTimeout as delay } from "node:timers/promises"

const root = fileURLToPath(new URL("../../", import.meta.url))
const binary = process.env.REPLY_E2E_BINARY
const mysqlDSN = process.env.REPLY_TEST_MYSQL_DSN
assert(mysqlDSN, "Set REPLY_TEST_MYSQL_DSN to an empty MySQL fixture schema.")
const qdrantPort = Number(process.env.REPLY_TEST_QDRANT_PORT)
assert(binary && qdrantPort > 0, "Set REPLY_E2E_BINARY and REPLY_TEST_QDRANT_PORT to an isolated Qdrant instance.")
const { chromium } = await import(process.env.REPLY_PLAYWRIGHT
  ? pathToFileURL(resolve(process.env.REPLY_PLAYWRIGHT)).href
  : "playwright")
const artifacts = process.env.REPLY_E2E_ARTIFACT_DIR
if (artifacts) await mkdir(artifacts, { recursive: true })

const runtime = await mkdtemp(join(tmpdir(), "reply-p0-"))
const bootstrapPassword = randomBytes(24).toString("hex")
const signingSecret = randomBytes(32).toString("hex")
const children = []
const trace = []
let browser, visitorPage, operatorPage, modelServer, pauseNextCompletion
const question = "签收后几天内可以退货？"
const answer = "签收后 7 天内可以退货。"

async function startHttp(handler) {
  const server = createServer(handler).listen(0, "127.0.0.1")
  await once(server, "listening")
  return server
}

async function freePort() {
  const server = await startHttp((_request, response) => response.end())
  const port = server.address().port
  await new Promise((done) => server.close(done))
  return port
}

function start(program, args, env) {
  const child = spawn(program, args, { cwd: root, env: { ...process.env, ...env }, stdio: ["ignore", "pipe", "pipe"] })
  children.push(child)
  for (const stream of [child.stdout, child.stderr]) {
    stream.on("data", (chunk) => {
      trace.push(String(chunk))
      if (trace.length > 30) trace.shift()
    })
  }
  child.on("error", (error) => trace.push(error.message))
  return child
}

async function stop(child) {
  if (child.exitCode !== null || child.signalCode !== null || !child.pid) return
  const closed = once(child, "exit")
  child.kill()
  await closed
}

async function ready(url, child) {
  for (let i = 0; i < 100; i++) {
    if (child.exitCode !== null || child.signalCode !== null) break
    try {
      if ((await fetch(url, { signal: AbortSignal.timeout(750) })).ok) return
    } catch {}
    await delay(300)
  }
  throw new Error("Server did not start at " + url)
}

function json(response, body) {
  response.setHeader("Content-Type", "application/json")
  response.end(JSON.stringify(body))
}

async function fakeModel(request, response) {
  let raw = ""
  for await (const chunk of request) raw += chunk
  const input = JSON.parse(raw)
  const usage = { prompt_tokens: 10, completion_tokens: 10, total_tokens: 20 }
  if (request.url?.endsWith("/embeddings")) {
    const texts = Array.isArray(input.input) ? input.input : [input.input]
    json(response, {
      object: "list", model: input.model, usage,
      data: texts.map((_, index) => ({ object: "embedding", index, embedding: [0.1, 0.3, 0.5] })),
    })
    return
  }
  if (pauseNextCompletion) {
    const markStarted = pauseNextCompletion
    pauseNextCompletion = undefined
    markStarted()
    return
  }
  if (input.messages.some((message) => message.role === "tool")) {
    json(response, {
      id: "fixture-final", object: "chat.completion", model: input.model, created: 1, usage,
      choices: [{ index: 0, finish_reason: "stop", message: { role: "assistant", content: answer } }],
    })
    return
  }
  const hasEvidence = input.messages.some((message) => String(message.content).includes("Knowledge evidence:"))
  const argumentsJSON = JSON.stringify({
    action: "reply", reason: "fixture", reply: answer, handoffInitiator: "none",
    handoffConfirmed: false, knowledgeOutcome: hasEvidence ? "grounded" : "unanswerable",
    knowledgeSourceIds: hasEvidence ? [1] : [],
  })
  json(response, {
    id: "fixture-completion", object: "chat.completion", model: input.model, created: 1, usage,
    choices: [{ index: 0, finish_reason: "tool_calls", message: {
      role: "assistant", content: null,
      tool_calls: [{ type: "function", id: "fixture-call", function: { name: "conversation_decision", arguments: argumentsJSON } }],
    } }],
  })
}

function today() {
  const now = new Date()
  return [now.getFullYear(), now.getMonth() + 1, now.getDate()].map((n) => String(n).padStart(2, "0")).join("-")
}

function businessToken(channelId, userId, secret, kid) {
  const encode = (value) => Buffer.from(JSON.stringify(value)).toString("base64url")
  const header = encode({ alg: "HS256", typ: "JWT", ...(kid && { kid }) })
  const payload = encode({ userId, name: "测试顾客", aud: channelId, exp: Math.floor(Date.now() / 1000) + 180 })
  return header + "." + payload + "." + createHmac("sha256", secret).update(header + "." + payload).digest("base64url")
}

const endpoint = (page, path) => page.waitForResponse((res) => new URL(res.url()).pathname === path && res.request().method() === "POST")
async function expectSuccess(response) {
  const result = await response.json()
  const url = typeof response.url === "function" ? response.url() : response.url
  assert(result.success, new URL(url).pathname + " failed: " + result.message)
  return result.data
}

async function capture(page, name) {
  if (artifacts && page) await page.screenshot({ path: join(artifacts, name), animations: "disabled" })
}

try {
  modelServer = await startHttp((request, response) => {
    fakeModel(request, response).catch(() => response.writeHead(400).end())
  })
  const replyPort = await freePort()
  const businessPort = await freePort()
  const reply = "http://127.0.0.1:" + replyPort
  const business = "http://127.0.0.1:" + businessPort
  const configPath = join(runtime, "reply.yaml")
  await writeFile(configPath, JSON.stringify({
    language: "zh-CN",
    server: { port: replyPort, production: true, cors: { allowedOrigins: [business] } },
    db: { type: "mysql", dsn: mysqlDSN, maxOpenConns: 5 },
    storage: { local: { root: join(runtime, "uploads"), baseURL: "/storage" } },
    customerSession: { secret: randomBytes(32).toString("hex") },
    vectorDB: { type: "qdrant", qdrant: { host: "127.0.0.1", grpcPort: qdrantPort } },
    logger: { level: "error" },
  }))
  const backend = start(resolve(binary), ["-config", configPath], { REPLY_BOOTSTRAP_ADMIN_PASSWORD: bootstrapPassword })
  await ready(reply + "/api/health", backend)

  async function api(path, body, token) {
    const response = await fetch(reply + "/api/" + path, {
      method: body === undefined ? "GET" : "POST",
      headers: { "Content-Type": "application/json", ...(token && { Authorization: "Bearer " + token }) },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(20000),
    })
    return expectSuccess(response)
  }
  const admin = (await api("auth/login", { username: "admin", password: bootstrapPassword })).accessToken
  const dashboard = (path, body, token = admin) => api("dashboard/" + path, body, token)
  const staff = await dashboard("user/create", { username: "fixture_staff", nickname: "演示客服" })
  await dashboard("organization/member/save", { username: "fixture_staff", role: "cs_user" })
  const team = await dashboard("agent-team/create", { name: "演示售后组", status: 0 })
  const profileData = {
    userId: staff.user.id, teamId: team.id, agentCode: "fixture-staff", displayName: "演示客服", serviceStatus: 0,
    autoAssignEnabled: false, receiveOfflineMessage: false, maxConcurrentCount: 2,
  }
  const profile = await dashboard("agent/create", profileData)
  const shift = await dashboard("agent-team-schedule/create", {
    teamId: team.id, startAt: today() + " 00:00:00", endAt: today() + " 23:59:59",
  })
  const model = {
    provider: "openai", baseUrl: "http://127.0.0.1:" + modelServer.address().port + "/v1", apiKey: "fixture-model",
  }
  const llm = await dashboard("ai-config/create", { ...model, name: "Fixture chat", modelType: "llm", modelName: "chat-model" })
  const embedding = await dashboard("ai-config/create", { ...model, name: "Fixture embedding", modelType: "embedding", modelName: "embedding-model", dimension: 3 })
  await dashboard("ai-config/update_status", { id: llm.id, status: 0 })
  await dashboard("ai-config/update_status", { id: embedding.id, status: 0 })
  const kb = await dashboard("knowledge-base/create", { name: "演示售后 FAQ", knowledgeType: "faq", answerMode: 1 })
  const faq = await dashboard("knowledge-faq/create", { knowledgeBaseId: kb.id, question, answer })
  assert.equal(faq.indexStatus, "indexed", "fixture FAQ indexed")

  browser = await chromium.launch({ channel: process.env.REPLY_BROWSER_CHANNEL || undefined })
  const knowledgePage = await browser.newPage({ viewport: { width: 1440, height: 920 } })
  const knowledgeURL = reply + "/dashboard/knowledge/detail/?id=" + kb.id
  await knowledgePage.goto(knowledgeURL)
  await knowledgePage.locator("#username").fill("admin")
  await knowledgePage.locator("#password").fill(bootstrapPassword)
  await knowledgePage.locator('form button[type="submit"]').click()
  await knowledgePage.waitForURL((url) => !url.pathname.includes("/login"))
  await knowledgePage.goto(knowledgeURL)
  await knowledgePage.getByRole("tab", { name: "版本", exact: true }).click()
  await knowledgePage.getByText("暂无发布记录", { exact: true }).waitFor()
  await knowledgePage.getByRole("button", { name: "发布草稿", exact: true }).click()
  const publishDialog = knowledgePage.getByRole("dialog")
  await publishDialog.getByLabel("发布说明（选填）").fill("首发退货政策")
  const firstPublish = endpoint(knowledgePage, "/api/dashboard/knowledge-base/publish")
  await publishDialog.getByRole("button", { name: "发布草稿", exact: true }).click()
  const knowledgeV1 = await expectSuccess(await firstPublish)
  await knowledgePage.getByRole("row").filter({ hasText: "首发退货政策" }).getByText("线上版本", { exact: true }).waitFor()
  assert.equal((await dashboard("knowledge-base/" + kb.id)).publishedVersionId, knowledgeV1.id)
  await capture(knowledgePage, "knowledge-versions-desktop.png")

  const revisedAnswer = "签收后 15 天内可以退货。"
  await dashboard("knowledge-faq/update", { id: faq.id, knowledgeBaseId: kb.id, question, answer: revisedAnswer })
  const draftHits = await dashboard("knowledge-retrieve/debug/search", { knowledgeBaseIds: [kb.id], question })
  assert(draftHits.results.some(({ content }) => content.includes(revisedAnswer)))
  assert.equal((await dashboard("knowledge-base/" + kb.id)).publishedVersionId, knowledgeV1.id)
  const knowledgeV2 = await dashboard("knowledge-base/publish", { id: kb.id, publishedVersionId: knowledgeV1.id, note: "Extend window" })
  await knowledgePage.getByRole("row").filter({ hasText: "Extend window" }).getByText("线上版本", { exact: true }).waitFor({ timeout: 25000 })

  await knowledgePage.setViewportSize({ width: 390, height: 844 })
  await knowledgePage.route("**/api/config", async (route) => {
    const response = await route.fetch()
    const payload = await response.json()
    payload.data.language = "en-US"
    await route.fulfill({ response, json: payload })
  })
  await knowledgePage.reload()
  await knowledgePage.getByRole("tab", { name: "Versions", exact: true }).click()
  const switchVersion = knowledgePage.getByRole("row").filter({ hasText: "首发退货政策" })
    .getByRole("button", { name: "Switch to this version", exact: true })
  await switchVersion.click()
  const rollbackDialog = knowledgePage.getByRole("dialog")
  await rollbackDialog.getByRole("button", { name: "Cancel", exact: true }).click()
  assert.equal((await dashboard("knowledge-base/" + kb.id)).publishedVersionId, knowledgeV2.id)
  await switchVersion.click()
  await capture(knowledgePage, "knowledge-rollback-mobile.png")
  const rollbackResult = endpoint(knowledgePage, "/api/dashboard/knowledge-base/rollback")
  await rollbackDialog.getByRole("button", { name: "Switch to this version", exact: true }).click()
  await expectSuccess(await rollbackResult)
  await knowledgePage.getByRole("row").filter({ hasText: "首发退货政策" }).getByText("Live", { exact: true }).waitFor()
  assert.equal((await dashboard("knowledge-faq/" + faq.id)).answer, revisedAnswer)
  await knowledgePage.close()
  console.log("Knowledge version flow passed: draft lookup, first and second publication, and rollback with the draft preserved")

  const agentData = {
    name: "演示售后助手", aiConfigId: llm.id, serviceMode: 3, knowledgeBaseIds: [kb.id],
    teamIds: [team.id], welcomeMessage: "你好，我是演示售后助手。", handoffMode: 2, fallbackMode: 1, rolloutPercent: 100,
  }
  const assistant = await dashboard("ai-agent/create", agentData)
  await dashboard("ai-agent/publish", { id: assistant.id })
  const published = (await dashboard("ai-agent/" + assistant.id)).publishedRevisionId
  await dashboard("ai-agent/update", { ...agentData, id: assistant.id, welcomeMessage: "第二版" })
  await dashboard("ai-agent/publish", { id: assistant.id })
  assert.notEqual((await dashboard("ai-agent/" + assistant.id)).publishedRevisionId, published)
  await dashboard("ai-agent/rollback", { id: assistant.id, revisionId: published })
  assert.equal((await dashboard("ai-agent/" + assistant.id)).publishedRevisionId, published)
  const channel = await dashboard("channel/create", {
    name: "北岸商店测试渠道", channelType: "web", aiAgentId: assistant.id, status: 0,
    configJson: JSON.stringify({ requireUserToken: true, title: "北岸售后", userTokenSecret: signingSecret }),
  })
  assert.equal(JSON.parse(channel.configJson).userTokenSecret, undefined)
  console.log("Reply fixture provisioned, including FAQ index and published version rollback")
  const store = start(process.execPath, ["examples/order-support/server.mjs"], {
    REPLY_BASE_URL: reply, REPLY_CHANNEL_ID: channel.channelId, REPLY_WIDGET_SECRET: signingSecret, PORT: String(businessPort),
  })
  await ready(business, store)

  const visitor = await browser.newContext({ viewport: { width: 1440, height: 920 } })
  await visitor.addInitScript(() => {
    const NativeSocket = window.WebSocket
    window.replyTestSockets = []
    window.WebSocket = class extends NativeSocket {
      constructor(...args) {
        super(...args)
        if (String(args[0]).includes("/api/ws/open")) window.replyTestSockets.push(this)
      }
    }
  })
  visitorPage = await visitor.newPage()
  const launcher = 'button[data-agent-desk-widget="launcher"]'
  const frame = 'iframe[data-agent-desk-widget="frame"]'
  await visitorPage.goto(business)
  await visitorPage.locator(launcher).waitFor()
  const businessJWT = (await (await visitor.request.get(business + "/api/reply/widget-token")).json()).userToken
  await dashboard("channel/test_web", { id: channel.id, userToken: businessJWT, agentProfileId: profile.id })
  const directUrl = new URL(await visitorPage.evaluate(() => window.ReplyAgentWidget.getChatUrl()))
  assert(!directUrl.searchParams.has("userToken") && directUrl.hash.startsWith("#entryCode="))
  const directPage = await visitor.newPage()
  const redeemed = endpoint(directPage, "/api/customer/session_exchange")
  await directPage.goto(directUrl.href)
  await expectSuccess(await redeemed)
  assert.equal(new URL(directPage.url()).hash, "")
  const reusing = await visitor.request.post(reply + "/api/customer/session_exchange", {
    headers: { "X-Channel-Id": channel.channelId, "X-Reply-Entry-Code": new URLSearchParams(directUrl.hash.slice(1)).get("entryCode") },
  })
  assert.equal((await reusing.json()).success, false)
  await directPage.close()
  console.log("Signed direct chat code redeemed and replay rejected")

  const created = endpoint(visitorPage, "/api/conversation/create_or_match")
  await visitorPage.locator(launcher).click()
  const conversation = await expectSuccess(await created)
  const chat = visitorPage.frameLocator(frame)
  const guestEditor = chat.locator('[contenteditable="true"]')
  await chat.getByText(/你好，我是演示售后助手/).waitFor()
  await guestEditor.fill(question)
  await chat.getByRole("button", { name: "发送", exact: true }).click()
  await chat.getByText(answer, { exact: true }).waitFor({ timeout: 20000 })
  await chat.getByText("回答依据", { exact: true }).waitFor()
  console.log("Business widget displayed the FAQ answer and citation")
  await capture(visitorPage, "01-knowledge.png")

  const requested = endpoint(visitorPage, "/api/conversation/request_handoff")
  await chat.getByRole("button", { name: "转人工", exact: true }).click()
  assert.equal((await expectSuccess(await requested)).status, 2)
  const operator = await browser.newContext({ viewport: { width: 1440, height: 920 } })
  operatorPage = await operator.newPage()
  await operatorPage.goto(reply + "/workbench/")
  await operatorPage.locator("#username").fill(staff.user.username)
  await operatorPage.locator("#password").fill(staff.password)
  const login = endpoint(operatorPage, "/api/auth/login")
  await operatorPage.locator('form button[type="submit"]').click()
  const staffToken = (await expectSuccess(await login)).accessToken
  await operatorPage.waitForURL((url) => !url.pathname.includes("/login"))
  await operatorPage.goto(reply + "/workbench/")
  await operatorPage.getByText("平台实时：在线", { exact: true }).waitFor()
  const staffPending = await dashboard("conversation/conversations?filter=pending", undefined, staffToken)
  assert(staffPending.results.some(({ id }) => id === conversation.id))
  await operatorPage.getByRole("button", { name: /会话待接入/ }).click()
  await operatorPage.getByText(conversation.customerName, { exact: true }).filter({ visible: true }).first().click()
  await operatorPage.getByRole("button", { name: "认领", exact: true }).click()
  const claimed = endpoint(operatorPage, "/api/dashboard/conversation/claim")
  await operatorPage.getByRole("button", { name: "确认认领", exact: true }).click()
  await expectSuccess(await claimed)
  await chat.getByText(/已分配人工客服/).waitFor()
  const current = await dashboard("conversation/" + conversation.id, undefined, staffToken)
  assert.equal(current.currentAssigneeId, staff.user.id)
  const staffEditor = operatorPage.locator('[contenteditable="true"]:visible').first()
  await staffEditor.fill("您好，人工客服已接入。")
  const sent = endpoint(operatorPage, "/api/dashboard/conversation/send_message")
  await operatorPage.getByRole("button", { name: "发送", exact: true }).click()
  await expectSuccess(await sent)
  await chat.getByText("您好，人工客服已接入。", { exact: true }).waitFor()
  await guestEditor.fill("收到，谢谢。")
  await chat.getByRole("button", { name: "发送", exact: true }).click()
  await operatorPage.getByText("收到，谢谢。", { exact: true }).filter({ visible: true }).last().waitFor()
  await capture(operatorPage, "02-staff.png")

  await staffEditor.fill("重连期间的回复")
  const reconnected = visitorPage.waitForEvent("websocket", {
    predicate: (socket) => new URL(socket.url()).pathname === "/api/ws/open",
  })
  const widgetFrame = await visitorPage.locator(frame).elementHandle()
  await (await widgetFrame.contentFrame()).evaluate(() => {
    for (const socket of window.replyTestSockets) socket.close()
  })
  const sentDuringReconnect = endpoint(operatorPage, "/api/dashboard/conversation/send_message")
  await operatorPage.getByRole("button", { name: "发送", exact: true }).click()
  await expectSuccess(await sentDuringReconnect)
  await reconnected
  await chat.getByText("重连期间的回复", { exact: true }).waitFor({ timeout: 20000 })
  console.log("Visitor received a missed message after reconnecting")

  const refreshed = endpoint(visitorPage, "/api/conversation/create_or_match")
  await visitorPage.reload()
  await visitorPage.locator(launcher).click()
  assert.equal((await expectSuccess(await refreshed)).id, conversation.id)
  await chat.getByText("您好，人工客服已接入。", { exact: true }).waitFor()

  const rotated = await dashboard("channel/reset_user_token_secret", { id: channel.id })
  assert(rotated.keyId && rotated.previousValidUntil)
  await dashboard("channel/test_web", { id: channel.id, userToken: businessJWT })
  const alternate = businessToken(channel.channelId, "fixture-second-account", rotated.userTokenSecret, rotated.keyId)
  const createdSecond = endpoint(visitorPage, "/api/conversation/create_or_match")
  await visitorPage.evaluate((token) => {
    window.ReplyAgentWidget.destroy()
    window.ReplyAgentWidget.mount({ ...window.ReplyAgentConfig, getUserToken: () => token })
  }, alternate)
  await visitorPage.locator(launcher).click()
  const second = await expectSuccess(await createdSecond)
  assert.notEqual(second.customerId, conversation.customerId)
  await chat.getByText(/你好，我是演示售后助手/).waitFor()
  assert.equal(await chat.getByText("您好，人工客服已接入。", { exact: true }).count(), 0)

  await dashboard("conversation/close", { conversationId: conversation.id, closeReason: "联调完成" }, staffToken)
  assert.equal((await dashboard("conversation/" + conversation.id, undefined, staffToken)).status, 4)

  await dashboard("agent/update", { ...profileData, id: profile.id, autoAssignEnabled: true, maxConcurrentCount: 1 })
  async function asCustomer(path, token, body) {
    return expectSuccess(await fetch(reply + "/api/" + path, {
      method: "POST",
      headers: { Authorization: "Bearer " + token, "X-Channel-Id": channel.channelId, "Content-Type": "application/json" },
      body: JSON.stringify(body ?? {}),
      signal: AbortSignal.timeout(12000),
    }))
  }
  const queue = []
  for (let i = 0; i < 3; i++) {
    const token = businessToken(channel.channelId, "fixture-queue-" + i, rotated.userTokenSecret, rotated.keyId)
    const session = await asCustomer("customer/session_exchange", token)
    const item = await asCustomer("conversation/create_or_match", session.customerSessionToken)
    queue.push({ id: item.id, token: session.customerSessionToken })
  }
  const assignments = await Promise.all(queue.map(({ id, token }) =>
    asCustomer("conversation/request_handoff", token, { conversationId: id })))
  assert.equal(assignments.filter(({ status }) => status === 3).length, 1)
  assert.equal(assignments.filter(({ status }) => status === 2).length, 2)

  await dashboard("agent-team-schedule/delete", { id: shift.id })
  await chat.getByRole("button", { name: "转人工", exact: true }).click()
  await chat.getByText("当前不在人工服务时间内，你可以继续向 AI 提问。", { exact: true }).waitFor()
  await guestEditor.fill(question)
  await chat.getByRole("button", { name: "发送", exact: true }).click()
  await chat.getByText(answer, { exact: true }).waitFor({ timeout: 20000 })
  console.log("Concurrent handoffs respected capacity, and off-hours support kept the visitor with AI")

  const monitor = await browser.newPage({ viewport: { width: 390, height: 844 } })
  await monitor.goto(reply + "/dashboard/wxwork-outbox/")
  await monitor.locator("#username").fill("admin")
  await monitor.locator("#password").fill(bootstrapPassword)
  await monitor.locator('form button[type="submit"]').click()
  await monitor.waitForURL((url) => !url.pathname.includes("/login"))
  await monitor.goto(reply + "/dashboard/wxwork-outbox/")
  await monitor.getByText("AI 回复", { exact: true }).first().waitFor()
  await capture(monitor, "03-delivery-mobile.png")
  await monitor.route("**/api/config", async (route) => {
    const response = await route.fetch()
    const payload = await response.json()
    payload.data.language = "en-US"
    await route.fulfill({ response, json: payload })
  })
  await monitor.reload()
  await monitor.getByText("AI reply", { exact: true }).first().waitFor()

  {
    const started = new Promise((done) => { pauseNextCompletion = done })
    await guestEditor.fill(question)
    const posted = endpoint(visitorPage, "/api/message/send")
    await chat.getByRole("button", { name: "发送", exact: true }).click()
    const sourceMessage = await expectSuccess(await posted)
    await Promise.race([started, delay(15000, null, { ref: false }).then(() => { throw new Error("AI task was not claimed") })])
    await stop(backend)

    const expire = start("go", ["run", "./web/e2e/expire-ai-reply", String(sourceMessage.id)], {})
    const [exitCode] = await once(expire, "exit")
    assert.equal(exitCode, 0, "Expire the claimed AI reply lease in the fixture")

    const restarted = start(resolve(binary), ["-config", configPath], { REPLY_BOOTSTRAP_ADMIN_PASSWORD: bootstrapPassword })
    await ready(reply + "/api/health", restarted)
    await chat.getByText(answer, { exact: true }).nth(1).waitFor({ timeout: 20000 })
    assert.equal(await chat.getByText(answer, { exact: true }).count(), 2)
    console.log("A claimed AI reply recovered after terminating and restarting Reply")
  }
  console.log("P0 browser flow passed: JWT entry, FAQ citation, default staff claim/reply/close, reconnect, account switch, signing-key rotation, rollback and delivery monitor.")
} catch (error) {
  await Promise.allSettled([capture(visitorPage, "failure-visitor.png"), capture(operatorPage, "failure-operator.png")])
  console.error(trace.join("").slice(-8000))
  throw error
} finally {
  await browser?.close()
  modelServer?.close()
  await Promise.all(children.reverse().map(stop))
  if (resolve(runtime).startsWith(resolve(tmpdir(), "reply-p0-"))) {
    await rm(runtime, { recursive: true, force: true, maxRetries: 3 })
  }
}
