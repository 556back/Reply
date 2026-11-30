const PERMISSION_ACTION_LABELS: Record<string, string> = {
  view: "View",
  create: "Create",
  update: "Update",
  delete: "Delete",
  assignRole: "Assign roles to",
  assignPermission: "Assign permissions to",
  sync: "Sync",
  revoke: "Revoke",
  assign: "Assign",
  claim: "Claim",
  transfer: "Transfer",
  close: "Close",
  send: "Send",
  tag: "Manage tags for",
  handover: "Handle handoffs for",
  recycle: "Recycle",
  linkCustomer: "Link customers to",
  changeStatus: "Change status for",
  progress: "Update progress for",
  resetUserTokenSecret: "Reset user token secret for",
  updateStatus: "Update status for",
  config: "Configure service rules for",
  batchGenerate: "Batch generate",
  call: "Call",
}

const PERMISSION_RESOURCE_LABELS: Record<string, { singular: string; plural: string }> = {
  user: { singular: "user", plural: "users" },
  role: { singular: "role", plural: "roles" },
  permission: { singular: "permission", plural: "permissions" },
  session: { singular: "session", plural: "sessions" },
  conversation: { singular: "conversation", plural: "conversations" },
  ticket: { singular: "ticket", plural: "tickets" },
  notification: { singular: "notification", plural: "notifications" },
  quickReply: { singular: "quick reply", plural: "quick replies" },
  tag: { singular: "tag", plural: "tags" },
  company: { singular: "company", plural: "companies" },
  channel: { singular: "channel", plural: "channels" },
  wxworkOutbox: { singular: "WeCom outbox record", plural: "WeCom outbox records" },
  customer: { singular: "customer", plural: "customers" },
  agent: { singular: "agent", plural: "agents" },
  agentTeam: { singular: "agent team", plural: "agent teams" },
  agentTeamSchedule: { singular: "agent team schedule", plural: "agent team schedules" },
  asset: { singular: "file asset", plural: "file assets" },
  aiAgent: { singular: "AI Agent", plural: "AI Agents" },
  aiConfig: { singular: "AI configuration", plural: "AI configurations" },
  knowledgeBase: { singular: "knowledge base", plural: "knowledge bases" },
  knowledgeDocument: { singular: "knowledge document", plural: "knowledge documents" },
  knowledgeFAQ: { singular: "knowledge FAQ", plural: "knowledge FAQs" },
  skillDefinition: { singular: "Skill definition", plural: "Skill definitions" },
  mcp: { singular: "MCP tool", plural: "MCP tools" },
}

const PERMISSION_NAME_OVERRIDES: Record<string, string> = {
  "user.assignRole": "Assign user roles",
  "role.assignPermission": "Assign role permissions",
  "session.revoke": "Revoke sessions",
  "conversation.send": "Send conversation messages",
  "conversation.linkCustomer": "Link conversation customer",
  "ticket.changeStatus": "Change ticket status",
  "ticket.progress": "Update ticket progress",
  "channel.resetUserTokenSecret": "Reset channel user token secret",
  "agent.config": "Configure agent service rules",
  "agentTeamSchedule.batchGenerate": "Batch generate agent team schedules",
  "wxworkOutbox.update": "Handle WeCom outbox records",
  "mcp.view": "View MCP debug information",
  "mcp.call": "Call MCP tools",
}

const CHINESE_RESOURCES: Record<string, string> = {
  default: "其他权限",
  user: "用户",
  role: "角色",
  permission: "权限",
  session: "登录会话",
  conversation: "接待会话",
  ticket: "工单",
  notification: "通知",
  quickReply: "快捷回复",
  tag: "标签",
  company: "企业",
  channel: "渠道",
  wxworkOutbox: "企业微信发送记录",
  customer: "客户",
  agent: "运维人员",
  agentTeam: "运维组",
  agentTeamSchedule: "运维组排班",
  asset: "文件资源",
  aiAgent: "智能体",
  aiConfig: "模型配置",
  knowledgeBase: "知识库",
  knowledgeDocument: "知识文档",
  knowledgeFAQ: "常见问题",
  skillDefinition: "技能定义",
  mcp: "MCP 工具",
}

const CHINESE_ACTIONS: Record<string, string> = {
  view: "查看",
  create: "创建",
  update: "更新",
  delete: "删除",
  sync: "同步",
  revoke: "撤销",
  assign: "分配",
  claim: "领取",
  transfer: "转接",
  close: "关闭",
  handover: "处理交接",
  recycle: "回收",
  batchGenerate: "批量生成",
  call: "调用",
}

const CHINESE_PERMISSION_NAMES: Record<string, string> = {
  "user.assignRole": "分配用户角色",
  "role.assignPermission": "分配角色权限",
  "conversation.send": "发送会话消息",
  "conversation.tag": "管理会话标签",
  "conversation.handover": "处理会话交接",
  "conversation.linkCustomer": "关联会话客户",
  "ticket.changeStatus": "更改工单状态",
  "ticket.progress": "更新工单进度",
  "channel.resetUserTokenSecret": "重置渠道用户令牌密钥",
  "wxworkOutbox.update": "处理企业微信发送记录",
  "agent.updateStatus": "更新运维人员状态",
  "agent.config": "配置运维服务规则",
  "mcp.view": "查看 MCP 调试信息",
}

export function getPermissionDisplayName(
  code: string | undefined,
  fallbackName: string,
  locale: string
) {
  const normalizedCode = code?.trim() ?? ""
  const [resourceKey, actionKey, extra] = normalizedCode.split(".")
  if (extra !== undefined) return fallbackName
  if (locale === "zh-CN") {
    const action = CHINESE_ACTIONS[actionKey]
    const resource = CHINESE_RESOURCES[resourceKey]
    return CHINESE_PERMISSION_NAMES[normalizedCode] ||
      (action && resource ? `${action}${resource}` : fallbackName)
  }
  const override = PERMISSION_NAME_OVERRIDES[normalizedCode]
  if (override) {
    return override
  }
  const resource = PERMISSION_RESOURCE_LABELS[resourceKey]
  const action = PERMISSION_ACTION_LABELS[actionKey]
  if (!resource || !action) {
    return fallbackName
  }
  return `${action} ${resource.plural}`
}

export function getPermissionGroupName(groupName: string | undefined, locale: string) {
  const normalizedGroupName = groupName?.trim() || "default"
  if (locale === "zh-CN") return CHINESE_RESOURCES[normalizedGroupName] || normalizedGroupName
  if (normalizedGroupName === "default") return "Other permissions"
  const resource = PERMISSION_RESOURCE_LABELS[normalizedGroupName]
  if (!resource) {
    return normalizedGroupName
  }
  return sentenceCase(resource.plural)
}

function sentenceCase(value: string) {
  if (value === "AI Agents" || value === "MCP tools") {
    return value
  }
  return value.charAt(0).toUpperCase() + value.slice(1)
}
