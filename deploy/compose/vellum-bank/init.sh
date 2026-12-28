#!/bin/sh
# One shot (ENV-23, ENV-24, ENV-25): makes the SYNTHETIC tokens and database passwords of the vellum targets into named volumes, once; an existing file is kept. Owned by uid 65532 (the services' user),
# mode 0400. Values are never printed. Arguments: `token FILE` and `database DIR NAME HOST`, repeated.
set -eu
umask 077
random() { head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n'; }
keep() { chown 65532:65532 "$1"; chmod 0400 "$1"; }
while [ "$#" -gt 0 ]; do
  case "$1" in
    token)
      [ -s "$2" ] || random > "$2"
      keep "$2"
      shift 2 ;;
    database)
      [ -s "$2/password" ] || random > "$2/password"
      [ -s "$2/dsn" ] || printf 'postgres://%s:%s@%s:5432/%s?sslmode=disable' "$3" "$(cat "$2/password")" "$4" "$3" > "$2/dsn"
      keep "$2/password"
      keep "$2/dsn"
      shift 4 ;;
    *)
      echo "init.sh: unknown argument" >&2
      exit 2 ;;
  esac
done
