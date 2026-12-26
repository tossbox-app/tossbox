#!/usr/bin/env bash
# Gera os PNGs de cada tema a partir dos SVGs (precisa de rsvg-convert, do pacote librsvg2-bin).
set -euo pipefail
cd "$(dirname "$0")/../icons"
for d in */; do
  t=${d%/}
  for n in 16 24 32 48 64 128 256 512 1024; do
    rsvg-convert -w $n -h $n "$t/tossbox-$t.svg" -o "$t/tossbox-$t-$n.png"
  done
done
echo ok >&2
