const SEEDED_ROLE_LABELS: Record<string, string> = {
  super_admin: "Super admin",
  admin: "Admin",
  cs_team_leader: "Support team lead",
  cs_user: "Support agent",
}

const CHINESE_ROLE_LABELS: Record<string, string> = {
  super_admin: "超级管理员",
  admin: "管理员",
  cs_team_leader: "运维组组长",
  cs_user: "普通运维人员",
}

export function getRoleDisplayName(
  code: string | undefined,
  fallbackName: string,
  locale: string
) {
  const labels = locale === "zh-CN" ? CHINESE_ROLE_LABELS : SEEDED_ROLE_LABELS
  const label = labels[code?.trim() ?? ""]
  return label || fallbackName
}
