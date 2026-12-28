// API client. The key of this run comes from a one-time code in the address
// and stays in this tab only.
const KEY = 'shipcase-token'

export class ApiError extends Error {
  constructor(status, body) {
    super(body?.message || (status ? `HTTP ${status}` : 'Shipcase isn’t running any more'))
    this.code = body?.error || (status ? 'failed' : 'offline')
  }
}

export async function signIn() {
  const m = location.hash.match(/^#code=([0-9a-f]+)/)
  if (!m) return
  history.replaceState(null, '', location.pathname)
  try {
    sessionStorage.setItem(KEY, (await api('/session', { method: 'POST', body: { code: m[1] } })).token)
  } catch (e) {
    if (!sessionStorage.getItem(KEY)) throw e // else this tab has a key from before
  }
}

async function request(path, { method = 'GET', body } = {}) {
  let res
  try {
    res = await fetch('/api' + path, { method, headers: { 'X-Shipcase-Token': sessionStorage.getItem(KEY) || '', ...(body && { 'Content-Type': 'application/json' }) }, body: body && JSON.stringify(body) })
  } catch {
    throw new ApiError(0)
  }
  if (!res.ok) throw new ApiError(res.status, await res.json().catch(() => null))
  return res
}

export const api = async (path, init) => (await request(path, init)).json()
export const picture = async (path) => URL.createObjectURL(await (await request('/picture?path=' + encodeURIComponent(path))).blob())
