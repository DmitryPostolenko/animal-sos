-- Run with psql --single-transaction. Production role setup and grants share this transaction.
\set ON_ERROR_STOP on
SET LOCAL lock_timeout = '15s';
SET LOCAL statement_timeout = '60s';
SET LOCAL search_path = pg_catalog, public;

SELECT pg_advisory_xact_lock(hashtext('animal-sos:db-migrations')::bigint);

-- Hash and execute the very same bytes. This is client-side COPY, not server-side COPY PROGRAM.
CREATE TEMP TABLE migration_source (
    version integer PRIMARY KEY CHECK (version >= 0),
    payload text NOT NULL CHECK (payload <> ''),
    sha256 text GENERATED ALWAYS AS (encode(sha256(decode(payload, 'base64')), 'hex')) STORED
) ON COMMIT DROP;
\copy pg_temp.migration_source (version, payload) FROM PROGRAM 'sh /migrations/source.sh'

CREATE TABLE IF NOT EXISTS public.schema_migrations (
    version integer PRIMARY KEY CHECK (version > 0),
    applied_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);
LOCK TABLE public.schema_migrations IN SHARE ROW EXCLUSIVE MODE;

DO $migrate$
DECLARE
    item record;
    legacy_count integer;
BEGIN
    DELETE FROM pg_temp.migration_source WHERE version = 0 AND payload = 'complete';
    IF NOT FOUND THEN
        RAISE EXCEPTION 'Incomplete migration source';
    END IF;
    IF (SELECT count(*) = 0 OR count(*) <> max(version) FROM pg_temp.migration_source) THEN
        RAISE EXCEPTION 'Migration source is empty or has a version gap';
    END IF;
    IF (SELECT count(*) <> coalesce(max(version), 0) FROM public.schema_migrations) THEN
        RAISE EXCEPTION 'Applied migration ledger has a version gap';
    END IF;

    -- Only rows that already existed in the original two-column ledger are grandfathered.
    IF (
        SELECT array_agg(attname ORDER BY attnum) FROM pg_attribute
        WHERE attrelid = 'public.schema_migrations'::regclass AND attnum > 0 AND NOT attisdropped
    ) = ARRAY['version', 'applied_at']::name[] THEN
        ALTER TABLE public.schema_migrations
            ADD COLUMN sha256 text,
            ADD COLUMN legacy_unverified boolean NOT NULL DEFAULT true;
        ALTER TABLE public.schema_migrations
            ALTER COLUMN legacy_unverified SET DEFAULT false,
            ADD CONSTRAINT migration_digest_origin CHECK (
                (legacy_unverified AND sha256 IS NULL) OR
                (NOT legacy_unverified AND sha256 IS NOT NULL AND sha256 ~ '^[0-9a-f]{64}$')
            );
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = 'public.schema_migrations'::regclass AND conname = 'migration_digest_origin'
            AND contype = 'c' AND convalidated
    ) OR (
        SELECT count(*) FROM pg_attribute
        WHERE attrelid = 'public.schema_migrations'::regclass AND NOT attisdropped
            AND ((attname = 'sha256' AND atttypid = 'text'::regtype) OR
                 (attname = 'legacy_unverified' AND atttypid = 'boolean'::regtype AND attnotnull))
    ) <> 2 THEN
        RAISE EXCEPTION 'Incomplete migration integrity metadata';
    END IF;

    -- Verify the entire recorded history before starting even one pending migration.
    legacy_count := 0;
    FOR item IN
        SELECT applied.*, source.sha256 AS available
        FROM public.schema_migrations AS applied
        LEFT JOIN pg_temp.migration_source AS source USING (version)
        ORDER BY applied.version
    LOOP
        IF item.available IS NULL THEN
            RAISE EXCEPTION 'Missing applied migration %', item.version;
        ELSIF item.legacy_unverified THEN
            legacy_count := legacy_count + 1;
        ELSIF item.sha256 IS DISTINCT FROM item.available THEN
            RAISE EXCEPTION 'Applied migration % SHA-256 mismatch', item.version;
        END IF;
    END LOOP;
    IF legacy_count > 0 THEN
        RAISE WARNING 'legacy-unverified migrations: %; no historical digest was recorded', legacy_count;
    END IF;

    -- Plain UTF-8 SQL only. EXECUTE inside this atomic block cannot commit a partial script.
    FOR item IN
        SELECT source.* FROM pg_temp.migration_source AS source
        WHERE NOT EXISTS (SELECT 1 FROM public.schema_migrations WHERE version = source.version)
        ORDER BY source.version
    LOOP
        EXECUTE convert_from(decode(item.payload, 'base64'), 'UTF8');
        INSERT INTO public.schema_migrations (version, sha256) VALUES (item.version, item.sha256);
    END LOOP;
END
$migrate$;
