-- Run with psql --single-transaction and ON_ERROR_STOP=1.
SET LOCAL lock_timeout = '15s';
SET LOCAL statement_timeout = '60s';
SET LOCAL search_path = pg_catalog, public;

SELECT pg_advisory_xact_lock(hashtext('animal-sos:db-migrations')::bigint);

CREATE TABLE IF NOT EXISTS public.schema_migrations (
    version integer PRIMARY KEY CHECK (version > 0),
    applied_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 1
) AS apply_0001 \gset

\if :apply_0001
    \ir versions/0001_extensions_regions.sql
    INSERT INTO public.schema_migrations (version) VALUES (1);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 2
) AS apply_0002 \gset

\if :apply_0002
    \ir versions/0002_identity.sql
    INSERT INTO public.schema_migrations (version) VALUES (2);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 3
) AS apply_0003 \gset

\if :apply_0003
    \ir versions/0003_staff_audit.sql
    INSERT INTO public.schema_migrations (version) VALUES (3);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 4
) AS apply_0004 \gset

\if :apply_0004
    \ir versions/0004_regional_contacts.sql
    INSERT INTO public.schema_migrations (version) VALUES (4);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 5
) AS apply_0005 \gset

\if :apply_0005
    \ir versions/0005_cases_idempotency_outbox.sql
    INSERT INTO public.schema_migrations (version) VALUES (5);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 6
) AS apply_0006 \gset

\if :apply_0006
    \ir versions/0006_case_views.sql
    INSERT INTO public.schema_migrations (version) VALUES (6);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 7
) AS apply_0007 \gset

\if :apply_0007
    \ir versions/0007_follows_observations.sql
    INSERT INTO public.schema_migrations (version) VALUES (7);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 8
) AS apply_0008 \gset

\if :apply_0008
    \ir versions/0008_responder_verification.sql
    INSERT INTO public.schema_migrations (version) VALUES (8);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 9
) AS apply_0009 \gset

\if :apply_0009
    \ir versions/0009_case_assignments.sql
    INSERT INTO public.schema_migrations (version) VALUES (9);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 10
) AS apply_0010 \gset

\if :apply_0010
    \ir versions/0010_case_outcomes.sql
    INSERT INTO public.schema_migrations (version) VALUES (10);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 11
) AS apply_0011 \gset

\if :apply_0011
    \ir versions/0011_case_messages.sql
    INSERT INTO public.schema_migrations (version) VALUES (11);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 12
) AS apply_0012 \gset

\if :apply_0012
    \ir versions/0012_pair_blocks.sql
    INSERT INTO public.schema_migrations (version) VALUES (12);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 13
) AS apply_0013 \gset

\if :apply_0013
    \ir versions/0013_in_app_notifications.sql
    INSERT INTO public.schema_migrations (version) VALUES (13);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 14
) AS apply_0014 \gset

\if :apply_0014
    \ir versions/0014_device_push.sql
    INSERT INTO public.schema_migrations (version) VALUES (14);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 15
) AS apply_0015 \gset

\if :apply_0015
    \ir versions/0015_operator_tasks.sql
    INSERT INTO public.schema_migrations (version) VALUES (15);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 16
) AS apply_0016 \gset

\if :apply_0016
    \ir versions/0016_media.sql
    INSERT INTO public.schema_migrations (version) VALUES (16);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 17
) AS apply_0017 \gset

\if :apply_0017
    \ir versions/0017_media_access.sql
    INSERT INTO public.schema_migrations (version) VALUES (17);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 18
) AS apply_0018 \gset

\if :apply_0018
    \ir versions/0018_reports.sql
    INSERT INTO public.schema_migrations (version) VALUES (18);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 19
) AS apply_0019 \gset

\if :apply_0019
    \ir versions/0019_moderation.sql
    INSERT INTO public.schema_migrations (version) VALUES (19);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 20
) AS apply_0020 \gset

\if :apply_0020
    \ir versions/0020_deletion_auth.sql
    INSERT INTO public.schema_migrations (version) VALUES (20);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 21
) AS apply_0021 \gset

\if :apply_0021
    \ir versions/0021_deletion_retention.sql
    INSERT INTO public.schema_migrations (version) VALUES (21);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 22
) AS apply_0022 \gset

\if :apply_0022
    \ir versions/0022_bound_notification_eligibility.sql
    INSERT INTO public.schema_migrations (version) VALUES (22);
\endif

SELECT NOT EXISTS (
    SELECT 1 FROM public.schema_migrations WHERE version = 23
) AS apply_0023 \gset

\if :apply_0023
    \ir versions/0023_volunteer_onboarding.sql
    INSERT INTO public.schema_migrations (version) VALUES (23);
\endif
