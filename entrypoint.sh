#!/bin/sh
set -e

mkdir -p /config

if [ -n "${PUID:-}" ] && [ -n "${PGID:-}" ]; then
  chown -R "${PUID}:${PGID}" /config 2>/dev/null || true
  exec su-exec "${PUID}:${PGID}" /usr/local/bin/gotohp "$@"
fi

exec /usr/local/bin/gotohp "$@"
