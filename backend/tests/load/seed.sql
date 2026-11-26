-- Only the fresh, private Compose project can use this fixture.
DO $$
BEGIN
    IF current_database() <> 'asos_load' OR EXISTS (SELECT FROM public.identity_accounts)
        OR EXISTS (SELECT FROM public.cases) OR EXISTS (SELECT FROM public.service_regions)
    THEN RAISE EXCEPTION 'Pilot load requires a fresh dedicated database'; END IF;
END $$;

CREATE FUNCTION pg_temp.actor(i integer) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$
    SELECT ('10000000-0000-4000-8000-' || lpad(i::text, 12, '0'))::uuid
$$;
CREATE FUNCTION pg_temp.case_id(i integer) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$
    SELECT ('20000000-0000-4000-8000-' || lpad(i::text, 12, '0'))::uuid
$$;

INSERT INTO public.service_regions(id,name,polygon,enabled,timezone,locale,policy_config)
VALUES ('30000000-0000-4000-8000-000000000001','DEMO pilot fixture',
    ST_MakeEnvelope(-145,-38,-144,-37,4326),true,'Etc/UTC','en','{"public_grid_m":1000}');

INSERT INTO public.identity_accounts(id,email,locale,responder_verified)
SELECT pg_temp.actor(i), 'pilot-' || i || '@example.invalid','en',true FROM generate_series(1,500) i;
INSERT INTO public.identity_document_acceptances
SELECT id,'demo-terms-v1','demo-privacy-v1',now() FROM public.identity_accounts;
INSERT INTO public.responder_profiles(user_id,region_id,verification_status,display_name,verification_contact_type,
    verification_contact_value,area_center,radius_m,animal_types,requested_capabilities,approved_capabilities,
    availability,created_at,updated_at)
SELECT pg_temp.actor(i),r.id,'approved','DEMO pilot responder','email','pilot-' || i || '@example.invalid',
    CASE WHEN i<=50 THEN ST_Point(-144.5,-37.5,4326) ELSE ST_Point(-144.1,-37.1,4326) END,
    5000,ARRAY['dog'],ARRAY['basic_assistance'],ARRAY['basic_assistance'],'available',now(),now()
FROM generate_series(1,500) i CROSS JOIN public.service_regions r;

INSERT INTO public.cases(id,author_id,client_request_id,create_digest,ugc_rules_version,region_id,
    animal_type,situation,observations,urgency,status,visibility,observed_at,created_at,updated_at,closed_at,outcome)
SELECT pg_temp.case_id(i),pg_temp.actor(51+i%450),gen_random_uuid(),sha256(uuid_send(gen_random_uuid())),
    'demo-ugc-v1',r.id,'dog','injured','{}','standard',CASE WHEN i<=1000 THEN 'open' ELSE 'completed' END,
    'listed',t,t,t,CASE WHEN i>1000 THEN t END,CASE WHEN i>1000 THEN 'assistance_provided' END
FROM generate_series(1,10000) i CROSS JOIN public.service_regions r
CROSS JOIN LATERAL (SELECT now()-interval '2 days'-i*interval '1 second' AS t) stamp;

INSERT INTO public.case_locations(case_id,exact_position,public_position,source,private_landmark,updated_at)
SELECT pg_temp.case_id(i), ST_Point(-144.5142 + (i%10)*0.002,-37.5123 + (i/10%10)*0.002,4326),
    ST_Point(-144.51 + (i%10/5)*0.01,-37.51 + (i/10%10/5)*0.01,4326),'manual','DEMO private landmark',now()
FROM generate_series(1,10000) i;
INSERT INTO public.case_private_details(case_id,description,reporter_is_nearby)
SELECT id,'DEMO private observation',true FROM public.cases;
-- Keep the optional stress profile identical to its original 1k open/9k closed dataset.
\if :foreground
UPDATE public.cases c SET author_id=pg_temp.actor(i),status='accepted',version=2,closed_at=NULL,
    outcome=NULL,updated_at=now()-interval '1 minute'
FROM generate_series(1,20) i WHERE c.id=pg_temp.case_id(1000+i);
INSERT INTO public.case_assignments(case_id,responder_id,started_at)
SELECT pg_temp.case_id(1000+i),pg_temp.actor(20+i),now()-interval '1 minute' FROM generate_series(1,20) i;
INSERT INTO public.case_events(case_id,sequence,type,actor_id,visibility_class,created_at,assignment_id)
SELECT case_id,2,'assigned',responder_id,'public',started_at,id FROM public.case_assignments;
WITH events AS (
    INSERT INTO public.case_events(case_id,sequence,type,actor_id,visibility_class,safe_payload,created_at,assignment_id)
    SELECT case_id,3,'message_sent',responder_id,'staff',jsonb_build_object('message_id',gen_random_uuid()),now(),id
    FROM public.case_assignments RETURNING *
)
INSERT INTO public.case_messages(id,case_id,assignment_id,event_id,sender_id,client_message_id,command_digest,plain_text,sent_at)
SELECT (safe_payload->>'message_id')::uuid,case_id,assignment_id,id,actor_id,gen_random_uuid(),
    sha256(uuid_send(gen_random_uuid())),'DEMO synthetic coordination message',created_at FROM events;
\endif

INSERT INTO public.case_events(case_id,sequence,type,actor_id,visibility_class,created_at)
SELECT id,1,'created',author_id,'public',created_at FROM public.cases;
INSERT INTO public.case_events(case_id,sequence,type,actor_id,visibility_class,created_at)
SELECT id,2,'completed',author_id,'public',closed_at FROM public.cases WHERE closed_at IS NOT NULL;
ANALYZE;
