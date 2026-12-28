// Shared helpers: the htm binding, icons and small utilities
import { h } from 'preact'
import htm from 'htm'

export const html = htm.bind(h)
export const cx = (...names) => names.filter(Boolean).join(' ')
export const isMac = /Mac|iPhone|iPad/.test(navigator.platform)
export const plural = (n, one, many = one + 's') => `${n} ${n === 1 ? one : many}`
// a capital at the start, unless it starts with the name of a file or an option
export const sentence = (s) => (/^[a-z]+[ ,:']/.test(s || '') ? s[0].toUpperCase() + s.slice(1) : s)

const P = {
  app: 'M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z', systems: 'M3 5h18v11H3zM8 20h8M12 16v4', window: 'M3 5h18v14H3zM3 9h18M6 7h.01M8.5 7h.01', give: 'M12 3v11M7.5 9.5L12 14l4.5-4.5M4 15v5h16v-5',
  env: 'M4 7h9M17 7h3M15 5v4M4 17h3M11 17h9M9 15v4', files: 'M3 6h6l2 2h10v11H3z', build: 'M12 3l8 4.5v9L12 21l-8-4.5v-9zM4 7.5l8 4.5 8-4.5M12 12v9',
  plus: 'M12 5v14M5 12h14', x: 'M6 6l12 12M18 6L6 18', next: 'M10 6l6 6-6 6', file: 'M6 3h8l4 4v14H6zM14 3v4h4', alert: 'M12 4l9 16H3zM12 10v4M12 17h.01', info: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 11v5M12 8h.01',
  check: 'M5 12l5 5 9-10', copy: 'M9 9h11v11H9zM5 15H4V4h11v1', up: 'M12 20V9M7 13l5-5 5 5M5 4h14', menu: 'M4 7h16M4 12h16M4 17h16', undo: 'M8 5L4 9l4 4M4 9h10a5 5 0 0 1 0 10h-3', github: 'M6 8.5v7M6 3.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5zM6 15.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5zM18 3.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5zM18 8.5v1a4 4 0 0 1-4 4h-4a4 4 0 0 0-4 2', again: 'M20 11a8 8 0 1 0-2.3 6.3M20 5v6h-6', out: 'M14 4h6v6M20 4l-9 9M18 14v6H4V6h6', trash: 'M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3', code: 'M8 7l-5 5 5 5M16 7l5 5-5 5',
}
export const Icon = ({ name }) => html`<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d=${P[name]} /></svg>`

// Mark is the logo, in the accent colour: a case with an arrow on its way out
export const Mark = () => html`<svg class="mark" viewBox="0 0 32 32" aria-hidden="true"><path class="handle" d="M12 10V8.4A1.9 1.9 0 0 1 13.9 6.5h4.2A1.9 1.9 0 0 1 20 8.4V10" /><rect x="5.5" y="10" width="21" height="15.5" rx="3.2" /><path class="arrow" d="M10.6 17.75h9.6M16.6 13.9l3.9 3.85-3.9 3.85" /></svg>`

export async function copyText(text) {
  try { await navigator.clipboard.writeText(text); return true } catch { return false }
}

// asIcon turns any picture into what Shipcase wants: a square PNG. One that is
// not square gets empty space around it.
export async function asIcon(file) {
  const url = URL.createObjectURL(file)
  try {
    const img = new Image()
    img.src = url
    try { await img.decode() } catch { throw new Error(`${file.name} isn’t a picture that this browser can open`) }
    const vector = file.type === 'image/svg+xml', w = img.naturalWidth || 1024, h = img.naturalHeight || 1024
    if (!vector && Math.max(w, h) < 256) throw new Error(`${file.name} is ${w} by ${h} pixels. Use one of at least 256 by 256`)
    const size = vector ? 1024 : Math.min(1024, Math.max(w, h)), k = size / Math.max(w, h)
    const c = document.createElement('canvas')
    c.width = c.height = size
    const pen = c.getContext('2d')
    pen.imageSmoothingQuality = 'high'
    pen.drawImage(img, (size - w * k) / 2, (size - h * k) / 2, w * k, h * k)
    const data = c.toDataURL('image/png')
    return { url: data, data: data.slice(data.indexOf(',') + 1), name: file.name, padded: w !== h }
  } finally { URL.revokeObjectURL(url) }
}
