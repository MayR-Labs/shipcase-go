# Deploy a packed app

A packed app is a web server in one file. It needs a computer that lets a program keep running.

| Where | Pack with | How |
|---|---|---|
| [A server of your own](#a-server-vps-or-dedicated) (VPS, dedicated, cloud machine) | `--target linux --include-node` | `sudo ./shop install`, with Caddy or nginx in front |
| [An office network](#an-office-network) | the system of the computer that serves it, `--include-node` | `install --host 0.0.0.0` |
| [One person's PC or Mac](#one-persons-computer) | their system, `--include-node --window webview` | they open it like any other program |
| [Shared hosting](#shared-hosting) | nothing. Shipcase doesn't fit | the hosting's own Node.js page |
| Vercel, Netlify and the like | nothing | connect the repository. They build it themselves |

The examples use an app named `shop`. Use the name of your own file.

## Install works on every system

`install` runs the app in the background, starts it with the computer, and starts it again after a crash.

| System | Command | Runs as | Starts |
|---|---|---|---|
| Linux | `sudo ./shop-1_0_0-linux-x64 install` | a systemd service, as the account that used `sudo` | with the computer |
| Mac | `sudo ./shop-1_0_0-darwin-arm64 install` | a launchd daemon, as the account that used `sudo` | with the computer |
| Mac, without `sudo` | `./shop-1_0_0-darwin-arm64 install` | a launchd agent | when that person signs in |
| Windows | `.\shop-1_0_0-windows-x64.exe install`, in a terminal opened with **Run as administrator** | a Windows service | with the computer |

An installed app has no window, also if it was packed with one. People open it in a browser.

## A server (VPS or dedicated)

You need Ubuntu 20.04, Debian 10, RHEL 8 or newer, and a domain name that points at the server. Alpine doesn't work.

**1. Pack it on your computer.** Use `linux-arm64` if the server has an ARM processor. `uname -m` on the server says `aarch64` then, and otherwise `x86_64`.

```bash
shipcase build --target linux-x64 --include-node
```

**2. Copy it over.**

```bash
scp shipcase/builds/*/shop-1_0_0-linux-x64 you@203.0.113.10:
```

**3. Write the settings** in a file on the server, such as `shop.env`. Secrets belong here, and never in the packed app.

```
DATABASE_URL=file:${SHIPCASE_DATA}/shop.sqlite
AUTH_SECRET=...
```

**4. Install it.**

```bash
chmod +x shop-1_0_0-linux-x64
sudo ./shop-1_0_0-linux-x64 install --env-file shop.env
rm shop.env
```

The settings are now in `/var/lib/shop/.env`. The app answers on the server itself, at `http://localhost:6572`, and nowhere else yet. If another program had that port, `install` took the next free one and told you. It is kept in that file, so the address stays the same. To choose a port yourself, add `--port 6573`.

**5. Put a web server in front**, for the domain and HTTPS. With [Caddy](https://caddyserver.com/docs/install), this is all of `/etc/caddy/Caddyfile`. It gets the certificate by itself:

```
shop.example.com {
	reverse_proxy 127.0.0.1:6572
}
```

```bash
sudo systemctl reload caddy
```

Or with nginx, and a certificate from `sudo certbot --nginx -d shop.example.com`:

```nginx
server {
	listen 80;
	server_name shop.example.com;
	client_max_body_size 20m;

	location / {
		proxy_pass http://127.0.0.1:6572;
		proxy_http_version 1.1;
		proxy_set_header Host $host;
		proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
		proxy_set_header X-Forwarded-Proto $scheme;
		proxy_set_header Upgrade $http_upgrade;
		proxy_set_header Connection "upgrade";
		proxy_buffering off;
	}
}
```

Next.js refuses server actions if `Host` is missing there. If the server has a firewall, open ports 80 and 443. Leave 6572 closed.

### Update, go back, back up

```bash
sudo ./shop-1_1_0-linux-x64 install     # an update. Settings and data stay
sudo ./shop-1_0_0-linux-x64 install     # and back again, if you kept the old file
```

Going back does not undo changes that a new version made to the database, so make a copy first. Everything worth keeping is in two places, `/var/lib/shop/data` and `/var/lib/shop/.env`:

```bash
sudo shop stop
sudo tar czf shop-backup.tar.gz -C /var/lib/shop data .env
sudo shop start
```

### If it doesn't work

```bash
sudo shop status                        # running or not, and where the settings and the log are
sudo tail -50 /var/lib/shop/logs/app.log
curl -I http://127.0.0.1:6572           # does the app answer, without Caddy or nginx?
```

A page with "502" comes from Caddy or nginx, and means that the app doesn't answer. After a change to `.env`, run `sudo shop restart`.

## An office network

One computer serves the app, and the others open it in a browser. On that computer:

```bash
sudo ./shop-1_0_0-linux-x64 install --host 0.0.0.0
```

The others open `http://` with its name or address and the port, such as `http://192.168.1.20:6572`. Give that computer a fixed address in the router, so it doesn't change.

Windows blocks this until you allow the port, in PowerShell opened with **Run as administrator**:

```powershell
New-NetFirewallRule -DisplayName shop -Direction Inbound -Protocol TCP -LocalPort 6572 -Action Allow
```

There is no HTTPS this way, so browsers turn off some things, such as the camera and copying from a button, and don't keep cookies that are marked `Secure`.

## One person's computer

Pack it with a [window of its own](configuration.md#window), and they open it like any other program:

```bash
shipcase build --target windows,mac --include-node --window webview
```

They run the program once. It adds the app to their computer, with an icon, and opens it. See [An app on their computer](../README.md#an-app-on-their-computer).

Nothing else has to be installed. The app runs while its window is open, and closing it stops the app. The first time takes a little longer.

macOS and Windows warn about programs from makers they don't know. [Warnings from macOS and Windows](../README.md#warnings-from-macos-and-windows) says what to do.

## Shared hosting

Packed apps rarely work here. Shared hosting stops programs that keep running, doesn't let them take a port, and gives them little memory.

If the control panel has a page for Node.js apps (**Setup Node.js App** in cPanel), use that, without Shipcase. 
1. Set `output: "standalone"` in `next.config.ts`, and build **on Linux x64**, such as in GitHub Actions, or packages like `sharp` are for the wrong system.
2. Copy what Next.js leaves out:

   ```bash
   cp -r public .next/standalone/
   cp -r .next/static .next/standalone/.next/
   ```

3. Upload what is in `.next/standalone`.
4. In the control panel, make an app with that folder, `server.js` as the startup file, and a version of Node that your Next.js supports. Put the settings in there too.

The host may still stop the app when nobody uses it, so the first visit after that is slow. If the hosting has no such page, it only runs PHP and plain files. An app without server code can then be exported with `output: "export"`. For any other, get a small VPS.
