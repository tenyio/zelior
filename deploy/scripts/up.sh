#!/bin/sh
set -eu

deploy_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
env_file=${1:-"$deploy_dir/.env.production"}

exec docker compose --env-file "$env_file" --file "$deploy_dir/compose.yaml" up --wait --wait-timeout 120
