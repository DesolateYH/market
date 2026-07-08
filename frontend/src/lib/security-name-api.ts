import { createClient } from './http'

const client = createClient(10_000)

// 录入持仓时实时回显中文名；后端解析不到时返回空字符串。
export async function resolveSecurityName(code: string): Promise<string> {
  const { data } = await client.get<{ name: string }>('/securities/resolve-name', { params: { code } })
  return data.name ?? ''
}
