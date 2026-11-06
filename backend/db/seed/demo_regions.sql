-- Synthetic development fixture. Keep the region disabled on insertion.
INSERT INTO public.service_regions (id, name, polygon, enabled, timezone, locale)
VALUES (
    '00000000-0000-4000-8000-000000000001',
    'DEMO Region',
    'SRID=4326;POLYGON((0 0, 0.01 0, 0.01 0.01, 0 0.01, 0 0))',
    false,
    'UTC',
    'en'
)
ON CONFLICT (id) DO NOTHING;
