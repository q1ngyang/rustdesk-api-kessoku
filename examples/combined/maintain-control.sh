#!/bin/sh
# Run on the host. Never grant API or Agent access to the Docker socket.
set -eu
action=${1:-renew}
case "$action" in
    status|rotate|renew|rollback) ;;
    *) echo "usage: $0 [status|renew|rotate|rollback]" >&2; exit 2 ;;
esac

case "${STARRYDESK_MODE:-compose}" in
    compose)
        cd "$(dirname "$0")"
        control() { docker compose run --rm --no-deps -T prepare "$@"; }
        active() {
            running=$(docker compose ps --status running --services)
            echo "$running" | grep -qx agent && echo "$running" | grep -qx kessoku-api
        }
        reload() { docker compose restart --no-deps agent kessoku-api; }
        probe() {
            docker compose exec -T kessoku-api /app/combined-init api-ready &&
            docker compose exec -T kessoku-api /app/combined-init control-probe
        }
        acknowledge() { docker compose run --rm --no-deps -T -e "STARRYDESK_RELOADED_CA=$1" prepare control-ack; }
        ;;
    binary)
        : "${STARRYDESK_HOME:?Set the absolute path of your deployment root}"
        init=${STARRYDESK_INIT:-/usr/local/bin/combined-init}
        agent=${STARRYDESK_AGENT_UNIT:-starry-control-agent.service}
        api=${STARRYDESK_API_UNIT:-kessoku-api.service}
        control() { "$init" "$@"; }
        active() { systemctl is-active --quiet "$agent" && systemctl is-active --quiet "$api"; }
        reload() { systemctl restart "$agent" "$api"; }
        probe() { active && control control-probe; }
        acknowledge() { STARRYDESK_RELOADED_CA="$1" control control-ack; }
        ;;
    *) echo 'STARRYDESK_MODE must be compose or binary' >&2; exit 2 ;;
esac

report=$(control "control-$action")
printf '%s\n' "$report"
if [ "$action" = status ]; then exit 0; fi
case "$report" in
    *'"restart_required":false'*) exit 0 ;;
    *'"restart_required":true'*) ;;
    *) echo 'Unexpected control status' >&2; exit 1 ;;
esac
if ! active; then
    echo 'Agent or API is stopped. Start both when ready and rerun renew.' >&2
    exit 1
fi
reload
attempt=0
while [ "$attempt" -lt 15 ]; do
    if loaded=$(probe); then
        acknowledge "$loaded"
        exit 0
    fi
    attempt=$((attempt+1))
    sleep 2
done
echo 'Control plane not ready. Check Agent and API logs, then retry renew or use rollback.' >&2
exit 1
