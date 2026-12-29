#!/usr/bin/env bash
# Resolve the local daemon before creating test resources or exporting a build context.
require_local_drill_engine() {
  local endpoint
  if [[ ${DOCKER_HOST:-unix:///} != unix:///* ]]; then
    echo 'A local Docker socket is required for this rehearsal.' >&2
    return 1
  fi
  endpoint=$(docker context inspect --format '{{.Endpoints.docker.Host}}') || return 1
  if [[ "$endpoint" != unix:///* ]]; then
    echo 'Select a local Docker context for this rehearsal.' >&2
    return 1
  fi
  # Pin this subprocess tree even if another terminal switches contexts.
  unset DOCKER_CONTEXT BUILDX_BUILDER BUILDKIT_HOST
  export DOCKER_HOST="$endpoint"
}
