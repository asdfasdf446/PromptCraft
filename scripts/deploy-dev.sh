#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
base="$HOME/.local/share/promptcraft-dev"
config="$HOME/.config/promptcraft-dev"
units="$HOME/.config/systemd/user"
host="${DEV_HOST:-127.0.0.1}"
python3 - "$host" <<'PY'
import ipaddress, sys
ip = ipaddress.IPv4Address(sys.argv[1])
if not any(ip in ipaddress.ip_network(net) for net in ("127.0.0.0/8","192.168.0.0/16","10.0.0.0/8","172.16.0.0/12")):
    raise SystemExit("DEV_HOST must be a loopback or private IPv4 address")
PY
test -x build/promptcraft
test -s frontend/dist/index.html
mkdir -p "$units" "$base"/{releases,data,backups} "$config"
envfile="$config/server.env"
if [[ ! -e "$envfile" ]]; then
  secret="$(openssl rand -hex 32)"
  printf 'SERVER_ADDR=%s:8082\nJWT_SECRET=%s\n' "$host" "$secret" >"$envfile"
fi
grep -Fxq "SERVER_ADDR=$host:8082" "$envfile" || { echo "Check DEV_HOST against $envfile" >&2; exit 1; }
release="$(mktemp -d "$base/releases/$(git rev-parse --short HEAD)-XXXXXXXX")"
install -m 700 build/promptcraft "$release/promptcraft"
install -m 600 scripts/world_backup.py "$release/world_backup.py"
cp -R frontend/dist "$release/dist"
if [[ -f "$base/data/world.db" ]]; then
  python3 scripts/world_backup.py create "$base/data/world.db" "$base/backups"
fi
install -m 600 deploy/systemd/promptcraft-dev* "$units/"
systemctl --user daemon-reload
previous="$(readlink "$base/current" || true)"
switch_release() {
  ln -s "$1" "$base/.current.$$"
  mv -Tf "$base/.current.$$" "$base/current"
}
switch_release "$release"
systemctl --user enable promptcraft-dev.service promptcraft-dev-backup.timer
systemctl --user restart promptcraft-dev.service
for i in {1..40}; do
  if curl --noproxy '*' -fs --max-time 2 "http://$host:8082/health/ready" &&
     curl --noproxy '*' -fs --max-time 2 "http://$host:8082/" >/dev/null; then
    systemctl --user start promptcraft-dev-backup.timer promptcraft-dev-backup.service
    echo "Development world ready at http://$host:8082/"
    exit 0
  fi
  sleep 0.25
done
if [[ -n "$previous" ]]; then
  switch_release "$previous"
  systemctl --user restart promptcraft-dev.service
fi
echo "Readiness failed. Inspect journalctl --user -u promptcraft-dev.service" >&2
exit 1
