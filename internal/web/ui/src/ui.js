// Pieces used all over: buttons, rows, inputs, lists and dialogs
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks'
import { html, cx, Icon, sentence } from './lib.js'
import { api } from './api.js'
import { S, set, problem, open, shut } from './state.js'

export const B = ({ icon, small, primary, danger, quiet, children, class: c, ...more }) => html`<button type="button" class=${cx('b', small && 's', primary && 'p', danger && 'd', quiet && 'q', !children && 'only', c)} ...${more}>${icon && html`<${Icon} name=${icon} />`}${children}</button>`
export const Pill = ({ kind, children }) => html`<span class=${cx('pill', kind)}>${children}</span>`
export const Note = ({ kind, icon = kind ? 'alert' : 'info', children }) => html`<div class=${cx('note', kind)}><${Icon} name=${icon} /><div>${children}</div></div>`
export const Card = ({ title, text, side, children }) => html`<section class="card">${title && html`<header><div><h2>${title}</h2>${text && html`<p>${text}</p>`}</div>${side}</header>`}${children}</section>`

const Wrong = ({ option }) => { const m = problem(option); return m && html`<p class="bad" role="alert">${sentence(m)}</p>` }
export { Wrong }

// Row is an option with its explanation on the left and its control on the right
export const Row = ({ option, name, text, wide, children }) => html`<div class=${cx('row', wide && 'wide', problem(option) && 'wrong')}><div class="what"><strong id=${'l-' + option}>${name}</strong>${text && html`<p>${text}</p>`}</div><div class="how">${children}</div><${Wrong} option=${option} /></div>`

const value = (option) => option.split('.').reduce((o, k) => o[k], S.form)

export const Text = ({ option, mono, list, ...more }) => html`<input class=${cx('in', mono && 'mono')} type="text" autocomplete="off" autocapitalize="off" spellcheck=${false} list=${list && 'd-' + option} aria-labelledby=${'l-' + option} aria-invalid=${!!problem(option)} value=${value(option)} onInput=${(e) => set(option, e.target.value)} ...${more} />${list && html`<datalist id=${'d-' + option}>${list.map((v) => html`<option value=${v} />`)}</datalist>`}`

// Num keeps what is typed while it is not a number, and calls that 0
export function Num({ option, unit, label, ...more }) {
  const [text, setText] = useState(String(value(option)))
  const n = /^\d+$/.test(text.trim()) ? +text : 0
  useEffect(() => { if (value(option) !== n) setText(String(value(option))) }, [value(option)])
  return html`<span class="num"><input class="in" type="text" inputmode="numeric" autocomplete="off" aria-label=${label} aria-labelledby=${label ? null : 'l-' + option} aria-invalid=${!!problem(option)} value=${text} onInput=${(e) => { setText(e.target.value); set(option, /^\d+$/.test(e.target.value.trim()) ? +e.target.value : 0) }} ...${more} />${unit && html`<span>${unit}</span>`}</span>`
}

export const Switch = ({ option, label, on = value(option), onChange = (v) => set(option, v), ...more }) => html`<button type="button" class=${cx('switch', on && 'on')} role="switch" aria-checked=${!!on} aria-label=${label} aria-labelledby=${label ? null : 'l-' + option} onClick=${() => onChange(!on)} ...${more}></button>`

export const Seg = ({ value: v, options, onChange, label }) => html`<div class="seg" role="group" aria-label=${label}>${options.map(([k, l]) => html`<button type="button" key=${k} class=${k === v ? 'on' : ''} aria-pressed=${k === v} onClick=${() => onChange(k)}>${l}</button>`)}</div>`

// Pick is one of a few choices that need explaining
export function Pick({ option, options, label }) {
  const at = value(option)
  const keys = (e) => {
    const by = { ArrowDown: 1, ArrowRight: 1, ArrowUp: -1, ArrowLeft: -1 }[e.key]
    if (!by) return
    e.preventDefault()
    const i = (options.findIndex(([k]) => k === at) + by + options.length) % options.length
    set(option, options[i][0])
    e.currentTarget.children[i].focus()
  }
  return html`<div class="picks" role="radiogroup" aria-label=${label} onKeyDown=${keys}>${options.map(([k, title, text, pill]) => html`<button type="button" key=${k} role="radio" class=${cx('pick', k === at && 'on')} aria-checked=${k === at} tabindex=${k === at ? 0 : -1} onClick=${() => set(option, k)}><i></i><span><strong>${title}</strong><small>${text}</small></span>${pill && html`<${Pill}>${pill}<//>`}</button>`)}</div>`
}

