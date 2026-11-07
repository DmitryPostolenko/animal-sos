"""Validate the product contract and its synthetic wire examples."""

import json
from pathlib import Path

import yaml
from jsonschema import Draft202012Validator
from openapi_spec_validator import OpenAPIV31SpecValidator
from referencing import Registry
from referencing.jsonschema import DRAFT202012


ROOT_URI = "urn:animal-sos:openapi"
METHODS = {"get", "post", "patch", "put", "delete", "head", "options", "trace"}


class UniqueKeysLoader(yaml.SafeLoader):
    def construct_mapping(self, node, deep=False):
        keys = set()
        for key_node, _ in node.value:
            key = self.construct_object(key_node, deep=deep)
            if key in keys:
                raise ValueError(f"Duplicate YAML key {key!r} at {key_node.start_mark}")
            keys.add(key)
        return super().construct_mapping(node, deep=deep)


def nodes(value):
    if isinstance(value, dict):
        yield value
        for child in value.values():
            yield from nodes(child)
    elif isinstance(value, list):
        for child in value:
            yield from nodes(child)


def resolve(document, ref):
    if not ref.startswith("#/"):
        raise ValueError(f"Expected a local JSON pointer, found {ref}")
    target = document
    for part in ref[2:].split("/"):
        target = target[part.replace("~1", "/").replace("~0", "~")]
    return target


def verify_operations(document):
    count = 0
    for path, item in document["paths"].items():
        for method, operation in item.items():
            if method not in METHODS:
                continue
            count += 1
            label = f"{method.upper()} {path}"
            security = operation["security"]
            if path.startswith("/admin/") and not path.startswith("/admin/auth/"):
                required = {"StaffSession"} if method == "get" else {"StaffSession", "StaffCSRF"}
                if not security or any(not required <= set(option) for option in security):
                    raise ValueError(f"{label} bypasses staff authentication or CSRF")
            parameters = item.get("parameters", []) + operation.get("parameters", [])
            parameters = [resolve(document, p["$ref"]) if "$ref" in p else p for p in parameters]
            if any(p["in"] == "header" and p["name"] == "If-Match" for p in parameters):
                if not {"409", "428"} <= set(operation["responses"]):
                    raise ValueError(f"{label} lacks version conflict responses")
    return count


def error_keywords(errors):
    for error in errors:
        yield error.validator
        yield from error_keywords(error.context)


def verify_examples(document, validator):
    failures = []
    fixtures = 0
    for path in sorted(Path("examples").glob("*.json")):
        for fixture in json.loads(path.read_text()):
            if "response" in fixture:
                route, method, status = fixture["response"]
                response = document["paths"][route][method]["responses"][status]
                if "$ref" in response:
                    response = resolve(document, response["$ref"])
                schema = response["content"]["application/json"]["schema"]
            else:
                schema = resolve(document, fixture["schema"])
            errors = list(validator.evolve(schema=schema).iter_errors(fixture["value"]))
            if fixture["valid"] and errors:
                failures.append(f"{fixture['name']}: {errors[0].message}")
            if not fixture["valid"] and fixture["keyword"] not in error_keywords(errors):
                failures.append(f"{fixture['name']}: expected rejection by {fixture['keyword']}")
            fixtures += 1

    inline = 0
    for node in nodes(document["paths"]):
        if "schema" not in node:
            continue
        values = [node["example"]] if "example" in node else []
        for example in node.get("examples", {}).values():
            example = resolve(document, example["$ref"]) if "$ref" in example else example
            values.append(example["value"])
        for value in values:
            for error in validator.evolve(schema=node["schema"]).iter_errors(value):
                failures.append(f"Inline example for {node['schema']}: {error.message}")
            inline += 1
    if not fixtures:
        raise ValueError("No contract fixtures found")
    if failures:
        raise ValueError("\n".join(failures))
    return fixtures, inline


def main():
    document = yaml.load(Path("openapi.yaml").read_text(), Loader=UniqueKeysLoader)
    for node in nodes(document):
        if "$ref" in node:
            resolve(document, node["$ref"])
    OpenAPIV31SpecValidator(document).validate()
    for schema in document["components"]["schemas"].values():
        Draft202012Validator.check_schema(schema)

    registry = Registry().with_resource(ROOT_URI, DRAFT202012.create_resource(document))
    validator = Draft202012Validator(
        {"$id": ROOT_URI, **document},
        registry=registry,
        format_checker=Draft202012Validator.FORMAT_CHECKER,
    )
    operations = verify_operations(document)
    fixtures, inline = verify_examples(document, validator)
    print(f"OpenAPI 3.1 valid: {operations} operations, {fixtures} fixtures and {inline} inline examples")


if __name__ == "__main__":
    main()
