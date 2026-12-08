// The discovery responses AUB serves (auto-pigeon-libraries #20).
//
// The card RESPONSE must stay a superset of the card ENTITY, field for field, or the two describe
// different things; and no shape here may admit an account identifier.

import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import Ajv2020 from "ajv/dist/2020.js";

const read = (relative) =>
  JSON.parse(readFileSync(fileURLToPath(new URL(relative, import.meta.url)), "utf8"));

const responses = read("../schema/offline-workspace-public-responses-1.0.schema.json");
const entities = read("../schema/offline-workspace-entities-1.0.schema.json");
const entityCard = read("../fixtures/entities/workspace-public-card.json");

const ajv = new Ajv2020({ allErrors: true, strict: false });
ajv.addSchema(responses, "responses");
const validatorFor = (name) => ajv.getSchema(`responses#/$defs/${name}`);

const card = {
  ...entityCard,
  screenshot: "picture_ab12cd34.webp",
  member_limit: 40,
  is_member: true,
  viewer_role: "pilgrim",
  joinable_by_viewer: false,
};

const detail = {
  ...card,
  members: [{ ref: "0".repeat(32), display_name: "mapper_one", role: "overlord", is_owner: true }],
  maps: [{ map_id: "map000000000001", name: "start", revision: 3 }],
  textures: [{ asset_id: "wad000000000001", name: "base.wad", source_sha256: "ab".repeat(32) }],
  members_truncated: false,
  maps_truncated: false,
  textures_truncated: false,
};

const IDENTITY = ["owner_user_id", "owner_id", "user_id", "email", "owner_email"];

test("the card response keeps every entity field exactly as the entity defines it", () => {
  const entity = entities.$defs.workspace_public_card;
  const response = responses.$defs.workspace_public_card_response;
  for (const [name, definition] of Object.entries(entity.properties)) {
    assert.deepEqual(response.properties[name], definition, name);
  }
  assert.deepEqual(response.required, entity.required);
});

test("a served card and detail validate, and the entity-only card still does", () => {
  for (const [name, value] of [
    ["workspace_public_card_response", card],
    ["workspace_public_card_response", entityCard],
    ["workspace_public_detail_response", detail],
  ]) {
    const validate = validatorFor(name);
    assert.ok(validate(value), `${name}: ${JSON.stringify(validate.errors)}`);
  }
});

test("no shape admits an account identifier", () => {
  for (const key of IDENTITY) {
    assert.equal(validatorFor("workspace_public_card_response")({ ...card, [key]: "x" }), false, key);
    assert.equal(validatorFor("workspace_public_detail_response")({ ...detail, [key]: "x" }), false, key);
    assert.equal(
      validatorFor("public_member_summary")({ ...detail.members[0], [key]: "x" }),
      false,
      `member ${key}`,
    );
  }
});
