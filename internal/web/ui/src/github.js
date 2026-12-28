// The page for builds on GitHub: set them up, start one, and see what came of it
import { html, sentence } from './lib.js'
import { S, open, shut, loadCI, setUpCI, startBuild, dirty } from './state.js'
import { B, Pill, Note, Card, Dialog, Switch } from './ui.js'
import { Head } from './pages.js'

const Out = ({ href, children }) => html`<a href=${href} target="_blank" rel="noreferrer">${children}</a>`
const states = {
  local: ['', 'Not pushed'], waiting: ['on', 'Waiting'], building: ['on', 'Building'], failed: ['bad', 'Failed'], cancelled: ['', 'Cancelled'], released: ['ok', 'Released'], gone: ['', 'Release deleted'], unknown: ['', 'Pushed'],
}
const when = (t) => new Date(t).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })
const and = (names) => new Intl.ListFormat('en').format(names)

// built is the build of the commit that is checked out
const built = () => S.builds?.builds.find((b) => b.tag === S.ci.tag)

export const setUpDialog = ({ each }) => html`<${Dialog} title=${`Replace ${S.ci.file}?`} foot=${html`<${B} onClick=${shut}>Keep it<//><${B} primary onClick=${() => { shut(); setUpCI(each) }}>Replace<//>`}>
  <p>It differs from what Shipcase makes now, because of a newer Shipcase, other options, or changes of your own. Your own changes will be gone.</p><//>`

export const startDialog = ({ again }) => html`<${Dialog} title=${again ? 'Build this commit again?' : 'Start a build?'} foot=${html`<${B} onClick=${shut}>Cancel<//><${B} primary onClick=${() => { shut(); startBuild(again) }}>Push and build<//>`}>
  <p>This puts a tag on <strong>${S.ci.subject}</strong> (<code>${S.ci.commit.slice(0, 7)}</code>) and pushes it to <${Out} href=${S.ci.page}>${S.ci.page.replace('https://github.com/', '')}<//>. GitHub then builds the app for ${and(S.ci.systems)}, and makes a release.</p>
  <p class="muted">In a public repository, everybody can download the release.</p><//>`

function SetUp() {
  const c = S.ci, write = (each) => (c.workflow === 'none' || (c.workflow === 'same') ? setUpCI(each) : open({ kind: 'setup', each }))
  const notes = [
    c.envFiles.length > 0 && html`<li>${and(c.envFiles)} ${c.envFiles.length === 1 ? 'is' : 'are'} not in git, so GitHub doesn’t have ${c.envFiles.length === 1 ? 'it' : 'them'}. If the build needs settings from there, put those lines in a secret named <code>SHIPCASE_ENV</code>.</li>`,
    c.sign && html`<li>To sign the app for Macs, add ${and(['MAC_CERTIFICATE', 'MAC_CERTIFICATE_PASSWORD', ...(c.notary ? ['APPLE_ID', 'APPLE_TEAM_ID', 'APPLE_APP_PASSWORD'] : [])])}.</li>`,
  ].filter(Boolean)
  return html`<${Card} title="Workflow" text=${c.workflow === 'none' ? 'Tells GitHub how to build the app. Shipcase makes it for you.' : html`<span class="mono wrap">${c.file}</span>`} side=${c.workflow === 'none' ? html`<${B} primary disabled=${S.starting} onClick=${() => write(false)}>Set up<//>` : c.workflow === 'same' ? html`<${Pill} kind="ok">Set up<//>` : html`<${B} small disabled=${S.starting} onClick=${() => write(c.each)}>Renew<//>`}>
    ${c.workflow === 'differs' && html`<div class="in-card"><${Note}>This file differs from what Shipcase makes now. It may still work. Renew it if you changed the systems, the signing or the package manager.<//></div>`}
    ${c.workflow !== 'none' && html`<div class="row"><div class="what"><strong>A computer of its own for each system</strong><p>For packages such as better-sqlite3, which npm doesn’t have for every system. It takes more of your minutes.</p></div><div class="how"><${Switch} label="A computer of its own for each system" on=${c.each} onChange=${write} disabled=${S.starting} /></div></div>`}
    ${c.noLock && html`<div class="in-card"><${Note} kind="warn">The project has no lock file, so GitHub may get newer packages than you have. Commit one.<//></div>`}
    ${notes.length > 0 && html`<div class="in-card"><p class="small muted">Secrets that this app may need. <${Out} href=${c.page + '/settings/secrets/actions'}>Add them on GitHub<//></p><ul class="steps small" style=${{ listStyle: 'disc' }}>${notes}</ul></div>`}<//>`
}

