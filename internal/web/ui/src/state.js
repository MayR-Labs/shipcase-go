// What the page knows, and what changes it. S is one object; draw() shows it.
import { api, picture } from './api.js'

export const S = { info: null, form: null, saved: '', checked: null, page: 'app', dialog: null, toast: null, busy: false, offline: false, stale: false, done: false, error: null, icon: null, ci: null, builds: null, starting: false }
let paint = () => {}
export const onDraw = (f) => { paint = f }
export const draw = () => paint()

let ids = 0
export const envRow = (k = '', v = '') => ({ id: ++ids, k, v })

// The form is the file with every option in it, so that no input is undefined
const fill = (c) => ({
  framework: '', version: '', nodeVersion: '', buildCommand: '', dist: '', out: '', ...c,
  electron: { version: '', ...c.electron }, mac: { signIdentity: '', notaryProfile: '', ...c.mac }, ignoreNative: c.ignoreNative || [],
  env: Object.entries(c.env).map(([k, v]) => envRow(k, v)),
})

export const toConfig = (f = S.form) => ({ ...f, env: Object.fromEntries(f.env.filter((r) => r.k.trim() || r.v).map((r) => [r.k.trim(), r.v])) })
const print = () => JSON.stringify([toConfig(), S.form.env.filter((r) => r.k || r.v).map((r) => r.k), S.newIcon?.data.length || 0])
export const dirty = () => !!S.form && print() !== S.saved

export async function load() {
  try {
    S.info = await api('/state')
    S.form = fill(S.info.config)
    S.newIcon = null
    S.saved = print()
    S.stale = S.offline = false
    S.error = null
    showIcon()
    await check()
  } catch (e) { S.error = e }
  draw()
}

async function showIcon() {
  const path = S.form.icon
  S.icon = null
  if (path) try { S.icon = await picture(path) } catch { /* the check says what is wrong with it */ }
  if (S.form.icon === path) draw()
}

// set changes an option, such as set('mac.id', 'com.example.shop')
export function set(option, value) {
  const [a, b] = option.split('.')
  if (b) S.form = { ...S.form, [a]: { ...S.form[a], [b]: value } }
  else S.form = { ...S.form, [a]: value }
  if (option === 'bytecode' && value) S.form.includeNode = true // it only works with that
  if (option === 'includeNode' && !value) S.form.bytecode = false
  if (option === 'icon') { S.newIcon = null; showIcon() }
  later()
  draw()
}

export function setIcon(icon) {
  S.newIcon = icon
  later()
  draw()
}

let timer, asked = 0
const later = () => { clearTimeout(timer); timer = setTimeout(() => check().catch(failed), 180) }

export async function check() {
  clearTimeout(timer)
  const n = ++asked
  const answer = await api('/check', { method: 'POST', body: { config: toConfig(), newIcon: !!S.newIcon } })
  if (n !== asked) return
  // The file can't have a name twice, so only the page can see this
  const names = S.form.env.map((r) => r.k.trim()), twice = names.find((k, i) => k && names.indexOf(k) !== i)
  if (twice) answer.problems.push({ option: 'env', message: `${twice} is there twice` })
  S.checked = answer
  S.offline = false
  draw()
}

export const problem = (option) => S.checked?.problems.find((p) => p.option === option)?.message

function failed(e) {
  if (e.code === 'offline') S.offline = true
  else say(e.message, true)
  draw()
}

export async function save(force) {
  if (S.busy) return false
  S.busy = true
  draw()
  try {
    await check()
    if (S.checked.problems.length) {
      showProblem()
      return false
    }
    const sent = S.form, sentIcon = S.newIcon
    const got = await api('/config', { method: 'PUT', body: { config: toConfig(sent), revision: force ? '' : S.info.revision, icon: sentIcon?.data } })
    S.info.revision = got.revision
    const typed = S.form !== sent && S.form // while it was saving
    if (S.newIcon === sentIcon) { if (sentIcon) S.icon = sentIcon.url; S.newIcon = null }
    S.form = { ...sent, icon: got.icon }
    S.saved = print()
    if (typed) S.form = { ...typed, icon: got.icon }
    S.stale = false
    later()
    say(`Saved in ${S.info.file}`)
    return true
  } catch (e) {
    if (e.code === 'changed') S.dialog = { kind: 'changed' }
    else failed(e)
    return false
  } finally {
    S.busy = false
    draw()
  }
}

