import assert from "node:assert/strict"
import test from "node:test"
import ts from "typescript"
import { readFile } from "node:fs/promises"
import vm from "node:vm"

async function loadModule(path, imports = {}) {
  const source = await readFile(new URL(path, import.meta.url), "utf8")
  const compiled = ts.transpileModule(source, {
    compilerOptions: {
      target: ts.ScriptTarget.ES2017,
      module: ts.ModuleKind.CommonJS,
      esModuleInterop: true,
    },
    fileName: path,
  })
  const sandbox = {
    module: { exports: {} },
    require: (id) => {
      if (Object.hasOwn(imports, id)) {
        return imports[id]
      }
      throw new Error(`unexpected import ${id}`)
    },
  }
  sandbox.exports = sandbox.module.exports
  vm.runInNewContext(compiled.outputText, sandbox)
  return sandbox.module.exports
}

test("localizes realtime ticket assignment notification to English", async () => {
  const config = await loadModule("../i18n/config.ts")
  const messages = await loadModule("../i18n/messages.ts", {
    "@/i18n/config": config,
    "@/messages/en-US.json": JSON.parse(await readFile(new URL("../messages/en-US.json", import.meta.url), "utf8")),
    "@/messages/zh-CN.json": JSON.parse(await readFile(new URL("../messages/zh-CN.json", import.meta.url), "utf8")),
  })
  const { localizeNotificationItem } = await loadModule("./notification-i18n.ts", {
    "@/i18n/config": config,
    "@/i18n/messages": messages,
  })

  const result = localizeNotificationItem(
    {
      id: 1,
      recipientUserId: 2,
      title: "\u5de5\u5355\u6307\u6d3e\u63d0\u9192",
      content: "\u5de5\u5355 TK-100 \u5df2\u6307\u6d3e\u7ed9\u4f60\nCannot sign in\n\u6307\u6d3e\u539f\u56e0: urgent",
      notificationType: "ticket_assigned",
      bizType: "ticket",
      bizId: 100,
      actionUrl: "/dashboard/tickets?ticketId=100",
    },
    "en-US"
  )

  assert.equal(result.title, "Ticket assigned")
  assert.equal(
    result.content,
    "Ticket TK-100 has been assigned to you.\nCannot sign in\nAssignment reason: urgent"
  )
})
