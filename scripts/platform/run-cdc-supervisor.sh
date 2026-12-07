#!/usr/bin/env bash
set -euo pipefail

workspace="${LMS_WORKSPACE:-/mnt/c/laragon/www/lms}"
backend="$workspace/apps/backend"
catalog="${LMS_CDC_CATALOG:-$workspace/docs/migration-v3/data-catalog.mysql.json}"
source_config="${LMS_CDC_SOURCE_CONFIG:-/mnt/c/laragon/backups/lms-migration/2026-09-23/mysql-cdc.private.json}"
runtime="${LMS_CDC_RUNTIME_DIR:-/var/tmp/lms-v3-cdc-${UID}}"
capture_pid=""
apply_pid=""

cleanup() {
    local status=$?
    trap - EXIT INT TERM
    for pid in "$capture_pid" "$apply_pid"; do
        if [[ -n "$pid" ]] && kill -0 "$pid" 2>/dev/null; then
            kill -TERM "$pid" 2>/dev/null || true
        fi
    done
    for pid in "$capture_pid" "$apply_pid"; do
        if [[ -n "$pid" ]]; then
            wait "$pid" 2>/dev/null || true
        fi
    done
    exit "$status"
}
trap cleanup EXIT INT TERM

if [[ ! -r "$source_config" || ! -r "$catalog" ]]; then
    echo '{"level":"ERROR","message":"CDC private configuration or catalog is unavailable"}' >&2
    exit 2
fi

mkdir -p "$runtime"
mkdir -p "${GOCACHE:-$runtime/go-build-cache}" "${GOTMPDIR:-$runtime/go-tmp}"
chmod 700 "$runtime"
cd "$backend"
export GOFLAGS="${GOFLAGS:+$GOFLAGS }-buildvcs=false"
/usr/local/go/bin/go build -o "$runtime/capture" ./cmd/capture-mysql-deltas
/usr/local/go/bin/go build -o "$runtime/apply" ./cmd/apply-mysql-deltas
/usr/local/go/bin/go build -o "$runtime/watchdog" ./cmd/cdc-watchdog
chmod 700 "$runtime/capture" "$runtime/apply" "$runtime/watchdog"

"$runtime/capture" -source-config "$source_config" -catalog "$catalog" &
capture_pid=$!
"$runtime/apply" -catalog "$catalog" -poll-interval 2s &
apply_pid=$!

while true; do
    sleep 15
    if ! kill -0 "$capture_pid" 2>/dev/null; then
        wait "$capture_pid"
        exit $?
    fi
    if ! kill -0 "$apply_pid" 2>/dev/null; then
        wait "$apply_pid"
        exit $?
    fi
    "$runtime/watchdog" -require-capture=true -capture-max-age=30s \
        -apply-max-age=30s -backlog-max-events=250 -backlog-max-age=2m
done
