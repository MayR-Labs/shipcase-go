#!/usr/bin/env bash
# Runs the packed sample app and checks that everything in it works:
#
#   scripts/try.sh PROGRAM [service]
#   scripts/try.sh PROGRAM window BROWSER
#   scripts/try.sh PROGRAM app BROWSER
#
# With "service" it also installs it as a service, updates it and removes it.
# That changes the computer, so it is meant for GitHub Actions.
#
# With "window" it only checks that the app opens in its own window, in a
# browser that has the given text in its name.
#
# With "app" it runs the program like a person would, which makes it an app on
# this computer and opens that. Then it takes the app away again, with its data.
#
# PROGRAM can also be the zip with a .app that Macs get. With "window" it is
# opened like the Finder does.
set -euo pipefail

app=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
port=${PORT_TO_TRY:-3977}
url=http://127.0.0.1:$port
tmp=$(mktemp -d)
home=$tmp/home
folder=
case $app in *.zip)
	ditto -x -k "$app" "$tmp/app"
	folder=$(echo "$tmp"/app/*.app)
	codesign --verify --strict --deep "$folder"
	app=$(echo "$folder"/Contents/MacOS/*)
	;;
esac
command -v cygpath >/dev/null && home=$(cygpath -w "$home")

log=$tmp/log
service=
# Tell all there is to know when something fails, also a command by itself
finish() {
	code=$?
	kill "${pid:-}" 2>/dev/null || true
	[ $code = 0 ] && return
	echo "FAILED at line ${BASH_LINENO[0]}" >&2
	if [ -n "$service" ]; then
		$sudo "$app" status || true
		if command -v launchctl >/dev/null; then sudo launchctl print system/shipcase-shipcase-sample || true; fi
		if command -v journalctl >/dev/null; then sudo journalctl -n 30 --no-pager -u shipcase-shipcase-sample || true; fi
		$sudo cat "$log" || true
	else
		cat "$log" || true
	fi
	exit $code
}
trap finish EXIT
fail() { echo "FAILED: $*" >&2; exit 1; }
has() { # name, text, what must be in it
	case $2 in *"$3"*) echo "ok  $1" ;; *) fail "$1: no \"$3\" in: ${2:0:600}" ;; esac
}
ready() {
	for _ in $(seq 240); do
		curl -sf "$url/api/hello" >/dev/null && return
		sleep 0.5
	done
	fail "the app never answered"
}
# Waits until the app's window has shown a page, and puts its browser in $seen.
# It can take minutes: a Mac translates all of Electron for Intel the first time.
shown() {
	for _ in $(seq 480); do
		seen=$(curl -s "$url/api/seen")
		case $seen in *Mozilla*) return ;; esac
		sleep 0.5
	done
	echo "No window yet. What runs:" >&2
	if command -v tasklist >/dev/null; then tasklist >&2; else ps -axo pid,etime,time,args | grep -F "$home" >&2; fi || true
}
visits() { curl -s "$url/" | sed -n 's/.*Visits: <!-- -->\([0-9]*\)<.*/\1/p'; }
check() {
	ready
	case $("$app" info | sed -n 's/^name *//p') in
	react-sample)
		has "page" "$(curl -s "$url/")" 'id="root"'
		has "page made in the browser" "$(curl -s "$url/items/3")" 'id="root"'
		has "missing file" "$(curl -s -o /dev/null -w '%{http_code}' "$url/logo.png")" 404
		has "script" "$(curl -s -o /dev/null -w '%{http_code} %{content_type}' "$url$(curl -s "$url/" | grep -o '/assets/[^"]*\.js')")" "200 text/javascript"
		return ;;
	nuxt-sample)
		has "page" "$(curl -s "$url/")" "Hello from packed"
		has "API" "$(curl -s "$url/api/hello")" '"setting":"packed","visits":'
		has "public file" "$(curl -s "$url/file.txt")" "a file"
		return ;;
	esac
	has "route handler" "$(curl -s "$url/api/hello?name=ada")" '["hello","ADA! 21"]'
	has "packed setting" "$(curl -s "$url/api/hello")" '"setting":"packed"'
	has "proxy" "$(curl -si "$url/")" "x-proxy: ran"
	has "page made at build" "$(curl -s "$url/item/one")" "ONE! 21"
	has "page made now" "$(curl -s "$url/item/two")" "TWO! 21"
	has "sharp" "$(curl -s -H 'accept: image/webp' -o /dev/null -w '%{http_code} %{content_type}' "$url/_next/image?url=%2Fphoto.png&w=64&q=75")" "200 image/webp"
	page=$(curl -s "$url/")
	css=$(grep -o '/_next/static/[^"]*\.css' <<<"$page" | head -1)
	has "static files" "$(curl -s -o /dev/null -w '%{http_code}' "$url$css")" 200
	action=$(grep -o 'name="\$ACTION_ID[^"]*"' <<<"$page" | head -1 | cut -d'"' -f2)
	before=$(visits)
	curl -s -o /dev/null -F "$action=" -H "origin: $url" "$url/"
	has "server action and SQLite" "now $(visits)" "now $((before + 1))"
}

