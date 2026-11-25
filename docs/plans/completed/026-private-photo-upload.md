# ASOS-025 — Private photo upload and verified derivatives

Status: Completed. Depends on ASOS-010 and ASOS-022.

## Purpose / Big Picture

A reporter can upload a bounded private photo for their active case. An
authorized completion binds the exact accepted bytes and queues processing.
A sandboxed worker produces immutable metadata-free output and a small preview.

## Non-Goals / Out of Scope

Derivative access and mobile photo selection are ASOS-026. Staff moderation,
real-world upload exercises and hosted R2 acceptance need separate evidence.

## Progress

- [x] 2026-11-25: Mapped the upload contract, eligibility and worker boundaries.
- [x] 2026-11-25: Verified libvips 8.16.1 with synthetic JPEG and PNG fixtures.
- [x] 2026-11-25: Implemented uploader ownership, quota, immutable completion and cleanup.
- [x] 2026-11-25: Verified the private pipeline and failure cases in Docker.

## Surprises & Discoveries

OpenAPI already defines both product routes. The API has no media registration
and the public media upload flag is off. The existing API build uses a scratch
runtime and keeps image decoding out of the API process.

## Decision Log

- 2026-11-25: Use a dedicated Docker worker for libvips with CPU, memory, time
  and scratch-disk limits. Keep output and preview private.
- 2026-11-25: Use a signed HTTPS local storage adapter for verification without
  provider credentials. Use the AWS SDK for Go v2 S3 module for the R2
  transport and its conditional creates. This server-only Apache-2.0
  dependency has no impact on the mobile clients.
- 2026-11-25: Bind immutable accepted input before queueing. Recheck live case
  and account authority when committing the result.

## Outcomes & Retrospective

The local Compose media pipeline, normalization, storage and worker checks
passed. Hosted R2, staff and responder access, and mobile photo selection have
separate acceptance checks.

## Context and Orientation

See specification sections 8 and 9.4, AC-18–20, and the upload session and
completion operations in OpenAPI.

## Architecture

The API owns reservations, permissions and idempotency. Private object storage
provides signed upload, bounded reads and create-only writes. The worker owns
decoding, retries and cleanup. Public case projections omit media.

## Plan of Work

1. Prove the image normalization adapter with synthetic fixtures.
2. Add the private storage interface, signed uploads and session persistence.
3. Bind accepted bytes and process finite, recoverable worker jobs.
4. Verify ownership, slot limits, immutable output, cleanup and late deletion.

## Concrete Steps

Add migration 0016, regenerate SQLC if the new queries use it, build the worker
image and run the operator-independent media suite with Docker.

## Validation and Acceptance

Verify format signature and real decode, declared and actual sizes, source
pixel bounds, orientation, stripped metadata, preview size, quota, upload expiry,
competing completion, overwrite and deletion during processing. Confirm
failure leaves the case usable. Record local and real-provider evidence separately.

## Risks and Mitigations

Hold no database locks while reading the object or decoding. Use generation and
lease checks before exposing a result. Track cleanup independently of case
cascade so a lost lease or removed case cannot leave raw objects indefinitely.

## Idempotence and Recovery

A session can bind at most one media record. Completion rechecks ownership on
replay. Snapshots and outputs use server-only immutable keys. Raw objects expire
through cleanup even when processing fails or a case is removed.

## Interfaces and Dependencies

Product routes create and complete an upload. A private HTTPS PUT receives only
the signed object and length. The media worker uses libvips and private storage.

## Artifacts and Notes

Local evidence: `docs/test-evidence/asos-025-private-upload.md`.
