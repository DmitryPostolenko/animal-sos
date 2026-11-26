SET LOCAL lock_timeout = '15s';
SET LOCAL statement_timeout = '60s';

-- Serialize role setup with the versioned migration runner.
SELECT pg_advisory_xact_lock(hashtext('animal-sos:db-migrations')::bigint);

\getenv runtime_password RUNTIME_DB_PASSWORD
SELECT format('CREATE ROLE animalsos_runtime LOGIN PASSWORD %L', :'runtime_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'animalsos_runtime')
\gexec
\unset runtime_password
