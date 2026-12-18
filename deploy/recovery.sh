#!/bin/sh
set -eu
url=http://127.0.0.1:8080/health
wait_for() {
  for i in $(seq 1 30); do
    body=$(curl --max-time 2 -s "$url" || true)
    case "$body" in
      *"\"state\":\"$1\""*) echo "$body"; return 0 ;;
    esac
    sleep 1
  done
  echo "Timed out waiting for $1. Last response: $body" >&2
  exit 1
}
wait_for ok
for service in sensor broker; do
  trap 'docker compose start "$service"' EXIT
  docker compose stop "$service"
  wait_for "${service}_unavailable"
  docker compose start "$service"
  trap - EXIT
  wait_for ok
done
