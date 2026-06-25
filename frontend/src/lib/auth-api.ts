import { createClient } from './http'

export type AuthUser = {
  id: string
  username: string
  role: string
}

type AuthResponse = {
  user: AuthUser
  token: string
}

const client = createClient(15_000)

export async function login(username: string, password: string): Promise<AuthResponse> {
  return (await client.post<AuthResponse>('/auth/login', { username, password })).data
}

export async function fetchMe(): Promise<AuthUser> {
  return (await client.get<AuthUser>('/auth/me')).data
}

export async function logout(): Promise<void> {
  await client.post('/auth/logout')
}
