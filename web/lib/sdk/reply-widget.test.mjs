import assert from "node:assert/strict"
import { readFile } from "node:fs/promises"
import test from "node:test"
import ts from "typescript"
import vm from "node:vm"

function createElement(tagName) {
  return {
    tagName,
    children: [],
    dataset: {},
    style: {},
    attributes: {},
    listeners: {},
    parentNode: null,
    contentWindow: {},
    setAttribute(name, value) {
      this.attributes[name] = String(value)
    },
    appendChild(child) {
      child.parentNode = this
      this.children.push(child)
      return child
    },
    removeChild(child) {
      this.children = this.children.filter((item) => item !== child)
      child.parentNode = null
      return child
    },
    addEventListener(type, handler) {
      this.listeners[type] = handler
    },
    click() {
      this.listeners.click?.()
    },
  }
}

async function loadSdk(config, { useReplyBrand = false } = {}) {
  const source = await readFile(new URL("./reply-widget.ts", import.meta.url), "utf8")
  const compiled = ts.transpileModule(source, {
    compilerOptions: {
      target: ts.ScriptTarget.ES2017,
      module: ts.ModuleKind.ESNext,
      importsNotUsedAsValues: ts.ImportsNotUsedAsValues.Remove,
    },
    fileName: "reply-widget.ts",
  })
  const body = createElement("body")
  const sandbox = {
    URL,
    console,
    fetch: async (url, options) => ({
      ok: true,
      json: async () =>
        String(url).endsWith("/api/customer/chat_entry")
          ? { success: true, data: { entryCode: options.headers.Authorization.replace("Bearer token_", "entry_") } }
          : String(url).endsWith("/api/config")
          ? {
              success: true,
              data: {
                language: "en-US",
              },
            }
          : {
              success: true,
              data: {
                themeColor: "#2563eb",
              },
            },
    }),
    document: {
      body,
      currentScript: {
        src: `https://chat.example/sdk/${useReplyBrand ? "reply-agent" : "agent-desk"}-sdk.min.js`,
      },
      createElement,
      createElementNS: (_namespace, tagName) => createElement(tagName),
    },
    window: {
      [useReplyBrand ? "ReplyAgentConfig" : "AgentDeskConfig"]: config,
      location: {
        origin: "https://host.example",
      },
      listeners: {},
      addEventListener(type, handler) {
        this.listeners[type] = handler
      },
      clearTimeout() {},
      setTimeout(handler) {
        handler()
        return 1
      },
    },
  }
  sandbox.window.window = sandbox.window
  sandbox.window.document = sandbox.document
  sandbox.window.fetch = sandbox.fetch
  sandbox.window.console = console
  sandbox.window.URL = URL
  sandbox.window.setTimeout = sandbox.window.setTimeout
  sandbox.window.clearTimeout = sandbox.window.clearTimeout

  const compiledCode = compiled.outputText.replace(/\nexport\s*\{\};?\s*$/, "")
  vm.runInNewContext(compiledCode, sandbox)
  await Promise.resolve()
  await Promise.resolve()
  return sandbox
}

async function flushPromises(count = 10) {
  for (let i = 0; i < count; i += 1) {
    await Promise.resolve()
  }
}

test("Reply embed code derives the chat URL and exposes the legacy widget alias", async () => {
  const sandbox = await loadSdk({ channelId: "reply-channel" }, { useReplyBrand: true })
  const { ReplyAgentWidget, AgentDeskWidget } = sandbox.window
  assert.equal(ReplyAgentWidget, AgentDeskWidget)

  const chatUrl = new URL(await ReplyAgentWidget.getChatUrl())
  assert.equal(chatUrl.origin, "https://chat.example")
  assert.equal(chatUrl.searchParams.get("channelId"), "reply-channel")
})

test("getChatUrl exchanges each fresh user token for a fragment entry code", async () => {
  let calls = 0
  const sandbox = await loadSdk({
    channelId: "ch_1",
    baseUrl: "https://api.example",
    getUserToken: async () => `token_${++calls}`,
  })

  assert.equal(typeof sandbox.window.AgentDeskWidget.getChatUrl, "function")

  const first = await sandbox.window.AgentDeskWidget.getChatUrl()
  const second = await sandbox.window.AgentDeskWidget.getChatUrl()

  assert.equal(new URL(first).pathname, "/support/chat/")
  assert.equal(new URL(second).pathname, "/support/chat/")
  assert.equal(new URL(first).searchParams.has("userToken"), false)
  assert.equal(new URL(second).searchParams.has("userToken"), false)
  assert.equal(new URL(first).hash, "#entryCode=entry_1")
  assert.equal(new URL(second).hash, "#entryCode=entry_2")
  assert.equal(calls, 2)
})

test("launcher sends the signed token to the iframe without putting it in the URL", async () => {
  const sandbox = await loadSdk({
    channelId: "ch_1",
    baseUrl: "https://api.example",
    getUserToken: async () => "click_token",
  })
  await flushPromises()
  const launcher = sandbox.document.body.children.find(
    (child) => child.dataset.agentDeskWidget === "launcher"
  )

  assert.ok(launcher)
  assert.equal(launcher.children.at(-1)?.textContent, "Reply")
  assert.equal(launcher.attributes["aria-label"], "Reply Support")

  launcher.click()
  await flushPromises()

  const frame = sandbox.document.body.children.find(
    (child) => child.dataset.agentDeskWidget === "frame"
  )

  assert.ok(frame)
  assert.equal(new URL(frame.src).pathname, "/support/chat/")
  assert.equal(new URL(frame.src).searchParams.get("userToken"), null)
  const posts = []
  frame.contentWindow.postMessage = (message, targetOrigin) => posts.push({ message, targetOrigin })
  frame.listeners.load()
  sandbox.window.listeners.message({
    source: frame.contentWindow,
    origin: "https://chat.example",
    data: { type: "agent-desk:ready" },
  })
  const init = posts.find(({ message }) => message.type === "agent-desk:init")
  assert.equal(init?.message.payload.userToken, "click_token")
  assert.equal(init?.targetOrigin, "https://chat.example")
})

test("chat iframe layout uses dynamic viewport height for iOS browser chrome", async () => {
  const sandbox = await loadSdk({
    channelId: "ch_1",
    baseUrl: "https://api.example",
  })
  await flushPromises()
  const launcher = sandbox.document.body.children.find(
    (child) => child.dataset.agentDeskWidget === "launcher"
  )

  launcher.click()
  await flushPromises()

  const frame = sandbox.document.body.children.find(
    (child) => child.dataset.agentDeskWidget === "frame"
  )

  assert.ok(frame)
  assert.match(frame.style.height, /100dvh/)
  assert.match(frame.style.maxWidth, /100vw/)
  assert.equal(frame.style.borderRadius, "18px")
})

test("mounting another business channel disposes the previous iframe", async () => {
  const sandbox = await loadSdk({ channelId: "business-a" }, { useReplyBrand: true })
  const widget = sandbox.window.ReplyAgentWidget
  const currentFrame = () => sandbox.document.body.children.find(
    (child) => child.dataset.agentDeskWidget === "frame"
  )
  await widget.open()
  assert.equal(new URL(currentFrame().src).searchParams.get("channelId"), "business-a")

  widget.mount({ channelId: "business-b" })
  assert.equal(currentFrame(), undefined)
  await flushPromises()
  await widget.open()
  assert.equal(new URL(currentFrame().src).searchParams.get("channelId"), "business-b")
})
