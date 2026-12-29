SELECT current_database() AS grant_database
\gset
REVOKE CONNECT, TEMPORARY ON DATABASE :"grant_database" FROM PUBLIC;
GRANT CONNECT, TEMPORARY ON DATABASE :"grant_database" TO animalsos_runtime;

\if :{?restore_database_only}
-- Recovery must preserve and verify the archive's object ACLs.
\else
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO animalsos_runtime;

GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO animalsos_runtime;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO animalsos_runtime;
REVOKE INSERT, UPDATE, DELETE ON public.schema_migrations, public.spatial_ref_sys FROM animalsos_runtime;
\endif
