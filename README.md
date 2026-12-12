# apxc

**apxc** is the client for **apx** — Antiplex servers. Connect from any terminal, sign in (or
create an account), and use Antiplex: feed, posts, likes and comments, messages and group chats,
servers, notifications, follow and friend requests, profiles, and public/private account settings.

```
apxc 101.124.185.44              # tries port 515, then 915
apxc 73.110.41.17 -p 43647       # a specific port
```

If neither port answers: `There is no path to <host>.`
A wrong username or password: `The information entered was rejected by the apx server`.

## How it works (and why it's safe)

apxc is only the bridge. It connects, shows the *Create an Account* / *Log in as Client* menu,
sends your login to the server, and after that just relays your keyboard and the server's screen.
Everything you see after signing in is drawn by the apx server, so apxc never contains or runs any
of Antiplex's code. Admin accounts can't sign in with apxc, and there are no admin features in it.

The connection is encrypted like SSH: the server proves itself with its host key (apxc asks you
to trust it the first time and remembers it in `~/.apxc/known_hosts`, and refuses to connect if
it ever changes), a fresh X25519 key exchange is done for every connection, and everything is
encrypted with AES-256-GCM.

## Install

The repository is private, so the installer needs a GitHub token that can read it (your
`gh` login, or a fine-grained token with *Contents: read* on this repo).

**Linux / macOS**

```sh
T=$(gh auth token); curl -fsSL -H "Authorization: token $T" https://raw.githubusercontent.com/aswartzlander2-sys/apxc/main/install.sh | APXC_TOKEN=$T sh
```

**Windows (PowerShell)**

```powershell
$env:APXC_TOKEN = (gh auth token); irm -Headers @{ Authorization = "token $env:APXC_TOKEN" } https://raw.githubusercontent.com/aswartzlander2-sys/apxc/main/install.ps1 | iex
```

apxc updates itself: it checks this repo's releases at most every 6 hours (`apxc update` checks
now). Set `APXC_NO_UPDATE=1` to skip the check once.

## Commands

```
apxc <host> [-p port]     connect
apxc update               install the newest version now
apxc forget <host[:port]> forget a server's saved identity (after it was reinstalled)
apxc version
```

## Build

```sh
go build -o apxc -ldflags "-X main.Version=0.1.0" .
./build.sh 0.1.0          # all platforms + SHA256SUMS into dist/
```
