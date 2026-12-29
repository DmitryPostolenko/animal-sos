import { readFileSync, writeFileSync } from "node:fs";
import openapiTS, { astToString } from "openapi-typescript";
import { parse } from "yaml";

const api = parse(readFileSync("/openapi.yaml", "utf8"));
const schemas = Object.create(null);

// Keep the selected staff DTOs and their transitive dependencies out of unrelated API changes.
function collect(node) {
  if (node === null || typeof node !== "object") return;
  if (node.$ref) {
    const name = node.$ref.match(/^#\/components\/schemas\/(\w+)$/)?.[1];
    if (!name || !Object.hasOwn(api.components.schemas, name)) throw new Error("Unsupported staff schema reference");
    include(name);
  }
  for (const value of Object.values(node)) collect(value);
}

function include(name) {
  if (Object.hasOwn(schemas, name)) return;
  const schema = api.components.schemas[name];
  if (!schema) throw new Error(`Missing schema: ${name}`);
  schemas[name] = schema;
  collect(schema);
}

for (const name of [
  "StaffCaseSummaryPage", "StaffCase", "CaseEventList", "StaffAssignmentCandidatePage",
  "StaffCaseAssignRequest", "StaffCaseCompare", "StaffCaseComparison", "StaffCaseMergeRequest",
  "StaffCasePrompt", "StaffPostedOutreach", "StaffCaseOutreach",
  "StaffCaseProgressRequest", "StaffCaseCancelRequest", "StaffCaseCompleteRequest",
  "StaffCaseMessagesRequest", "CaseMessageList", "StaffMediaAccessRequest", "StaffMediaAccess",
  "StaffMediaReviewItemPage", "StaffOperationsSummary",
]) include(name);

const ast = await openapiTS(
  { openapi: api.openapi, info: api.info, paths: {}, components: { schemas } },
  { defaultNonNullable: false },
);
const output = "// Generated from contracts/openapi.yaml by openapi-typescript. Do not edit.\n" +
  astToString(ast) + '\nexport type Wire = components["schemas"];\n';
const file = "/cases/wire.generated.ts";
switch (process.argv[2]) {
  case "generate":
    writeFileSync(file, output);
    break;
  case "check":
    if (readFileSync(file, "utf8") !== output) throw new Error("Staff types differ from OpenAPI. Regenerate wire.generated.ts.");
    break;
  default:
    throw new Error("Expected generate or check");
}
