#!/bin/sh
set -eu

deploy_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
version=${1:-1.0.1}

exec docker build --pull --file "$deploy_dir/Dockerfile" --build-arg "ZELIOR_VERSION=$version" --tag "tenyon/zelior:$version" "$deploy_dir/.."
