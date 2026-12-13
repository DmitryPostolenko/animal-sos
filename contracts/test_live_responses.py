"""Regression tests for the live response gate using synthetic values only."""

import json
import unittest
from pathlib import Path

from check import load_contract, schema_validator
from live_responses import SCENARIOS, check_response, verify


def sample(name, body):
    method, path, status = SCENARIOS[name]
    return dict(name=name, method=method, path=path, status=status, body=body,
                content_type="application/json; charset=utf-8", cache_control="private, no-store")


class ResponseTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.document = load_contract()
        cls.validator = schema_validator(cls.document)
        examples = json.loads(Path("examples/wire.json").read_text())
        cls.eligible = next(f["value"] for f in examples
                            if f["valid"] and f.get("schema") == "#/components/schemas/PreAcceptCase")
        fields = cls.document["components"]["schemas"]["PublicCase"]["properties"]
        cls.public = {key: value for key, value in cls.eligible.items() if key in fields}

    def check(self, response):
        return check_response(self.document, self.validator, response)

    def test_grant_is_stricter_than_route_union(self):
        self.assertIsNone(self.check(sample("public", self.public)))
        self.assertEqual(self.check(sample("public", self.eligible)), "projection")
        self.assertEqual(self.check(sample("participant", self.public)), "projection")
        self.assertEqual(self.check(sample("public", dict(self.public, reporter_id=None))), "oneOf")

    def test_operation_and_headers(self):
        for field, value in [("method", "POST"), ("path", "/cases"), ("status", 404),
                             ("content_type", "text/plain"), ("cache_control", "public")]:
            with self.subTest(field=field):
                self.assertIsNotNone(self.check({**sample("public", self.public), field: value}))

    def test_error_route_uses_referenced_schema(self):
        self.assertEqual(self.check(sample("denied", {"error": {}})), "required")

    def test_completion_retains_note_until_redacted(self):
        body = dict(self.public, status="completed", version=3, region_id=self.public["id"],
                    observations=["cannot_stand"], urgency="urgent", response_state="closed",
                    location=None, location_updated_at=None, private_landmark=None, description=None,
                    reporter_is_nearby=False, assignment=None, media=[], closed_at=self.public["updated_at"],
                    outcome="handed_over", cancel_reason=None, related_case_id=None, duplicate_of_case_id=None,
                    visibility="hidden", moderation_state="blocked", dispatch_generation=1)
        for reporter, note, valid in [(self.public["id"], "DEMO", True), (None, None, True),
                                      (self.public["id"], None, False), (None, "DEMO", False)]:
            case = dict(body, reporter_id=reporter, outcome_note=note)
            self.assertEqual(self.check(sample("staff_completed", case)) is None, valid)

    def test_suite_cannot_skip_duplicate_or_echo_unknown_samples(self):
        public = sample("public", self.public)
        self.assertEqual(verify(self.document, [public]), "suite failed (missing)")
        for extra in [public, {"name": "untrusted"}]:
            self.assertEqual(verify(self.document, [public, extra]), "suite failed (scenario)")