function Start() {
  const c = S.ci, b = built(), changes = c.changes.length
  if (c.workflow === 'none') return null
  const pushed = b && b.state !== 'local', ready = !c.blocked && !changes && !dirty() && !S.starting && (!c.tag || !!b)
  return html`<${Card} title="Start a build" text="GitHub builds your last commit, and makes a release with the programs." side=${html`<${B} primary=${!pushed} disabled=${!ready} onClick=${() => open({ kind: 'start', again: !!pushed })}>${S.starting ? 'Pushing…' : pushed ? 'Build again' : 'Start a build'}<//>`}>
    <div class="in-card">
      ${c.commit && html`<div class="commit"><code>${c.commit.slice(0, 7)}</code><span class="wrap">${c.subject}</span>${pushed && html`<${Pill}>Built already<//>`}</div>`}
      ${c.systems.length > 0 && html`<p class="small muted">For ${and(c.systems)}</p>`}
      ${dirty() && html`<${Note} kind="warn">You have options that are not saved. Save them, and commit ${S.info.file}.<//>`}
      ${changes > 0 && html`<${Note} kind="warn">Commit your changes first, or put them away with <code>git stash</code>. GitHub only builds what is committed.<//><pre class="code changes" tabindex="0" aria-label="Changes">${c.changes.join('\n')}</pre>`}
      ${c.blocked && !(changes && /not committed yet/.test(c.blocked)) && html`<${Note} kind="warn">${sentence(c.blocked)}.<//>`}
    </div><//>`
}

function Builds() {
  const got = S.builds, page = S.ci.page
  return html`<${Card} title="Builds" text="Each tag is built once." side=${html`<div class="line"><${B} small quiet icon="again" onClick=${loadCI}>Refresh<//></div>`}>
    ${got?.problem && html`<div class="in-card"><${Note} kind="warn">${sentence(got.problem)}.<//></div>`}
    ${got ? got.builds.length ? html`<ul class="builds">${got.builds.map((b) => { const [kind, label] = states[b.state]; return html`<li key=${b.tag}><div class="about"><strong class="wrap">${b.title || when(b.made)}</strong><small class="mono wrap">${b.tag}</small>${b.title && html`<small>${when(b.made)}</small>`}</div><${Pill} kind=${kind}>${label}<//>
      <div class="links">${b.release && html`<${Out} href=${b.release}>Release<//>`}${b.run && html`<${Out} href=${b.run}>${b.state === 'failed' ? 'What went wrong' : 'Build'}<//>`}${b.page && html`<${Out} href=${b.page}>Tag<//>`}</div></li>` })}</ul>` : html`<div class="in-card"><p class="muted">None yet.</p></div>` : html`<div class="in-card"><p class="muted">Asking GitHub…</p></div>`}
    <div class="in-card"><div class="links"><${Out} href=${page + '/releases'}>All releases<//><${Out} href=${page + '/tags'}>All tags<//><${Out} href=${page + '/actions'}>All runs<//></div></div><//>`
}

export function GitHub() {
  const c = S.ci
  return html`<${Head} title="GitHub">GitHub can build the app for you, and put the programs on a page that you can send people to.<//>
    ${!c ? html`<p class="muted">Looking…</p>` : c.problem ? html`<${Card}><div class="in-card"><${Note}>${sentence(c.problem)}.<//><${B} icon="again" onClick=${loadCI}>Look again<//></div><//>`
    : html`<${Start} /><${SetUp} />${(c.workflow !== 'none' || S.builds?.builds.length > 0) && html`<${Builds} />`}`}`
}
