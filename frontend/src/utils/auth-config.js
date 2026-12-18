// 公开的登录方式配置：GET /api/auth/config。请求失败时按「未启用 passkey」处理，
// 保证旧后端或网络异常下登录页仍可用。
const DEFAULT = { passkeyEnabled: false, oidcEnabled: false, localLogin: 'true', oidcButtonText: '', localDevices: true }

export async function fetchAuthConfig() {
  try {
    const resp = await fetch('/api/auth/config', { credentials: 'include' })
    if (!resp.ok) return DEFAULT
    const data = await resp.json()
    return {
      passkeyEnabled: !!data.passkeyEnabled,
      oidcEnabled: !!data.oidcEnabled,
      localLogin: data.localLogin || 'true',
      oidcButtonText: data.oidcButtonText || '',
      localDevices: data.localDevices !== false
    }
  } catch {
    return DEFAULT
  }
}
