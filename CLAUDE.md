# Ella PSAP - AI Coding Agent Instructions

## Code Comments

**Write zero comments.** Do not add explanatory comments, section headers, TODOs, doc comments, field comments, or inline comments to any Go, UI, YAML (Helm templates, workflows, rockcraft) or shell code you write or modify, not even for non-obvious logic.

The only allowed comments are:

- **Spec citations**, written bare, one per line, directly above a function, method, type, or const/var declaration. No prose, no trailing period:

  ```go
  // TS 24.229 clause 7.2A.4.3
  // ETSI TS 103 625 clause 6.2.2
  // RFC 6442 section 4.1
  // NENA-STA-010.3f section 3.1.15
  // OMA MLP 3.3 section 5.2.3.3
  // SMPP 3.4 section 5.2.14
  ```

  3GPP, ETSI and ISO/IEC specs use `clause`; RFCs, NENA, OMA and SMPP use `section`. ETSI deliverables always carry the `ETSI` prefix (`ETSI TS 103 625`); 3GPP ones never do (`TS 23.167`). Never put a citation inside a function body or on a struct field. Only cite a clause that you have confirmed in the spec (3GPP specs, RFCs, ITU-T T.140, ETSI TS 103 625, OMA MLP 3.3, SMPP and the 47 CFR text are in `../3gpp`; NENA i3 must be read in the PDF NENA publishes). Never guess a clause number.
- **Comments that tooling requires**: `//go:build`, `//go:embed`, `//go:generate`, `//nolint:<linter>` (with no trailing reason), `// eslint-disable…`, `// oxlint-disable…`, `// @ts-expect-error`.

**Do not touch existing citations** unless your change makes one wrong. In that case, fix it or delete it.

## Conformance rules

Every rule in `internal/conformance` has an ID, a severity that matches the requirement level of its source (MUST is `error`, SHOULD is `warning`), and a citation you have read. Add a passing and a failing test for every new rule.

## API

Every route in `internal/api` is described in `internal/api/openapi.yaml`; the tests in that package fail when the two drift apart.

## Docs

The docs follow Diátaxis (https://diataxis.fr). Every page, and every section and table in it, opens with one short sentence that says what it is; only the standard API subsections (Request Body, Response Fields, Query Parameters, Sample Request, Sample Response) are exempt. Each page is one of four types, and holds only that type's content:

- **Tutorials** (`docs/tutorials/`): a lesson that takes a beginner to a working result. Concrete steps that always work, in a fixed order, with the result shown at each step. No choices, no alternatives, no explanation beyond what the next step needs.
- **How-to guides** (`docs/how_to/`): steps to reach one goal, for a user who already knows the product. Imperative steps only. No "why", no background, no internals. Steps use the UI only, never the API; a guide may end with one sentence linking to the API reference. Write a guide only for a goal with a step the UI does not make obvious, such as configuration that spans two products.
- **Reference** (`docs/reference/`): a dry description of the product, e.g. API endpoints, config keys, ports, metrics. Tables and short statements of fact. No instructions, no rationale, no implementation details. Each section opens with one short sentence, and every API action has exactly one. Use a table only for several items that share the same attributes (fields, values, codes); state a single fact in one short sentence, never in a table. API pages describe endpoints only; protocol behaviour (SMPP, SIP, MLP) goes in its own reference page.
- **Explanation** (`docs/explanation/`): the "why": design, trade-offs, context. The only place for rationale.
