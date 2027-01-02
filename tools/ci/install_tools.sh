#!/usr/bin/env bash
# Installs gitleaks, syft, osv-scanner and gosec from pinned releases, verifying SHA-256 and failing closed on a mismatch (PLT-02; A2403). Usage: install_tools.sh <dir>
set -euo pipefail
dest="${1:?destination directory}"
mkdir -p "$dest"
tmp="$(mktemp -d)"
fetch() { # name url sha256 member ("-" means the download is the binary itself)
  curl -sSL --fail --retry 5 --retry-all-errors --retry-delay 3 --max-time 300 -o "$tmp/$1.dl" "$2"
  echo "$3  $tmp/$1.dl" | sha256sum -c -
  if [ "$4" = "-" ]; then
    install -m 0755 "$tmp/$1.dl" "$dest/$1"
  else
    tar -xzf "$tmp/$1.dl" -C "$dest" "$4"
  fi
}
fetch gitleaks https://github.com/gitleaks/gitleaks/releases/download/v8.29.1/gitleaks_8.29.1_linux_x64.tar.gz \
  e4eb209d04e20339d77122a3bdf9cd41351255cfb27ebcb75e85325e04f88924 gitleaks
fetch syft https://github.com/anchore/syft/releases/download/v1.9.0/syft_1.9.0_linux_amd64.tar.gz \
  4c7db3f86a7cd86997fc37da412ac4c6031bb8d0a319a0b152791e53cd240ac4 syft
fetch osv-scanner https://github.com/google/osv-scanner/releases/download/v2.8.1/osv-scanner_linux_amd64 \
  57f5f728d1d2e5fe74c38e9e900d3ce707316b206360cfc3a798eb997d183b1f -
fetch gosec https://github.com/securego/gosec/releases/download/v2.31.0/gosec_2.31.0_linux_amd64.tar.gz \
  2b7a0a078ae4a524459181d8eec8fb993a171c6038ffc9c0b3e8d2223f0e5cf0 gosec
