CREATE EXTENSION IF NOT EXISTS postgis WITH SCHEMA public;

CREATE TABLE public.service_regions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK (btrim(name) <> ''),
    polygon geometry(Polygon, 4326) NOT NULL,
    enabled boolean NOT NULL DEFAULT false,
    timezone text NOT NULL CHECK (btrim(timezone) <> ''),
    operator_hours jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(operator_hours) = 'object'),
    locale text NOT NULL CHECK (btrim(locale) <> ''),
    policy_config jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(policy_config) = 'object'),
    CONSTRAINT service_regions_polygon_valid CHECK (
        NOT ST_IsEmpty(polygon)
        AND ST_IsValid(polygon, 0)
        AND ST_XMin(polygon) >= -180
        AND ST_XMax(polygon) <= 180
        AND ST_YMin(polygon) >= -90
        AND ST_YMax(polygon) <= 90
    )
);

CREATE INDEX service_regions_polygon_gist ON public.service_regions USING gist (polygon);
