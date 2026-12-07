#!/usr/bin/env bash
set -euo pipefail

workspace="${LMS_WORKSPACE:-/mnt/c/laragon/www/lms}"
backend="$workspace/apps/backend"
source_config="${LMS_CDC_SOURCE_CONFIG:-/mnt/c/laragon/backups/lms-migration/2026-09-23/mysql-cdc.private.json}"
catalog="$workspace/docs/migration-v3/data-catalog.mysql.json"
duration="${LMS_CDC_PROOF_SECONDS:-65}"
capture_pid=""

cleanup() {
    if [[ -n "$capture_pid" ]] && kill -0 "$capture_pid" 2>/dev/null; then
        kill -TERM "$capture_pid" 2>/dev/null || true
        wait "$capture_pid" 2>/dev/null || true
    fi
}
trap cleanup EXIT INT TERM

cd "$backend"
/usr/local/go/bin/go build -o /tmp/lms-capture ./cmd/capture-mysql-deltas
/usr/local/go/bin/go build -o /tmp/lms-apply ./cmd/apply-mysql-deltas
/usr/local/go/bin/go build -o /tmp/lms-watchdog ./cmd/cdc-watchdog

/tmp/lms-capture -source-config "$source_config" -catalog "$catalog" >/tmp/lms-cdc-capture.log 2>&1 &
capture_pid=$!
sleep 12
/tmp/lms-watchdog -require-capture=true -capture-max-age=25s >/tmp/lms-cdc-health-1.json

remaining=$((duration - 12))
if (( remaining > 0 )); then
    sleep "$remaining"
fi
/tmp/lms-watchdog -require-capture=true -capture-max-age=25s >/tmp/lms-cdc-health-2.json

kill -TERM "$capture_pid"
wait "$capture_pid"
capture_pid=""

/tmp/lms-apply -catalog "$catalog" >/tmp/lms-cdc-apply.log 2>&1
/tmp/lms-watchdog -require-capture=false >/tmp/lms-cdc-health-final.json

cat /tmp/lms-cdc-health-1.json
cat /tmp/lms-cdc-health-2.json
cat /tmp/lms-cdc-health-final.json
tail -n 8 /tmp/lms-cdc-capture.log
tail -n 5 /tmp/lms-cdc-apply.log
