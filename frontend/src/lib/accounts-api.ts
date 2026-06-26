import { createClient } from './http'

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
