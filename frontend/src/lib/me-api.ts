import { createClient } from './http'

export type MyAIModel = { provider: string; model_label: string; ready: boolean }

const client = createClient(15_000)

export async function getMyAIModel(): Promise<MyAIModel> {
  return (await client.get<MyAIModel>('/me/ai-model')).data
}
