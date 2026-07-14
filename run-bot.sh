#!/usr/bin/env bash
set -u

cd "$(dirname "$0")"

while true; do
  node bot.js
  code=$?
  echo "[bot] process exited with code ${code}. restart in 2s..."
  sleep 2
done
