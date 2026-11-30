const english = new URLSearchParams(location.search).get("lang") === "en-US"
const supportButton = document.querySelector("#support")
const supportStatus = document.querySelector("#support-status")

if (english) {
  document.documentElement.lang = "en-US"
  document.title = "Order details · Northbank Store"
  for (const element of document.querySelectorAll("[data-en]")) {
    element.textContent = element.dataset.en
  }
  const language = document.querySelector("#language")
  language.href = "/"
  language.lang = "zh-CN"
  language.hreflang = "zh-CN"
  language.textContent = "简体中文"
}

const labels = english ? {
  open: "Ask about this order",
  connecting: "Connecting to support…",
  opening: "Opening chat…",
  retry: "Retry connection",
  unavailable: "Could not load Reply chat. Check that the Reply service is running, then retry.",
  tokenFailed: "Could not verify your session. Refresh this page, then open chat again.",
} : {
  open: "咨询这笔订单",
  connecting: "正在连接客服…",
  opening: "正在打开会话…",
  retry: "重试连接客服",
  unavailable: "客服组件加载失败。确认 Reply 服务已启动后重试。",
  tokenFailed: "无法验证当前会话。请刷新页面，再打开客服。",
}

function showStatus(message = "") {
  supportStatus.textContent = message
  supportStatus.hidden = !message
}

async function getJson(url) {
  const response = await fetch(url, { cache: "no-store", signal: AbortSignal.timeout(8000) })
  if (!response.ok) throw new Error(`HTTP ${response.status}`)
  return response.json()
}

async function getUserToken() {
  showStatus()
  try {
    return (await getJson("/api/reply/widget-token")).userToken
  } catch (error) {
    showStatus(labels.tokenFailed)
    throw error
  }
}

async function loadWidget() {
  supportButton.disabled = true
  supportButton.textContent = labels.connecting
  showStatus()
  try {
    const { baseUrl, channelId } = await getJson("/api/reply/config")
    window.ReplyAgentConfig = { baseUrl, channelId, getUserToken }

    const script = document.createElement("script")
    script.src = `${baseUrl}/sdk/reply-agent-sdk.min.js`
    try {
      await new Promise((resolve, reject) => {
        const timeout = setTimeout(reject, 8000)
        script.onload = () => { clearTimeout(timeout); resolve() }
        script.onerror = () => { clearTimeout(timeout); reject() }
        document.head.append(script)
      })
      if (!window.ReplyAgentWidget) throw new Error("Reply SDK did not initialize")
    } catch (error) {
      script.remove()
      throw error
    }
    supportButton.textContent = labels.open
  } catch {
    showStatus(labels.unavailable)
    supportButton.textContent = labels.retry
  } finally {
    supportButton.disabled = false
  }
}

supportButton.addEventListener("click", async () => {
  if (!window.ReplyAgentWidget) {
    await loadWidget()
    return
  }

  supportButton.disabled = true
  supportButton.textContent = labels.opening
  try {
    await window.ReplyAgentWidget.open()
  } finally {
    supportButton.disabled = false
    supportButton.textContent = labels.open
  }
})

void loadWidget()
