# Private Android pilot ingress

## Deployment inputs

The private overlay uses the existing Caddy routes for two host loopback
listeners. The API listener serves `/api/v1/` and returns 404 for staff API
paths, health endpoints and the operator site. The operator listener serves
the staff web app. The backend, database and worker stay on Docker networks.

For an authorized private staging rollout, use
`infra/compose.prod.yaml` followed by `infra/compose.private-ingress.yaml`
and an environment file outside Git. Keep a separate project and secrets
directory for staging. Follow the [deployment runbook](deployment.md) for
database, journal, backup and provider inputs. Use the actual host name
in `ANIMAL_SOS_API_HOST`. Set `ANIMAL_SOS_ADMIN_HOST` to the operator host
including its HTTPS port. The overlay serves HTTP only on host loopback.
Serve manages TLS at the private network boundary.

On the chosen host, configure the tailnet policy before enabling Serve.
Grant testers access to the node's TCP port 443 and operators access to
8443. Check existing grants for broader access because grants are additive.
Keep staff authorization on the operator site. Use a neutral host name
because certificate names appear in public Certificate Transparency logs.

With the default loopback ports and an approved tailnet, the host targets are:

```sh
tailscale serve --bg --https=443 http://127.0.0.1:18088
tailscale serve --bg --https=8443 http://127.0.0.1:18089
```

Use the actual `https://<node>.<tailnet>.ts.net` origin in Android and the
same hostname with `:8443` as the operator origin. Verify API access from
an invited Android device, refusal from outside the tailnet and refusal
at the operator port for a tester. Review sign-in rate limits with the
pilot cohort since the loopback proxy can aggregate client addresses.
The operator's separate login remains required.

For a shared source address, plan for both initial requests and resends.
The default is 30 sends and 100 verification attempts per IP per hour.
A conservative arrival wave of ten people with one resend each uses 20 sends.
Reserve the rest for operational access and unexpected retries. Count existing
traffic before inviting the next group. Verify that the selected proxy path
and a monitored mailbox work for the whole group. If a rate limit is reached,
respect Retry-After and stagger arrivals. Keep address and device protections
enabled and trust only explicitly configured proxies.
[Tailscale Serve CLI](https://tailscale.com/docs/reference/tailscale-cli/serve)
· [Tailscale HTTPS](https://tailscale.com/docs/how-to/set-up-https-certificates)

## Local Docker rehearsal

Prepare synthetic exported policies using the
[Android runbook](android-pilot.md#policy-input). In a local Compose env
file, set `ANIMAL_SOS_TERMS_VERSION`, `ANIMAL_SOS_PRIVACY_VERSION` and
`ANIMAL_SOS_UGC_VERSION` to the exported revisions. Set
`ANIMAL_SOS_ADMIN_PORT=18089` for the local operator origin and choose an
unused loopback `ANIMAL_SOS_MAILPIT_PORT`. For case publication set
`ANIMAL_SOS_REPORTS_ENABLED=true`. Use only synthetic cases in this stack.

```sh
stack=(docker compose -p animal-sos-ingress-rehearsal --env-file "$rehearsal_env" \
  -f infra/compose.dev.yaml -f infra/compose.pilot-rehearsal.yaml \
  -f infra/compose.private-ingress.yaml)
"${stack[@]}" up --build --wait rehearsal-tls
"${stack[@]}" exec -T rehearsal-tls \
  cat /data/caddy/pki/authorities/local/root.crt > "$rehearsal_ca"
curl --fail --silent --show-error --cacert "$rehearsal_ca" \
  --resolve api.animalsos.test:18443:127.0.0.1 \
  https://api.animalsos.test:18443/api/v1/config |
  python3 scripts/pilot-policies.py verify "$exported_policies"
```

Enable shell pipe failure propagation when running the version check.
The TLS gateway simulates the Serve hop. Use the CA only for that local
test hostname. The tester endpoint must return 404 for the dashboard,
`/readyz`, `/account-deletion`, `/api/v1/admin` and its descendants.
Open the operator dashboard and deletion page at `http://localhost:18089`.
If you change the operator port, set both `ANIMAL_SOS_ADMIN_PORT` and
`ANIMAL_SOS_PILOT_OPERATOR_PORT` to the same value. Mailpit stays on its
separate loopback port. The emulator can read synthetic messages on
`https://10.0.2.2:18444`. This uses a distinct loopback TLS listener with
read-only Mailpit search and message routes. The tester API listener does
not serve these routes.

For Android publication, run the seed service and enable the synthetic region
in the disposable database. Use point `0.005, 0.005` in this fixture. Build for
`https://api.animalsos.test:18443`. The dedicated emulator probe maps
`api.animalsos.test` to the host at `10.0.2.2` and trusts the test CA for
that hostname and the separate Mailpit IP. Keep the test DNS and CA
override in a scratch copy. Verify the regular release rejects the test CA
before installing the scratch copy. Run the trusted instrumentation with
the same local signer as the scratch app.

```sh
adb -s "$emulator_serial" shell am instrument -w \
  -e class 'dev.animalsos.spike.PilotPoliciesTest#readsBundledPoliciesAndPublishesAfterAcceptance' \
  -e pilotPolicyProbe trusted -e pilotPolicyMailpitPort 18444 \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

Check for `OK (1 test)`. Reset the test environment after use.
[Android local evidence](../test-evidence/asos-039-private-pilot-ingress.md)

Stop with `"${stack[@]}" stop` to preserve that project's synthetic records.
