import { createClient } from './http'

export type AuthUser = {
  id: string
  name: string
  role: string
}

type AuthResponse = {
  account: AuthUser
  token: string
}

const client = createClient(15_000)

export async function login(passphrase: string): Promise<AuthResponse> {
  return (await client.post<AuthResponse>('/auth/login', { passphrase })).data
}

export async function fetchMe(): Promise<AuthUser> {
  return (await client.get<AuthUser>('/auth/me')).data
}

export async function logout(): Promise<void> {
  await client.post('/auth/logout')
}

export async function changePassphrase(oldPassphrase: string, newPassphrase: string): Promise<void> {
  await client.post('/auth/change-passphrase', {
    old_passphrase: oldPassphrase,
    new_passphrase: newPassphrase,
  })
}
