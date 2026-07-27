import { createClient } from './http'
import type { AIConfigView, AIConfigUpdate } from './settings-api'

export type Account = {
  id: string
  name: string
  role: string
}

export type CreateAccountBody = {
  name: string
  role: string
  passphrase: string
}

export type UpdateAccountBody = {
  name?: string
  role?: string
  passphrase?: string
}

const client = createClient(15_000)

export async function listAccounts(): Promise<Account[]> {
  return (await client.get<{ accounts: Account[] }>('/accounts')).data.accounts
}

export async function createAccount(body: CreateAccountBody): Promise<Account> {
  return (await client.post<Account>('/accounts', body)).data
}

export async function updateAccount(id: string, body: UpdateAccountBody): Promise<void> {
  await client.patch(`/accounts/${id}`, body)
}

export async function deleteAccount(id: string): Promise<void> {
  await client.delete(`/accounts/${id}`)
}

export async function getAccountAIConfig(id: string): Promise<AIConfigView> {
  return (await client.get<AIConfigView>(`/accounts/${id}/ai-config`)).data
}

export async function updateAccountAIConfig(id: string, body: AIConfigUpdate): Promise<void> {
  await client.put(`/accounts/${id}/ai-config`, body)
}

export type AIConfigTestResult = { ok: boolean; model: string; reply: string }

/** Admin-only: run one tiny completion with the account's stored AI config. */
export async function testAccountAIConfig(id: string): Promise<AIConfigTestResult> {
  return (await client.post<AIConfigTestResult>(`/accounts/${id}/ai-config/test`)).data
}
