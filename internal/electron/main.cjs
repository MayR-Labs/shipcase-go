'use strict';
// Runs in Electron, and shows a packed app that the launcher has started.
const path = require('node:path');
const { app, BrowserWindow, Menu, nativeImage, session, shell } = require('electron');
const options = require('./options.json'); // from shipcase.json

const url = process.env.SHIPCASE_WINDOW_URL;
if (!url) {
  // Someone kept this icon in the Dock of a Mac. Another app opens this one.
  const { opens } = require('./package.json');
  if (opens) require('node:child_process').spawnSync('open', ['-b', opens]);
  process.exit();
}
const name = options.title || process.env.SHIPCASE_WINDOW_NAME;
const mac = process.platform === 'darwin';
const { origin } = new URL(url);
app.setName(name);
// Electron puts the name in what it tells servers about itself, and letters
// such as é are not allowed there
app.userAgentFallback = app.userAgentFallback.replace(/ \S+\/\S+(?= Chrome\/)/, '');
app.setPath('userData', process.env.SHIPCASE_WINDOW_DATA);

// Stop when the launcher is gone, however that happened
const parent = process.ppid;
setInterval(() => {
  try {
    if (process.ppid === parent) return void process.kill(parent, 0);
  } catch {}
  app.quit();
}, 2000).unref();

const isApp = (to) => URL.canParse(to) && new URL(to).origin === origin;

app.on('web-contents-created', (_, page) => {
  // Links that leave the app belong in the person's own browser. A window
  // that a script opens stays here, because signing in may need it.
  page.setWindowOpenHandler(({ url: to, disposition }) => {
    if (/^(mailto|tel|sms):/i.test(to) || (/^https?:/i.test(to) && !isApp(to) && disposition !== 'new-window')) {
      shell.openExternal(to);
      return { action: 'deny' };
    }
    return { action: 'allow', overrideBrowserWindowOptions: { ...look, webPreferences } };
  });
});
app.on('window-all-closed', () => app.quit());

const icon = options.icon ? nativeImage.createFromPath(path.join(__dirname, 'icon.png')) : undefined;
const webPreferences = { devTools: options.devTools };
// What every window of the app has in common
const look = { autoHideMenuBar: true, ...(icon && { icon }), ...(options.backgroundColor && { backgroundColor: options.backgroundColor }) };

function menu() {
  // Without this one, a Mac can't copy, paste or quit with the keyboard
  const needed = mac ? [{ role: 'appMenu' }, { role: 'editMenu' }] : [];
  if (!options.menu) return needed.length ? Menu.buildFromTemplate(needed) : null;
  const line = { type: 'separator' };
  return Menu.buildFromTemplate([
    ...(mac ? needed : [{ role: 'editMenu' }]),
    {
      label: 'View',
      submenu: [
        { role: 'reload' },
        ...(options.devTools ? [{ role: 'toggleDevTools' }] : []),
        line,
        { role: 'resetZoom' },
        { role: 'zoomIn' },
        { role: 'zoomOut' },
        line,
        { role: 'togglefullscreen' },
      ],
    },
    { role: 'windowMenu' },
  ]);
}

app.whenReady().then(() => {
  // Only the app may ask for the camera, notifications and so on
  session.defaultSession.setPermissionRequestHandler((_, permission, answer, { requestingUrl }) => answer(isApp(requestingUrl)));
  Menu.setApplicationMenu(menu());
  if (mac && icon) app.dock.setIcon(icon);
  const win = new BrowserWindow({
    ...look,
    title: name,
    width: options.width,
    height: options.height,
    minWidth: options.minWidth,
    minHeight: options.minHeight,
    resizable: options.resizable,
    alwaysOnTop: options.alwaysOnTop,
    frame: options.frame,
    webPreferences,
    // On a Mac, false would also take away the button for it
    ...(options.fullscreen && { fullscreen: true }),
    ...(options.kiosk && { kiosk: true }),
  });
  if (options.title) win.on('page-title-updated', (e) => e.preventDefault());
  if (options.maximized) win.maximize();
  win.loadURL(url);
});
