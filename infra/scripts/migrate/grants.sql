REVOKE CONNECT, TEMPORARY ON DATABASE animalsos FROM PUBLIC;
GRANT CONNECT, TEMPORARY ON DATABASE animalsos TO animalsos_runtime;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO animalsos_runtime;

GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO animalsos_runtime;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO animalsos_runtime;
REVOKE INSERT, UPDATE, DELETE ON public.schema_migrations, public.spatial_ref_sys FROM animalsos_runtime;
