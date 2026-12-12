#!/bin/sh
# apxc installer (Linux and macOS). apxc is the client for apx (Antiplex) servers.
#
# The repository is private, so the installer needs a GitHub token that can read it:
#   T=$(gh auth token)   # or a fine-grained token with "Contents: read" on aswartzlander2-sys/apxc
#   curl -fsSL -H "Authorization: token $T" https://raw.githubusercontent.com/aswartzlander2-sys/apxc/main/install.sh | APXC_TOKEN=$T sh
#
# The token is saved in ~/.apxc/token (only you can read it) so apxc can update itself.
# Options: APXC_BIN_DIR=/path (default /usr/local/bin as root, else ~/.local/bin), APXC_VERSION=v0.1.0
set -eu
REPO="aswartzlander2-sys/apxc"

if [ -t 1 ]; then B=$(printf '\033[1m'); D=$(printf '\033[90m'); G=$(printf '\033[92m'); R=$(printf '\033[91m'); N=$(printf '\033[0m'); else B=; D=; G=; R=; N=; fi
say()  { printf '  %s\n' "$*"; }
ok()   { printf '  %s✔%s %s\n' "$G" "$N" "$*"; }
die()  { printf '\n  %s✘ %s%s\n\n' "$R" "$*" "$N" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }
# The Antiplex logo, shaded grey → white (plain when there's no colour terminal)
logo() {
  i=0
  for l in \
'   ██████╗             ██╗     ██╗           ██╗' \
'  ██╔═══██╗ ███████╗ ████████╗ ╚═╝ ███████╗  ██║   ████╗   ███╗ ███╗' \
'  ████████║ ██╔═══██╗╚═██╔═══╝ ██╗ ██╔═══██╗ ██║ ████████╗ ╚██████╔╝' \
'  ██╔═══██║ ██║   ██║  ██║     ██║ ██║   ██║ ██║ ██╔═════╝ ██╔═══██╗' \
'  ██║   ██║ ██║   ██║  ╚█████╗ ██║ ███████╔╝ ██║ ╚███████╗ ██║   ██║' \
'  ╚═╝   ╚═╝ ╚═╝   ╚═╝   ╚════╝ ╚═╝ ██╔════╝  ╚═╝  ╚══════╝ ╚═╝   ╚═╝' \
'                                   ██║' \
'                                   ╚═╝'; do
    if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then v=$((130 + i * 17)); printf '  \033[38;2;%d;%d;%dm%s\033[0m\n' "$v" "$v" "$v" "$l"
    else printf '  %s\n' "$l"; fi
    i=$((i + 1))
  done
}

printf '\n'; logo
printf '  %sapxc installer · the client for apx servers%s\n\n' "$D" "$N"

TOKEN="${APXC_TOKEN:-${GH_TOKEN:-${GITHUB_TOKEN:-}}}"
[ -z "$TOKEN" ] && have gh && TOKEN=$(gh auth token 2>/dev/null || true)
[ -z "$TOKEN" ] && die "A GitHub token is needed (the repo is private). Run: T=\$(gh auth token) and pass APXC_TOKEN=\$T to this script."

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in linux|darwin) ;; *) die "Unsupported system: $os (on Windows use install.ps1)." ;; esac
arch=$(uname -m)
case "$arch" in x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; armv7l|armv7|armv6l) arch=arm ;; *) die "Unsupported CPU: $arch" ;; esac
name="apxc-$os-$arch"

have curl || die "curl is required."
api() { curl -fsSL -H "Authorization: Bearer $TOKEN" -H "Accept: application/vnd.github+json" "https://api.github.com/repos/$REPO/$1"; }
if [ -n "${APXC_VERSION:-}" ]; then rel=$(api "releases/tags/$APXC_VERSION") || die "Release $APXC_VERSION not found."
else rel=$(api "releases/latest") || die "Could not read releases (is the token allowed to read $REPO?)."; fi
tag=$(printf '%s' "$rel" | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -1)
# the asset's API URL: the "url" line that comes right before our asset's "name"
url=$(printf '%s' "$rel" | tr ',' '\n' | awk -v n="\"$name\"" '/"url":/ {u=$0} /"name":/ && index($0, n) {print u; exit}' | sed 's/.*"url": *"\([^"]*\)".*/\1/')
[ -n "$url" ] || die "Release $tag has no build for $os/$arch."
sums=$(printf '%s' "$rel" | tr ',' '\n' | awk '/"url":/ {u=$0} /"name": *"SHA256SUMS"/ {print u; exit}' | sed 's/.*"url": *"\([^"]*\)".*/\1/')

say "Installing apxc ${tag#v} for $os/$arch"
tmp=$(mktemp -d 2>/dev/null || mktemp -d -t apxc)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL -H "Authorization: Bearer $TOKEN" -H "Accept: application/octet-stream" "$url" -o "$tmp/apxc" || die "Download failed."
if [ -n "$sums" ]; then
  curl -fsSL -H "Authorization: Bearer $TOKEN" -H "Accept: application/octet-stream" "$sums" -o "$tmp/SUMS" || die "Checksum download failed."
  want=$(grep " $name\$" "$tmp/SUMS" | cut -d' ' -f1)
  if have sha256sum; then got=$(sha256sum "$tmp/apxc" | cut -d' ' -f1); else got=$(shasum -a 256 "$tmp/apxc" | cut -d' ' -f1); fi
  [ "$want" = "$got" ] || die "Checksum mismatch: the download is damaged or was changed."
  ok "downloaded and verified"
fi
chmod 755 "$tmp/apxc"

if [ -n "${APXC_BIN_DIR:-}" ]; then dest="$APXC_BIN_DIR"
elif [ "$(id -u)" = 0 ]; then dest=/usr/local/bin
else dest="$HOME/.local/bin"; fi
mkdir -p "$dest"
mv "$tmp/apxc" "$dest/apxc"
ln -sf apxc "$dest/axpc" 2>/dev/null || true   # the easy typo works too
ok "installed $dest/apxc (axpc works too)"

mkdir -p "$HOME/.apxc" && chmod 700 "$HOME/.apxc"
umask 077; printf '%s\n' "$TOKEN" > "$HOME/.apxc/token"
ok "auto-update turned on (token saved in ~/.apxc/token)"

case ":$PATH:" in *":$dest:"*) ;; *)
  say "${D}Add $dest to your PATH, e.g.: echo 'export PATH=\"$dest:\$PATH\"' >> ~/.profile && . ~/.profile$N" ;;
esac
printf '\n  Connect with:  %sapxc <server>%s   (or  %sapxc <server> -p <port>%s)\n\n' "$B" "$N" "$B" "$N"
