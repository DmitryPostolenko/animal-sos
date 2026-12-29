-- Only a previously provisioned, inactive role is acceptable on the isolated cluster.
SET LOCAL search_path = pg_catalog;
DO $role$
DECLARE
    runtime oid;
BEGIN
    SELECT oid INTO runtime FROM pg_roles
    WHERE rolname = 'animalsos_runtime' AND NOT rolcanlogin AND NOT rolsuper
      AND NOT rolcreatedb AND NOT rolcreaterole AND NOT rolreplication AND NOT rolbypassrls;
    IF runtime IS NULL
       OR EXISTS (SELECT FROM pg_auth_members WHERE roleid = runtime OR member = runtime)
       OR EXISTS (SELECT FROM pg_db_role_setting WHERE setrole = runtime)
       OR EXISTS (SELECT FROM pg_shdepend WHERE refclassid = 'pg_authid'::regclass
                  AND refobjid = runtime AND deptype = 'o')
       OR EXISTS (SELECT FROM pg_stat_activity WHERE usesysid = runtime) THEN
        RAISE EXCEPTION 'Expected an inactive, unprivileged NOLOGIN runtime role';
    END IF;
END
$role$;
