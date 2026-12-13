import assert from 'node:assert/strict'
import { randomUUID } from 'node:crypto'
import { setTimeout as wait } from 'node:timers/promises'
export const requestID = randomUUID

const port = Number(process.argv[2])
if (!Number.isInteger(port) || port < 1 || port > 65535) throw new Error('请指定本地测试服务端口')
const api = `http://127.0.0.1:${port}/api`
const now = new Date(Date.now() + 8 * 3600_000)
export const today = now.toISOString().slice(0, 10)
export const month = today.slice(0, 7)
export const later = (days) => new Date(+now + days * 86400_000).toISOString().slice(0, 10)

function client(token) {
  return async function send(path, method = 'GET', body, expectedCode = 0, retries = 2) {
    const response = await fetch(api + path, {
      method,
      redirect: 'error',
      headers: {
        'Content-Type': 'application/json',
        ...(token ? { Authorization: 'Bearer ' + token } : {}),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
    if (response.status === 429 && retries > 0) {
      await wait(10500)
      return send(path, method, body, expectedCode, retries - 1)
    }
    const result = await response.json()
    assert.equal(result.code, expectedCode, `${method} ${path} · ${result.code} ${result.message}`)
    return result.data
  }
}

const sessions = []
export async function login(name) {
  const result = await client()('/auth/password-login', 'POST', {
    email: name + '@rent-demo.test',
    password: 'RentDemo2026!',
  })
  const request = client(result.access_token)
  sessions.push(request)
  return { request, id: result.account.ID }
}

export async function logout() {
  await Promise.all(sessions.map((request) => request('/auth/session', 'DELETE')))
}

export function monthDay(offset, day = 1) {
  return new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + offset, day))
    .toISOString()
    .slice(0, 10)
}

export async function read(request, slot, readings, options = {}) {
  const path = '/rooms/' + slot.room_id + '/meter-readings'
  const input = {
    tenant_id: slot.tenant_id,
    scheduled_date: slot.scheduled_date,
    kind: slot.kind,
    revision: slot.revision,
    readings,
    ...options,
  }
  const preview = await request(path + '/preview', 'POST', input)
  const result = await request(path, 'PUT', {
    ...input,
    preview_hash: preview.preview_hash,
    request_id: requestID(),
  })
  return { preview, result }
}

export function selection(row) {
  return {
    room_id: row.room_id,
    tenant_id: row.tenant_id,
    scheduled_date: row.scheduled_date,
    preview_hash: row.preview_hash,
    fee_kind: row.fee_kind,
  }
}
