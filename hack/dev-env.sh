#!/usr/bin/env bash
# Source from repository scripts; explicit environment overrides take precedence.
export BOOTC_FIXTURE_CLUSTER_NAME=${BOOTC_FIXTURE_CLUSTER_NAME:-bootc-fixture-tracer}
export BOOTC_FIXTURE_STATE_DIR=${BOOTC_FIXTURE_STATE_DIR:-${XDG_STATE_HOME:-$HOME/.local/state}/bootc-volume-populator/fixture}
export GOPATH=${GOPATH:-${XDG_CACHE_HOME:-$HOME/.cache}/bootc-volume-populator/go}
export GOMODCACHE=${GOMODCACHE:-$GOPATH/pkg/mod}
export GOCACHE=${GOCACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/bootc-volume-populator/go-build}
export GOTOOLCHAIN=go1.27.3
