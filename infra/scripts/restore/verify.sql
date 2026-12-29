-- Run with psql -X -w -v ON_ERROR_STOP=1 --single-transaction against the new target.
-- Repeat after reconciliation, before any separately approved credential or login change.
\ir role.sql

DO $verify$
DECLARE
    runtime CONSTANT oid := 'animalsos_runtime'::regrole;
    db pg_database%ROWTYPE;
BEGIN
    SELECT * INTO STRICT db FROM pg_database WHERE datname = current_database();
    -- Effective runtime privileges alone cannot distinguish the default PUBLIC grants.
    IF EXISTS (
        SELECT FROM aclexplode(coalesce(db.datacl, acldefault('d', db.datdba)))
        WHERE grantee = 0
    ) OR has_schema_privilege('public', 'public', 'CREATE') THEN
        RAISE EXCEPTION 'Unexpected PUBLIC access to recovery database or schema';
    END IF;
    IF NOT has_database_privilege(runtime, db.oid, 'CONNECT')
       OR NOT has_database_privilege(runtime, db.oid, 'TEMPORARY')
       OR has_database_privilege(runtime, db.oid, 'CREATE, CONNECT WITH GRANT OPTION, TEMPORARY WITH GRANT OPTION')
       OR NOT has_schema_privilege(runtime, 'public', 'USAGE')
       OR has_schema_privilege(runtime, 'public', 'CREATE, USAGE WITH GRANT OPTION') THEN
        RAISE EXCEPTION 'Unexpected runtime database or schema privileges';
    END IF;

    -- Object access comes from the archive. Do not repair a partial or overprivileged dump.
    IF to_regclass('public.schema_migrations') IS NULL OR to_regclass('public.spatial_ref_sys') IS NULL
       OR to_regclass('public.identity_accounts') IS NULL OR to_regclass('public.cases') IS NULL THEN
        RAISE EXCEPTION 'Missing recovery schema';
    END IF;
    IF EXISTS (
        SELECT FROM pg_class c
        WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p', 'v', 'm', 'f', 'S')
          AND (
            ARRAY(SELECT privilege_type FROM aclexplode(c.relacl) WHERE grantee = runtime
                  ORDER BY privilege_type COLLATE "C")
            <> CASE
                WHEN c.relkind = 'S' THEN ARRAY['SELECT', 'USAGE']
                WHEN c.relname IN ('schema_migrations', 'spatial_ref_sys') THEN ARRAY['SELECT']
                ELSE ARRAY['DELETE', 'INSERT', 'SELECT', 'UPDATE']
            END
            OR EXISTS (SELECT FROM aclexplode(c.relacl)
                       WHERE (grantee = runtime AND is_grantable)
                          OR (grantee = 0 AND NOT (privilege_type = 'SELECT' AND c.relname IN
                              ('spatial_ref_sys', 'geography_columns', 'geometry_columns'))))
            OR EXISTS (SELECT FROM pg_attribute a, LATERAL aclexplode(a.attacl) acl
                       WHERE a.attrelid = c.oid AND acl.grantee IN (0, runtime))
          )
    ) THEN
        RAISE EXCEPTION 'Unexpected PUBLIC or runtime object privileges';
    END IF;
END
$verify$;
