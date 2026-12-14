"""Check disposable HTTP samples against OpenAPI. Never print response data."""

import json
import sys

from check import load_contract, resolve, response_for, schema_validator


STAFF_DETAIL = ("GET", "/admin/cases/{id}", 200)
SCENARIOS = {
    "publication": ("POST", "/cases", 201),
    "replay": ("POST", "/cases", 201),
    "denied": ("POST", "/cases", 401),
    "public": ("GET", "/cases/{id}", 200),
    "participant": ("GET", "/cases/{id}", 200),
    "staff_unassigned": STAFF_DETAIL,
    "staff_assigned": STAFF_DETAIL,
    "staff_events": ("GET", "/admin/cases/{id}/events", 200),
    "staff_completed": STAFF_DETAIL,
    "staff_deleted": STAFF_DETAIL,
    "staff_operations": ("GET", "/admin/operations", 200),
}
PROJECTIONS = {"public": "PublicCase", "participant": "ParticipantCase"}


def check_response(document, validator, sample):
    name = sample["name"]
    method, path, status = sample["method"], sample["path"], sample["status"]
    if (method, path, status) != SCENARIOS[name]:
        return "operation"
    response = response_for(document, path, method.lower(), status)
    media_type = sample["content_type"].partition(";")[0].strip().lower()
    if media_type != "application/json":
        return "content_type"
    header = response["headers"]["Cache-Control"]
    if "$ref" in header:
        header = resolve(document, header["$ref"])
    if not validator.evolve(schema=header["schema"]).is_valid(sample["cache_control"]):
        return "cache_control"

    schema = response["content"][media_type]["schema"]
    error = next(validator.evolve(schema=schema).iter_errors(sample["body"]), None)
    if error:
        return error.validator
    # The same GET admits multiple grants. A valid private DTO would pass oneOf.
    if name in PROJECTIONS:
        projection = document["components"]["schemas"][PROJECTIONS[name]]
        if not validator.evolve(schema=projection).is_valid(sample["body"]):
            return "projection"
    return None


def verify(document, samples):
    validator = schema_validator(document)
    pending = set(SCENARIOS)
    for sample in samples:
        name = sample["name"]
        if name not in pending:
            return "suite failed (scenario)"
        pending.remove(name)
        failure = check_response(document, validator, sample)
        if failure:
            return f"{name} failed ({failure})"
    if pending:
        return "suite failed (missing)"
    return f"{len(samples)} passed"


def main():
    try:
        result = verify(load_contract(), json.load(sys.stdin))
    except Exception:
        # Validation exceptions can contain the entire instance, including private fields.
        result = "suite failed (input)"
    print(f"OpenAPI live responses: {result}")
    return 0 if result.endswith(" passed") else 1


if __name__ == "__main__":
    sys.exit(main())
