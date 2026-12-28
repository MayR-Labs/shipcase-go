// The pages, one for each kind of option
import { html, cx, Icon, asIcon, plural } from './lib.js'
import { S, set, setIcon, envRow, open, say, problem, go } from './state.js'
import { GitHub } from './github.js'
import { B, Pill, Note, Card, Row, Text, Num, Switch, Seg, Pick, Paths, Wrong } from './ui.js'

const app = () => S.checked?.app
const hasServer = () => app()?.server ?? true
export const Head = ({ title, children }) => html`<div class="head"><h1>${title}</h1><p>${children}</p></div>`
const appName = () => S.form.title || S.form.name || app()?.name || 'My App'

export const pages = [
  ['app', 'app', 'App', App], ['systems', 'systems', 'Systems', Systems], ['window', 'window', 'Window', Window], ['give', 'give', 'What people get', Give],
  ['env', 'env', 'Settings', Settings], ['files', 'files', 'Files', Files], ['build', 'build', 'Build', Build], ['github', 'github', 'GitHub', GitHub],
]

export const Picture = ({ big }) => {
  const url = S.newIcon?.url || S.icon
  return html`<span class=${cx('picture', big && 'big', !url && 'none')}>${url ? html`<img src=${url} alt="" />` : (appName()[0] || 'A').toUpperCase()}</span>`
}

async function take(file) {
  if (!file) return
  try {
    const icon = await asIcon(file)
    setIcon(icon)
    if (icon.padded) say('That picture isn’t square, so it got empty space around it')
  } catch (e) { say(e.message, true) }
}

function IconPicker() {
  const drop = (on) => (e) => { e.preventDefault(); e.currentTarget.classList.toggle('over', on) }
  return html`<div class="iconpick" onDragOver=${drop(true)} onDragLeave=${drop(false)} onDrop=${(e) => { drop(false)(e); take(e.dataTransfer.files[0]) }}>
    <${Picture} big />
    <div><p class="mono small wrap">${S.newIcon ? `${S.newIcon.name}, not saved yet` : S.form.icon || 'No icon yet'}</p>
      <div class="line"><label class="b s p"><${Icon} name="up" />Upload<input type="file" accept="image/*" aria-label="Upload an icon" onChange=${(e) => { take(e.target.files[0]); e.target.value = '' }} /></label>
      <${B} small icon="files" onClick=${() => open({ kind: 'browse', want: 'file', ends: '.png', onPick: (p) => set('icon', p) })}>From the project<//>
      ${(S.form.icon || S.newIcon) && html`<${B} small quiet onClick=${() => (S.newIcon ? setIcon(null) : set('icon', ''))}>${S.newIcon ? 'Undo' : 'Remove'}<//>`}</div></div></div>`
}

function App() {
  const f = S.form, a = app()
  return html`<${Head} title="App">What your app is called, and what it looks like in the Dock, the Start menu and the title bar.<//>
    <${Card}>
      <${Row} option="title" name="App name" text="The name that people see."><${Text} option="title" placeholder=${f.name || a?.name} /><//>
      <${Row} option="icon" name="Icon" text="A square picture, best at 1024 by 1024 pixels. Drop one here, and Shipcase makes it fit every system."><${IconPicker} /><//>
    <//>
    <${Card} title="Program" text="These go in the names of the files that you share.">
      <${Row} option="name" name="Program name" text="Small letters, numbers, dots and dashes."><${Text} option="name" mono placeholder=${a?.name} /><//>
      <${Row} option="version" name="Version" text="Leave it empty to follow package.json."><${Text} option="version" mono placeholder=${a?.version} /><//>
      <${Row} option="framework" name="Framework" text=${a ? `Found ${a.uses}.` : 'What the app is made with.'}><select class="in" aria-labelledby="l-framework" value=${f.framework} onChange=${(e) => set('framework', e.target.value)}><option value="">Find it by itself</option>${S.info.frameworks.map((x) => html`<option value=${x.id}>${x.id === 'vite' ? 'Vite, or browser only' : x.label}</option>`)}${!['', ...S.info.frameworks.map((x) => x.id)].includes(f.framework) && html`<option value=${f.framework}>${f.framework}</option>`}</select><//>
    <//>`
}