"$app" version
if [ "${2:-}" = app ]; then
	url=http://127.0.0.1:3000 # what is packed, because nobody gives options
	! curl -s "$url" >/dev/null || fail "something else is using port 3000"
	settings=$("$app" info | sed -n 's/^settings *//p')
	command -v cygpath >/dev/null && settings=$(cygpath "$settings")
	home=$(dirname "$settings")
	[ ! -e "$home" ] || fail "$home is there already"
	log=$home/logs/app.log
	has "makes the app" "$("$app")" "Making the app"
	ready
	shown
	has "its window" "$seen" "$3"
	! "$app" app --remove 2>/dev/null || fail "it was taken away while it was open"
	has "the same version only opens" "$("$app")" "Opening"
	if command -v powershell >/dev/null; then
		# The second one has to leave by itself, or its file stays in use
		sleep 5
		name=$("$app" info | sed -n 's/^name *//p')
		has "only one stays open" "$(powershell -NoProfile -Command "'open: ' + @(Get-Process | Where-Object Path -like '*\\Programs\\$name\\*').Count" | tr -d '\r')." "open: 1."
	fi
	pid=$(sed -n 's/^pid *//p' <<<"$("$app" info)")
	if command -v taskkill >/dev/null; then taskkill //PID "$pid" //T //F >/dev/null; else kill "$pid"; fi
	pid=
	for _ in $(seq 40); do curl -s "$url" >/dev/null || break; sleep 0.5; done
	! curl -s "$url" >/dev/null || fail "the app still runs"
	sleep 1
	has "goes away" "$("$app" app --remove)" "Removed"
	rm -rf "$home"
	exit 0
fi
if [ "${2:-}" = window ]; then
	if [ -n "$folder" ]; then
		log=$home/logs/app.log
		open -n "$folder" --args --port "$port" --home "$home"
		ready
		pid=$(pgrep -f "$app --port")
	else
		"$app" --port "$port" --home "$home" >"$log" 2>&1 &
		pid=$!
		ready
	fi
	shown
	has "window" "$seen" "$3"
	! grep -F "in the browser instead" "$log" || fail "the window did not open"
	kill $pid
	if [ -n "$folder" ]; then
		for _ in $(seq 40); do kill -0 $pid 2>/dev/null || break; sleep 0.5; done
		! kill -0 $pid 2>/dev/null || fail "it did not stop"
	else
		wait $pid 2>/dev/null || [ "${OS:-}" = Windows_NT ] || fail "it did not stop cleanly"
	fi
	pid=
	for _ in $(seq 40); do curl -s "$url" >/dev/null || break; sleep 0.5; done
	! curl -s "$url" >/dev/null || fail "the app still runs after the launcher stopped"
	[ "${OS:-}" = Windows_NT ] || ! pgrep -fl "$home/versions" || fail "the window is still open"
	echo "ok  window closes"
	exit 0
fi
"$app" --window=false --port "$port" --home "$home" >"$tmp/log" 2>&1 &
pid=$!
check
kill $pid
wait $pid 2>/dev/null || [ "${OS:-}" = Windows_NT ] || fail "it did not stop cleanly"
pid=
for _ in $(seq 40); do curl -s "$url" >/dev/null || break; sleep 0.5; done
! curl -s "$url" >/dev/null || fail "the app still runs after the launcher stopped"
echo "ok  stops"
[ "${2:-}" = service ] || exit 0

sudo=
[ "${OS:-}" = Windows_NT ] || sudo=sudo
service=yes
log=$($sudo "$app" status | sed -n 's/^log *//p')
$sudo "$app" install --port "$port"
has "status" "$($sudo "$app" status)" running
check
count=$(visits)
$sudo "$app" install # an update
ready
has "data after an update" "now $(visits)" "now $count"
if [ -n "$sudo" ]; then
	# Next.js changes the name of its own process, so look for the launcher
	has "not root" "$(ps -axo user=,args= | grep '[r]un --service --home')" "$(id -un)"
fi
$sudo "$app" restart
ready
echo "ok  restarts"
$sudo "$app" uninstall
sleep 3
! curl -s "$url" >/dev/null || fail "the service still runs"
echo "ok  uninstalls"
