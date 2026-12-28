// The frame around the pages: the list of them, and the bar that saves
import './style.css'
import { render } from 'preact'
import { useEffect, useState } from 'preact/hooks'
import { html, cx, Icon, Mark, copyText, plural, isMac, sentence } from './lib.js'
import { signIn } from './api.js'
import { S, onDraw, draw, load, look, save, finish, dirty, problemsOn, showProblem, go, open, shut, say } from './state.js'
import { B, Note, Dialog, Browse, Seg } from './ui.js'
import { pages, Picture, Outputs } from './pages.js'
import { startDialog, setUpDialog } from './github.js'

const THEME = 'shipcase-theme'
const theme = () => localStorage.getItem(THEME) || 'system'
function setTheme(t) {
  localStorage.setItem(THEME, t)
  if (t === 'system') delete document.documentElement.dataset.theme
  else document.documentElement.dataset.theme = t
  draw()
}
setTheme(theme())

const copy = async (text) => say((await copyText(text)) ? 'Copied' : 'Your browser blocked copying')
const Command = ({ text }) => html`<div class="cmd"><code>${text}</code><${B} small quiet icon="copy" title="Copy" aria-label="Copy" onClick=${() => copy(text)} /></div>`

function Side() {
  const a = S.checked?.app
  return html`<aside class=${S.side ? 'open' : ''}>
    <div class="brand"><span class="logo"><${Mark} /></span><span>Shipcase<small>by MLabs</small></span></div>
    <div class="project" title=${S.info.dir}><${Picture} /><div><strong class="cut">${S.form.title || S.form.name || a?.name}</strong><small class="cut">${a?.uses || 'Not found yet'}</small></div></div>
    <nav aria-label="Pages">${pages.map(([id, icon, label]) => { const n = problemsOn(id); return html`<button type="button" key=${id} class=${S.page === id ? 'on' : ''} aria-current=${S.page === id ? 'page' : null} onClick=${() => go(id)}><${Icon} name=${icon} />${label}${n > 0 && html`<span class="n" title=${plural(n, 'problem')}>${n}</span>`}</button>` })}</nav>
    <span class="sp"></span>
    <div class="foot"><${Seg} label="Appearance" value=${theme()} options=${[['system', 'System'], ['light', 'Light'], ['dark', 'Dark']]} onChange=${setTheme} />
      <div class="made"><span class="cut">shipcase ${S.info.version}</span><a href="https://github.com/MayR-Labs/shipcase-go/blob/main/docs/configuration.md" target="_blank" rel="noreferrer">Docs</a></div></div>
  </aside>`
}

function Bar() {
  const n = S.checked?.problems.length || 0, d = dirty()
  return html`<div class="savebar"><${B} quiet icon="menu" class="burger" aria-label="Pages" onClick=${() => { S.side = !S.side; draw() }} />
    <div class="status" role="status">${n ? html`<button type="button" class="link bad" onClick=${showProblem}>${plural(n, 'problem')} to fix</button>` : d ? html`<span class="dot"></span>Not saved yet` : html`<span class="muted">All saved in ${S.info.file}</span>`}</div><span class="sp"></span>
    <${B} quiet icon="code" class="file" onClick=${() => open({ kind: 'file' })}>View file<//>
    ${d && html`<${B} quiet icon="undo" class="undo" onClick=${() => open({ kind: 'discard' })}>Discard<//>`}
    <${B} disabled=${!d || S.busy} title=${isMac ? '⌘S' : 'Ctrl+S'} onClick=${() => save()}>Save<//>
    <${B} primary disabled=${S.busy} onClick=${finish}>${d ? 'Save and finish' : 'Finish'}<//></div>`
}

const dialogs = {
  start: startDialog,
  setup: setUpDialog,
  browse: (d) => html`<${Browse} ...${d} />`,
  file: () => html`<${Dialog} wide title=${S.info.file} foot=${html`<${B} icon="copy" onClick=${() => copy(S.checked.text)}>Copy<//><${B} primary onClick=${shut}>Close<//>`}><p class="muted">${dirty() ? 'What will be saved.' : 'What is saved.'}</p><pre class="code">${S.checked?.text}</pre><//>`,
  discard: () => html`<${Dialog} title="Discard your changes?" foot=${html`<${B} onClick=${shut}>Keep editing<//><${B} primary class="bad" onClick=${() => { shut(); load() }}>Discard<//>`}><p>The page goes back to what ${S.info.file} says.</p><//>`,
  changed: () => html`<${Dialog} title=${`${S.info.file} was changed`} foot=${html`<${B} onClick=${() => { shut(); load() }}>Load what it says<//><${B} primary onClick=${() => { shut(); save(true) }}>Replace it with mine<//>`}><p>Something else changed the file since this page read it, such as your editor. You can keep only one of the two.</p><//>`,
}

const Gate = ({ title, children }) => html`<div class="gate"><span class="logo"><${Mark} /></span><h1>${title}</h1>${children}</div>`

function Shell() {
  const [, tick] = useState(0)
  useEffect(() => {
    onDraw(() => tick((n) => n + 1))
    signIn().then(load, (e) => { S.error = e; draw() })
    const keys = (e) => { if ((e.metaKey || e.ctrlKey) && e.key === 's') { e.preventDefault(); if (S.form && !S.done && !S.dialog && dirty()) save() } }
    const leave = (e) => { if (!S.done && dirty()) e.preventDefault() }
    addEventListener('keydown', keys)
    addEventListener('beforeunload', leave)
    addEventListener('focus', look)
    addEventListener('hashchange', () => location.hash.startsWith('#code=') && location.reload()) // a new link, in this tab
  }, [])
  if (S.done) return html`<${Gate} title="You’re ready to build"><p>Your options are in ${S.info.file}. Go back to your terminal and run:</p><${Command} text=${S.info.build} /><div class="card"><${Outputs} /></div><p class="muted small">You can close this page. To change something later, run <code>${S.info.build.replace('build', 'configure')}</code>.</p><//>`
  if (S.error) return html`<${Gate} title=${S.error.code === 'unauthorized' ? 'Open this page from your terminal' : 'This didn’t work'}><p>${S.error.code === 'unauthorized' ? 'The link works once. Run this for a new one:' : sentence(S.error.message)}</p>${S.error.code === 'unauthorized' ? html`<${Command} text="shipcase configure" />` : html`<${B} onClick=${load}>Try again<//>`}<//>`
  if (!S.form) return null
  const Page = pages.find(([id]) => id === S.page)[3]
  return html`<div class="app"><${Side} />${S.side && html`<div class="shade" onClick=${() => { S.side = false; draw() }}></div>`}
    <main>
      <${Bar} />
      <div>${S.offline && html`<div class="guard bad">Shipcase isn’t running any more, so nothing can be saved. Run <code>shipcase configure</code> again.</div>`}
      ${S.stale && !S.offline && html`<div class="guard"><span>${S.info.file} was changed by something else.</span><button type="button" class="link" onClick=${load}>Load what it says</button></div>`}</div>
      <div id="page"><div class="pad">${S.checked?.appProblem && html`<${Note} kind="warn">${sentence(S.checked.appProblem)}. You can still choose options, but the app can’t be built yet.<//>`}<${Page} /></div></div>
    </main></div>
    ${S.dialog && dialogs[S.dialog.kind](S.dialog)}
    <div id="toast" class=${cx(S.toast && 'on', S.toast?.bad && 'bad')} role="status" aria-live="polite">${S.toast && html`<span>${sentence(S.toast.text)}</span>`}</div>`
}

render(html`<${Shell} />`, document.getElementById('app'))
