-- DEMO only. Load once into a disposable development database after migrations.
BEGIN;
DO $$
BEGIN
    IF EXISTS (SELECT FROM public.cases) OR EXISTS (SELECT FROM public.identity_accounts)
       OR EXISTS (SELECT FROM public.service_regions) THEN
        RAISE EXCEPTION 'The Android Nearby fixture requires an empty database';
    END IF;
END $$;

INSERT INTO public.identity_accounts (id, email, locale, display_name)
VALUES ('00000000-0000-4000-8000-000000004900', 'demo-nearby@example.invalid', 'en', 'DEMO Nearby');

INSERT INTO public.service_regions (id, name, polygon, enabled, timezone, locale)
VALUES ('00000000-0000-4000-8000-000000004910', 'DEMO Nearby', ST_MakeEnvelope(0, 0, 1, 1, 4326), true, 'UTC', 'en');

-- Center the map on the newest dog. A second dog outside the viewport detects dropped bounds.
WITH examples(id, animal, age) AS (
    VALUES ('00000000-0000-4000-8000-000000004901'::uuid, 'dog', 1),
           ('00000000-0000-4000-8000-000000004902'::uuid, 'cat', 2),
           ('00000000-0000-4000-8000-000000004903'::uuid, 'dog', 3)
)
INSERT INTO public.cases (id, author_id, client_request_id, create_digest, ugc_rules_version,
    region_id, animal_type, situation, observations, urgency, status, visibility, observed_at, created_at, updated_at)
SELECT id, '00000000-0000-4000-8000-000000004900', gen_random_uuid(), decode(repeat('00', 32), 'hex'),
       'DEMO', '00000000-0000-4000-8000-000000004910', animal, 'unknown', '{}', 'standard', 'open', 'listed',
       now() - age * interval '1 minute', now() - age * interval '1 minute', now() - age * interval '1 minute'
FROM examples;

-- Deliberately cross the private and public sides of the viewport boundary.
INSERT INTO public.case_locations (case_id, exact_position, public_position, public_area, source, updated_at)
SELECT c.id, ST_Translate(center, CASE slot WHEN 1 THEN -0.2 WHEN 2 THEN 0.2 ELSE 0.001 END, 0),
       ST_Translate(center, CASE WHEN slot = 3 THEN 0.2 ELSE 0 END, 0),
       'DEMO area ' || slot, 'manual', now()
FROM public.cases c
JOIN public.service_regions r ON r.id = c.region_id
CROSS JOIN LATERAL (SELECT ST_Centroid(r.polygon) AS center, right(c.id::text, 1)::int AS slot) AS fixture
WHERE r.id = '00000000-0000-4000-8000-000000004910';
COMMIT;