const systemNames = { darwin: ['macOS', { 'darwin-arm64': 'Apple silicon', 'darwin-x64': 'Intel' }], windows: ['Windows', { 'windows-x64': 'Intel or AMD' }], linux: ['Linux', { 'linux-x64': 'Intel or AMD', 'linux-arm64': 'ARM' }] }
const Tick = ({ on, children, ...more }) => html`<button type="button" role="checkbox" class=${cx('tick', on && 'on')} aria-checked=${!!on} ...${more}><i>${on && html`<${Icon} name="check" />`}</i>${children}</button>`

function Systems() {
  const f = S.form, all = S.info.systems.map((s) => s.id), server = hasServer()
  const put = (ids) => set('targets', all.filter((id) => ids.includes(id)))
  const flip = (id) => put(f.targets.includes(id) ? f.targets.filter((x) => x !== id) : [...f.targets, id])
  return html`<${Head} title="Systems">Which computers the app is for. You can build for all of them on this one.<//>
    <${Card} title="Build for" side=${html`<${B} small onClick=${() => put(f.targets.length === all.length ? [S.info.host] : all)}>${f.targets.length === all.length ? 'Only this computer' : 'Choose all'}<//>`}>
      <div class=${cx('systems', problem('targets') && 'wrong')}>${Object.entries(systemNames).map(([os, [name, kinds]]) => html`<div key=${os} class=${cx('system', f.targets.some((t) => kinds[t]) && 'on')}><strong>${name}</strong>${Object.entries(kinds).map(([id, label]) => html`<${Tick} key=${id} on=${f.targets.includes(id)} aria-label=${`${name}, ${label}`} onClick=${() => flip(id)}><span>${label}${id === S.info.host && html`<small>This computer</small>`}</span><//>`)}</div>`)}</div>
      <${Wrong} option="targets" />
    <//>
    <${Card} title="Node.js">
      ${server ? html`
        <${Row} option="includeNode" name="Put Node.js inside" text="People then don’t have to install it. Adds about 45 MB."><${Switch} option="includeNode" /><//>
        ${f.includeNode && html`<${Row} option="nodeVersion" name="Version" text="Such as 24 or 24.1.0. Leave it empty for the one on the computer that builds."><${Text} option="nodeVersion" mono placeholder=${S.info.node} /><//>`}
        ${(app()?.bytecode ?? true) && html`<${Row} option="bytecode" name="Compile the server code" text="Makes your source harder to read, but not impossible."><${Switch} option="bytecode" /><//>`}
        ${f.bytecode && S.checked?.noBytecode && !problem('bytecode') && html`<div class="in-card"><${Note} kind="warn">${S.checked.noBytecode} Build each one on a computer of its kind. <button type="button" class="link" onClick=${() => go('github')}>GitHub can do that</button>.<//></div>`}`
    : html`<div class="in-card"><${Note}>This app runs in the browser only, so it doesn’t need Node.js.<//></div>`}
    <//>`
}

const starts = [['size', 'This size'], ['maximized', 'Maximized'], ['fullscreen', 'Full screen'], ['kiosk', 'Kiosk']]
const startOf = (e) => (e.kiosk ? 'kiosk' : e.fullscreen ? 'fullscreen' : e.maximized ? 'maximized' : 'size')
const startText = { size: 'People can move it and change it.', maximized: 'As large as the screen, with the title bar.', fullscreen: 'Over the whole screen. People can leave it.', kiosk: 'Stays over the whole screen, for a till or an information screen.' }
const sizes = [[1024, 700, 'Small'], [1280, 800, 'Usual'], [1600, 1000, 'Large']]

// Preview is the window on a screen of 1920 by 1080
function Preview() {
  const f = S.form, e = f.electron, own = f.window === 'electron', start = own ? startOf(e) : 'size', all = start !== 'size'
  const w = all ? 100 : Math.min(100, ((own ? e.width : 1280) / 1920) * 100), h = all ? 100 : Math.min(100, ((own ? e.height : 800) / 1080) * 100)
  const bar = f.window === 'none' || !own || (e.frame && !['fullscreen', 'kiosk'].includes(start))
  return html`<div class="screen" role="img" aria-label="How the window looks on a screen"><div class="win" style=${{ width: `${w}%`, height: `${h}%` }}>
    ${bar && html`<div class="title">${f.window === 'none' ? html`<span class="lights"><i></i><i></i><i></i></span><span class="url">localhost:${f.port}</span>` : html`<span class="lights"><i></i><i></i><i></i></span><${Picture} /><span class="cut">${appName()}</span>`}</div>`}
    <div class="page" style=${own && /^#[0-9a-f]{6}$/i.test(e.backgroundColor) ? { background: e.backgroundColor } : null}><i></i><i></i><i></i></div></div></div>`
}

function Window() {
  const f = S.form, e = f.electron
  return html`<${Head} title="Window">How people open the app. For a server, choose the browser.<//>
    <${Card}><div class="in-card"><${Pick} option="window" label="Window" options=${[
      ['none', 'In their browser', 'The app starts, and people open its address.', 'Adds nothing'],
      ['webview', 'A window of its own', 'Uses the web view that their system already has.', 'About 1 MB'],
      ['electron', 'A window with Electron', 'Looks the same everywhere, because it brings its own Chromium. It has the most options.', '115 to 150 MB'],
    ]} /><${Preview} /></div>
      ${f.window === 'none' && html`<${Row} option="open" name="Open the browser by itself" text="When the app starts. Leave it off for a server."><${Switch} option="open" /><//>`}
      ${f.window === 'webview' && html`<div class="in-card"><${Note}>On a Mac, this window ignores cookies marked Secure. If people can’t stay signed in to your app, choose Electron.<//></div>`}
    <//>
    ${f.window === 'electron' && html`
    <${Card} title="Size">
      <${Row} option="electron.start" name="Starts" text=${startText[startOf(e)]}><${Seg} label="Starts" value=${startOf(e)} options=${starts} onChange=${(k) => set('electron', { ...e, maximized: k === 'maximized', fullscreen: k === 'fullscreen', kiosk: k === 'kiosk' })} /><//>
      <${Row} option=${problem('electron.height') ? 'electron.height' : 'electron.width'} name="Width and height" text=${html`In pixels. ${sizes.map(([w, h, l]) => html`<button type="button" class="link" onClick=${() => set('electron', { ...e, width: w, height: h })}>${l}</button> `)}`}><span class="pair"><${Num} option="electron.width" label="Width" /><span>×</span><${Num} option="electron.height" label="Height" /></span><//>
      <${Row} option="electron.resizable" name="People can change the size"><${Switch} option="electron.resizable" /><//>
      ${e.resizable && html`<${Row} option=${problem('electron.minHeight') ? 'electron.minHeight' : 'electron.minWidth'} name="Smallest size" text="0 means no limit."><span class="pair"><${Num} option="electron.minWidth" label="Smallest width" /><span>×</span><${Num} option="electron.minHeight" label="Smallest height" /></span><//>`}
    <//>
    <${Card} title="Look">
      <${Row} option="electron.frame" name="Title bar" text=${e.frame ? 'With the name and the buttons.' : html`Give a part of your page the CSS <code>app-region: drag</code>, or people can’t move the window.`}><${Switch} option="electron.frame" /><//>
      <${Row} option="electron.menu" name="Menu" text="View and Window. On Windows and Linux it shows after a press on Alt."><${Switch} option="electron.menu" /><//>
      <${Row} option="electron.alwaysOnTop" name="Stay on top" text="Above the windows of other programs."><${Switch} option="electron.alwaysOnTop" /><//>
      <${Row} option="electron.backgroundColor" name="Background" text="Shows before the page does. Use the colour of your page, so it doesn’t flash."><span class="pair colour"><input type="color" aria-label="Choose a colour" value=${/^#[0-9a-f]{6}$/i.test(e.backgroundColor) ? e.backgroundColor : '#ffffff'} onInput=${(x) => set('electron.backgroundColor', x.target.value)} /><${Text} option="electron.backgroundColor" mono placeholder="White" /></span><//>
    <//>
    <${Card} title="Chromium">
      <${Row} option="electron.version" name="Electron version" text="Such as 45.8.2. Leave it empty for the newest, which has the latest security fixes."><${Text} option="electron.version" mono placeholder="Newest" /><//>
      <${Row} option="electron.devTools" name="Developer tools" text="Helps you find mistakes. Turn it off for the version that you share."><${Switch} option="electron.devTools" /><//>
    <//>`}`
}

function Give() {
  const f = S.form, has = (os) => f.targets.some((t) => t.startsWith(os))
  if (f.window === 'none') return html`<${Head} title="What people get">One program for each system, which they run.<//>
    <${Card}><div class="in-card"><${Note}>The app opens in the browser, so there is nothing to put in the Dock or the Start menu. To make it an app on their computer, give it a window.<//><${B} icon="window" onClick=${() => go('window')}>Choose a window<//></div><//>`
  const off = (os, name) => !has(os) && html`<${Pill}>${name} isn’t chosen<//>`
  const plain = ['executable', 'A plain program', 'They run it each time. It adds nothing to their computer.']
  return html`<${Head} title="What people get">What you share, and what it becomes on their computer.<//>
    <${Card} title="On a Mac" side=${off('darwin', 'macOS')}><div class="in-card"><${Pick} option="mac.output" label="On a Mac" options=${[
      ['installer', 'A program that makes the app', 'They run it once. It puts the app in Applications and opens it.', 'Usual'], ['app', 'The app in a zip', 'They unzip it and drag the app to Applications.'], plain]} /></div>
      <${Row} option="mac.id" name="App ID" text="What macOS knows the app by. Choose it before the first release and keep it, because what people saved belongs to it."><${Text} option="mac.id" mono placeholder=${'shipcase.' + (f.name || app()?.name || 'my-app').replaceAll('_', '-')} /><//>
    <//>
    <${Card} title="Sign for Macs" text="Lets people open what they downloaded in a browser. It needs a paid Apple Developer account, and a Mac to build on.">
      <${Row} option="mac.signIdentity" name="Developer ID" wide><${Text} option="mac.signIdentity" mono placeholder="Developer ID Application: Example Ltd (TEAMID)" /><//>
      <${Row} option="mac.notaryProfile" name="Notary profile" text=${html`Has Apple check the app. The name that you gave to <code>xcrun notarytool store-credentials</code>.`}><${Text} option="mac.notaryProfile" mono placeholder="my-app" /><//>
    <//>
    <${Card} title="On Windows" side=${off('windows', 'Windows')}><div class="in-card"><${Pick} option="windows.output" label="On Windows" options=${[['installer', 'A program that adds the app', 'They run it once. It adds the app to the Start menu and opens it.', 'Usual'], plain]} /></div><//>
    <${Card} title="On Linux" side=${off('linux', 'Linux')}><div class="in-card"><${Pick} option="linux.output" label="On Linux" options=${[['installer', 'A program that adds the app', 'They run it once. It adds the app to the applications menu and opens it.', 'Usual'], plain]} /></div><//>`
}

let fresh = null // the row that was just added, which gets the cursor

function Settings() {
  const f = S.form, c = S.checked, rows = f.env, secrets = c?.envFile.filter((x) => x.secret) || []
  const put = (id, k, v) => set('env', rows.map((r) => (r.id === id ? { ...r, [k]: v } : r)))
  const add = () => { fresh = envRow(); set('env', [...rows, fresh]) }
  const focus = (el) => { if (el && fresh) { fresh = null; el.focus() } }
  const files = S.info.envFiles
  return html`<${Head} title="Settings">The environment variables that the app starts with. People can change them in a .env file on their computer.<//>
    <${Note} kind="warn">These are packed as plain text, so anyone who has the app can read them. Keep passwords and private keys out.<//>
    <${Card} title="Env file" text="Packs what is in a .env file. Best is one made for this, such as .env.client.">
      <${Row} option="envFile" name="File"><div class="line fill"><${Text} option="envFile" mono placeholder="None" list=${files} /><${B} icon="files" onClick=${() => open({ kind: 'browse', want: 'file', onPick: (p) => set('envFile', p) })}>Browse<//></div>
        ${!f.envFile && files.length > 0 && html`<div class="line">${files.map((x) => html`<${B} small key=${x} onClick=${() => set('envFile', x)}>${x}<//>`)}</div>`}<//>
      ${f.envFile && c?.envFile.length > 0 && html`<div class="in-card"><p class="small muted">${plural(c.envFile.length, 'setting')} in it:</p><div class="names">${c.envFile.map((x) => html`<${Pill} key=${x.name} kind=${x.secret && 'warn'}>${x.name}<//>`)}</div>
        ${secrets.length > 0 && html`<${Note} kind="warn">${secrets.length === 1 ? 'One of these looks' : `${secrets.length} of these look`} like a secret: ${secrets.map((x) => x.name).join(', ')}.<//>`}</div>`}
    <//>
    <${Card} title="More settings" text="These win over the file." side=${html`<${B} small icon="plus" onClick=${add}>Add<//>`}>
      <div class=${cx('in-card', problem('env') && 'wrong')}>${rows.map((r) => html`<div class="env" key=${r.id}><input ref=${r === fresh ? focus : null} class="in mono" aria-label="Name" placeholder="NAME" spellcheck=${false} autocapitalize="off" autocomplete="off" value=${r.k} onInput=${(e) => put(r.id, 'k', e.target.value)} /><input class="in mono" aria-label=${'Value of ' + (r.k || 'the setting')} placeholder="value" spellcheck=${false} autocapitalize="off" autocomplete="off" value=${r.v} onInput=${(e) => put(r.id, 'v', e.target.value)} onKeyDown=${(e) => e.key === 'Enter' && add()} /><${B} quiet icon="trash" title="Remove" aria-label=${'Remove ' + r.k} onClick=${() => set('env', rows.filter((x) => x.id !== r.id))} /></div>`)}
        ${!rows.length && html`<p class="muted">None yet.</p>`}<${Wrong} option="env" />
        ${c?.secrets.length > 0 && html`<${Note} kind="warn">${c.secrets.join(', ')} ${c.secrets.length === 1 ? 'looks' : 'look'} like a secret.<//>`}
        <p class="small muted"><code>${'${SHIPCASE_DATA}'}</code> in a value is the folder on their computer that stays when the app updates, such as for a database.</p></div>
    <//>
    <${Card} title="Address">
      <${Row} option="host" name="Who can open it" text=${f.host === '127.0.0.1' ? 'Only the computer it runs on.' : f.host === '0.0.0.0' ? 'Other computers on the network too.' : 'Listens on the address below.'}><div class="stack"><${Seg} label="Who can open it" value=${['127.0.0.1', '0.0.0.0'].includes(f.host) ? f.host : 'other'} options=${[['127.0.0.1', 'This computer'], ['0.0.0.0', 'The network'], ['other', 'Other']]} onChange=${(v) => set('host', v === 'other' ? '' : v)} />${!['127.0.0.1', '0.0.0.0'].includes(f.host) && html`<${Text} option="host" mono placeholder="192.168.1.20" />`}</div><//>
      <${Row} option="port" name="Port" text="Where the app starts. If another program uses it, the app takes the next free one."><${Num} option="port" /><//>
    <//>`
}

function Files() {
  return html`<${Head} title="Files">Shipcase finds what the app needs by itself. Help it here if something is missing, or shouldn’t be there.<//>
    <${Card}>
      <${Row} option="persist" wide name="Folders that stay" text="Folders that the app writes to, such as uploads. They start empty and are kept when the app updates. Everything else is replaced."><${Paths} option="persist" kind="folder" placeholder="uploads" /><//>
      <${Row} option="include" wide name="Also pack" text="Files that the app reads and the framework didn’t notice, such as database migrations."><${Paths} option="include" placeholder="drizzle" /><//>
      <${Row} option="exclude" wide name="Leave out" text="Files that people shouldn’t get."><${Paths} option="exclude" placeholder="public/drafts" /><//>
    <//>
    ${hasServer() && html`<${Card}><${Row} option="ignoreNative" wide name="Packages to skip" text="Packages with compiled code that the app doesn’t need on the other systems. Only if a build stops at one."><${Paths} option="ignoreNative" browse=${false} placeholder="better-sqlite3" /><//><//>`}`
}

const gets = { executable: 'A plain program', app: 'The app, in a zip', installer: 'A program that makes itself an app' }
export const Outputs = () => html`<ul class="outputs">${S.checked?.outputs.map((o) => html`<li key=${o.file}><${Icon} name="build" /><div><strong class="mono wrap">${o.file}</strong><small>${o.label}. ${gets[o.gets]}</small></div></li>`)}</ul>`

function Build() {
  const f = S.form, a = app()
  return html`<${Head} title="Build">How the app is built, and where the programs go.<//>
    <${Card}>
      <${Row} option="buildCommand" name="Build command" text="Leave it empty for the build script in package.json."><${Text} option="buildCommand" mono placeholder=${a?.build} /><//>
      ${(!hasServer() || f.dist) && html`<${Row} option="dist" name="Folder of the build" text="Where that command puts the files."><${Text} option="dist" mono placeholder="dist" /><//>`}
      <${Row} option="out" name="Folder for the programs" text="Leave it empty for a new one each time, in shipcase/builds."><${Text} option="out" mono placeholder="shipcase/builds" /><//>
    <//>
    <${Card} title="A build makes" text="With the options that you have now."><${Outputs} /><//>`
}
