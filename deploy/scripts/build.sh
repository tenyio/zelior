#!/bin/sh
set -eu

deploy_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
version=${1:-1.0.2}

exec docker build --file "$deploy_dir/Dockerfile" --build-arg "ZELIOR_VERSION=$version" --tag "tenyon/zelior:$version" "$deploy_dir/.."