// Paths is a list of files and folders of the project
export function Paths({ option, placeholder, kind, browse = true }) {
  const [text, setText] = useState('')
  const list = value(option)
  const add = (v) => { v = v.trim(); if (v && !list.includes(v)) set(option, [...list, v]); setText('') }
  return html`<div class="paths">
    ${list.map((p) => html`<div class="item" key=${p}><${Icon} name=${browse ? 'files' : 'build'} /><span class="mono">${p}</span><${B} quiet small icon="x" aria-label=${'Remove ' + p} title="Remove" onClick=${() => set(option, list.filter((x) => x !== p))} /></div>`)}
    <form onSubmit=${(e) => { e.preventDefault(); add(text) }}><input class="in mono" placeholder=${placeholder} aria-labelledby=${'l-' + option} spellcheck=${false} autocapitalize="off" autocomplete="off" value=${text} onInput=${(e) => setText(e.target.value)} onBlur=${() => add(text)} />
    <${B} icon="plus" onMouseDown=${(e) => e.preventDefault()} disabled=${!text.trim()} onClick=${() => add(text)}>Add<//>
    ${browse && html`<${B} icon="files" onClick=${() => open({ kind: 'browse', want: kind || 'any', onPick: add })}>Browse<//>`}</form></div>`
}

export function Dialog({ title, children, foot, wide }) {
  const box = useRef(null)
  useLayoutEffect(() => {
    const before = document.activeElement
    ;(box.current.querySelector('footer .b.p') || box.current).focus()
    return () => before?.isConnected && before.focus({ preventScroll: true })
  }, [])
  const keys = (e) => {
    if (e.key === 'Escape') { e.preventDefault(); return shut() }
    if (e.key !== 'Tab') return
    const all = [...box.current.querySelectorAll('button, input, a[href]')].filter((x) => !x.disabled && x.offsetParent), first = all[0], last = all.at(-1), at = document.activeElement
    if (e.shiftKey ? at === first || at === box.current : at === last) { e.preventDefault(); (e.shiftKey ? last : first)?.focus() }
  }
  return html`<div class="scrim" onMouseDown=${(e) => e.target === e.currentTarget && shut()}><div class=${cx('dlg', wide && 'wider')} role="dialog" aria-modal="true" aria-label=${title} tabindex="-1" ref=${box} onKeyDown=${keys}>
    <header><h2>${title}</h2><${B} quiet small icon="x" aria-label="Close" onClick=${shut} /></header><div class="bd">${children}</div>${foot && html`<footer>${foot}</footer>`}</div></div>`
}

// Browse walks through the project's folders. want is file, folder or any.
export function Browse({ want, ends = '', onPick }) {
  const [dir, setDir] = useState('.'), [got, setGot] = useState(null), [error, setError] = useState(null)
  useEffect(() => {
    let gone = false
    setError(null)
    api('/files?dir=' + encodeURIComponent(dir)).then((v) => !gone && setGot(v), (e) => !gone && setError(e))
    return () => { gone = true }
  }, [dir])
  const join = (name) => (dir === '.' ? name : dir + '/' + name), parts = dir === '.' ? [] : dir.split('/')
  const take = (p) => { shut(); onPick(p) }
  const list = (got?.entries || []).filter((e) => e.folder || (want !== 'folder' && e.name.toLowerCase().endsWith(ends)))
  return html`<${Dialog} title=${want === 'folder' ? 'Choose a folder' : want === 'file' ? 'Choose a file' : 'Choose a file or folder'} foot=${want !== 'file' && dir !== '.' && html`<span class="mono cut">${dir}</span><span class="sp"></span><${B} primary onClick=${() => take(dir)}>Choose this folder<//>`}>
    <div class="crumbs"><button type="button" class="link" onClick=${() => setDir('.')}>${S.info.dir.split(/[\\/]/).pop()}</button>${parts.map((p, i) => html`<span>/</span><button type="button" class="link" onClick=${() => setDir(parts.slice(0, i + 1).join('/'))}>${p}</button>`)}</div>
    ${error && html`<${Note} kind="bad">${error.message}<//>`}
    <div class="entries">${list.map((e) => html`<div key=${e.name}><button type="button" class="entry" onClick=${() => (e.folder ? setDir(join(e.name)) : take(join(e.name)))}><${Icon} name=${e.folder ? 'files' : 'file'} /><span class="cut">${e.name}</span>${e.folder && html`<${Icon} name="next" />`}</button>${e.folder && want !== 'file' && html`<${B} small onClick=${() => take(join(e.name))}>Choose<//>`}</div>`)}
    ${got && !list.length && html`<p class="muted">Nothing to choose here.</p>`}</div><//>`
}
