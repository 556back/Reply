# 北岸商店订单页接入 Reply

这是一个独立的单页业务系统。它在 `http://127.0.0.1:3000` 展示模拟订单 `NB-10038`，使用 `http://127.0.0.1:8083` 的 Reply Web SDK。订单数据固定，业务服务端为每个浏览器建立演示会话并签发客服身份。会话存于内存，重启业务服务会分配新的演示顾客。

## 本机快速启动

当前工作区已配置北岸商店的 Web 渠道、FAQ、售后组和演示坐席。以下命令在 Windows PowerShell 中运行。

1. 切到 Reply 仓库根目录。若 [Reply 健康检查](http://127.0.0.1:8083/api/health) 无法访问，先运行 `.\start-reply.cmd`，等服务启动后保留窗口。脚本也会启动本机现有的 `reply-mysql` 和 `reply-qdrant` 容器。
2. 在另一个 PowerShell 窗口切到同一目录，运行下列命令。脚本用当前 Windows 账号读取此前保存的渠道配置和加密密钥，并在后台启动 Node.js。换账号或换工作区时，使用下方的手动启动命令。

   ```powershell
   Set-Location 'D:\projects\java\znkf\Reply'
   .\dist\order-widget-demo-runtime\start-store.ps1
   ```

3. 打开 [北岸商店订单详情](http://127.0.0.1:3000/)，点击「咨询这笔订单」。如果页面已可访问，直接使用即可。启动日志保存在 `dist/order-widget-demo-runtime/store.out.log` 和 `store.err.log`。

脚本输出的 `Id` 是订单服务的进程 ID。需要关闭时，确认该进程仍为订单服务后，运行 `Stop-Process -Id <订单服务进程ID>`。在前台手动启动时，用 `Ctrl+C` 停止。

## 在 Reply 配置新环境

1. 在「AI模型」启用可用的对话模型和向量模型，并用「测试」检查连通性。
2. 创建 FAQ 知识库「北岸商店售后 FAQ」，添加下表的三条 FAQ。在知识库详情的「版本」页选择「发布草稿」，等待版本显示为「线上版本」。
3. 创建默认客服角色 `cs_user` 的用户。在「人工客服」建立客服档案并加入「北岸售后组」，在「客服组排班」安排覆盖当前时间的班次。要体验自动分配，把客服设为空闲并启用自动接待。旧版 Reply 可以给演示账号补充查看、发送和关闭会话权限（`conversation.view`、`conversation.send`、`conversation.close`）。
4. 创建「北岸售后助手」，选择「AI 优先」，绑定对话模型、FAQ 知识库和售后组，保存后发布 Agent。
5. 在「接入渠道」创建「北岸商店 Web」，绑定已发布的 Agent，启用「仅允许已登录的业务用户」，保存后取得渠道 ID 和渠道签名密钥。把业务站点的 Origin 加入 Reply 的 `server.cors.allowedOrigins`。本机示例使用 `http://127.0.0.1:3000`。

| FAQ | 模拟政策 |
| --- | --- |
| 签收后几天内可以退货？ | 签收后 7 天内申请，商品及配件齐全且不影响二次销售。退回时附上订单号。 |
| 退款多久能到账？ | 仓库收到并验收后，3–5 个工作日内原路退款，到账时间以支付渠道为准。 |
| 怎么申请电子发票？ | 签收后联系在线客服，提供订单号、发票抬头和收件邮箱。核实后 2 个工作日内发送。 |

## 手动启动订单页

在 Reply 仓库根目录使用 PowerShell 和 Node.js。渠道签名密钥通过安全输入读取，放在业务服务端的进程环境中。

```powershell
$env:REPLY_BASE_URL = 'http://127.0.0.1:8083'
$env:PORT = '3000'
$env:REPLY_CHANNEL_ID = Read-Host 'Reply Web 渠道 ID'
$replySecret = Read-Host 'Reply 渠道签名密钥' -AsSecureString
$env:REPLY_WIDGET_SECRET = [pscredential]::new('reply', $replySecret).GetNetworkCredential().Password
try {
    node examples/order-support/server.mjs
} finally {
    Remove-Item Env:REPLY_WIDGET_SECRET
}
```

打开 [北岸商店订单详情](http://127.0.0.1:3000/)。点击右下角 `Reply` 或「咨询这笔订单」打开同一个聊天窗。

## 接入实际业务系统

在 Reply 后台打开 Web 渠道，复制「嵌入式接入代码」。公开官网可采用匿名访客方式，已有登录的业务系统可启用签名接入，将客服会话关联到稳定的业务用户 ID。

```html
<script>
  window.ReplyAgentConfig = {
    channelId: "你的渠道 ID",
    async getUserToken() {
      const response = await fetch("/api/reply/widget-token", { cache: "no-store" });
      if (!response.ok) throw new Error("无法获取客服身份");
      return (await response.json()).userToken;
    }
  };
</script>
<script async src="https://reply.example.com/sdk/reply-agent-sdk.min.js"></script>
```

业务后端实现 `GET /api/reply/widget-token`，从现有登录会话获取客户 ID 和显示名，用对应渠道密钥签发 HS256 JWT，返回 `{ "userToken": "…" }`。JWT 包含 `userId`、`name`、`aud`（Web 渠道 ID）和 `exp`（Unix 秒时间戳）。示例有效期为 5 分钟。签名密钥留在业务后端，浏览器获取短时令牌。未登录时返回 HTTP 401。

登录退出或同页切换账号时先调用 `window.ReplyAgentWidget.destroy()`，再用当前账号的令牌回调重新 `mount(config)`。签名直达链接请用 SDK 的 `getChatUrl()`。签发的链接包含 60 秒有效、只能使用一次的片段兑换码，业务 JWT 通过请求头传递。旧的 `?userToken=` 链接需要重新生成。

Web 渠道的签名密钥通过渠道管理中的轮换操作获取。轮换返回新密钥和 `keyId`，建议发送方把该值作为 JWT 的 `kid`。上一把密钥默认可用 10 分钟，便于发送方滚动更新或回退。怀疑旧密钥泄露时，可调用轮换接口并传入 `revokePrevious: true`，立即停止旧密钥签发的 JWT 兑换。

SDK 负责挂载浮窗、交换 Reply 顾客会话并收发消息。若业务页有自己的咨询按钮，可在 SDK 加载后调用 `window.ReplyAgentWidget.open()`。订单详情由业务页展示。本示例接入顾客身份，客服可在聊天中向顾客核实订单号。涉及查单、改址或发起退款时，需要单独提供受业务系统授权校验的查询或操作接口。

## 手工验证

1. 打开浮窗，发送「签收后几天内可以退货？」。确认回答包含「7 天」，并显示「回答依据」。可用上表的另外两条问题验证退款和发票回答。
2. 使用在班客服账号登录 [Reply 客服工作台](http://127.0.0.1:8083/workbench/)，在顾客窗点击「转人工」。检查客服工作台出现该顾客的会话，从工作台回复，再从顾客窗发一条消息验证双向更新。
3. 在同一浏览器刷新订单页，重新打开浮窗，确认能看到刚才的聊天记录。