export async function finish() {
  if (dirty() && !(await save())) return
  try {
    await api('/finish', { method: 'POST', body: {} })
    S.done = true
    draw()
  } catch (e) { failed(e) }
}

// Someone may have changed the file in an editor, or stopped Shipcase
export async function look() {
  if (!S.form || S.done || S.busy || S.dialog) return
  if (S.page === 'github') loadCI() // they may have committed
  try {
    const { revision } = await api('/revision')
    S.offline = false
    if (revision !== S.info.revision) {
      if (dirty()) S.stale = true
      else { await load(); say(`${S.info.file} was changed, so this shows what it says now`) }
    }
    draw()
  } catch (e) { failed(e) }
}

const pageOf = {
  name: 'app', title: 'app', icon: 'app', version: 'app', framework: 'app', targets: 'systems', includeNode: 'systems', nodeVersion: 'systems', bytecode: 'systems', window: 'window', open: 'window', electron: 'window',
  mac: 'give', windows: 'give', linux: 'give', env: 'env', envFile: 'env', host: 'env', port: 'env', persist: 'files', include: 'files', exclude: 'files', ignoreNative: 'files', buildCommand: 'build', dist: 'build', out: 'build',
}
export const problemsOn = (page) => S.checked?.problems.filter((p) => pageOf[p.option.split('.')[0]] === page).length || 0

export function showProblem() {
  const p = S.checked.problems[0]
  go(pageOf[p.option.split('.')[0]] || S.page)
  requestAnimationFrame(() => {
    const at = document.querySelector('.wrong')
    at?.scrollIntoView({ block: 'center' })
    at?.querySelector('input, select, button')?.focus({ preventScroll: true })
  })
}

export function go(page) {
  S.page = page
  S.side = false
  draw()
  if (page === 'github') loadCI()
  document.getElementById('page')?.scrollTo(0, 0)
}

// The builds on GitHub. What git knows is there at once, and GitHub's answer
// comes later.
let again, turn = 0
export async function loadCI() {
  clearTimeout(again)
  const n = ++turn
  try {
    const ci = await api('/ci')
    if (n !== turn) return
    S.ci = ci
    S.offline = false
    draw()
    if (ci.problem) return
    const builds = await api('/ci/builds')
    if (n !== turn) return
    S.builds = builds
    draw()
    const busy = builds.builds.some((b) => ['waiting', 'building'].includes(b.state))
    if (busy && builds.signedIn) again = setTimeout(() => S.page === 'github' && !document.hidden && !S.done && loadCI(), 20000)
  } catch (e) { if (n === turn) failed(e) }
}

async function send(path, body, done) {
  if (S.starting) return
  S.starting = true
  draw()
  try {
    done(await api(path, { method: 'POST', body }))
  } catch (e) { failed(e) } finally {
    S.starting = false
    loadCI()
  }
}
export const setUpCI = (each) => send('/ci/setup', { each }, () => say(`Wrote ${S.ci.file}. Commit it next`))
export const startBuild = (again) => send('/ci/build', { commit: S.ci.commit, again }, ({ tag }) => say(`Pushed ${tag}. GitHub builds the app now`))

export const open = (dialog) => { S.dialog = dialog; draw() }
export const shut = () => { S.dialog = null; draw() }

let hide
export function say(text, bad) {
  S.toast = { text, bad }
  draw()
  clearTimeout(hide)
  hide = setTimeout(() => { S.toast = null; draw() }, bad ? 9000 : 3500)
}
