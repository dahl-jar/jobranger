# messages

Commands run from the repo root.

`messages/generate.sh` writes the pydantic models, the TypeScript types, the Ajv validators and the schema copies from `messages/payload.schema.json` and `messages/envelope.schema.json`. Generated code must match the schemas.

```bash
bash messages/generate.sh
git diff --exit-code
```

All three stacks test the same fixtures. Every golden in `messages/fixtures/envelope` and `messages/fixtures/payload` must pass its schema, and every file in `envelope-invalid` and `payload-invalid` must fail.

The cli-python tests cover the schemas, decoders, limits and fixtures:

```bash
uv --directory cli-python run pytest tests/contract
```

The frontend tests cover the validators, from source and from the built bundle:

```bash
pnpm --dir frontend exec vitest run src/contract tests/
```

The C# messaging library tests cover the envelope rules, proofs, limits and the payload codec:

```bash
(cd dotnet && dotnet test --project messages/tests/Jobranger.Messaging.Tests -c Release)
```

Every schema guard needs one invalid fixture in `messages/fixtures/payload-invalid` or `messages/fixtures/envelope-invalid`. The fixture changes one leaf of its golden, so the guard is the only reason it fails. Name it `<type>.<rule>.json`. A new fixture also raises the counts in `frontend/src/contract/__tests__/fixtureCounts.ts`. An envelope fixture raises the count in `ShouldFindEveryInvalidFixture` in `Jobranger.Messaging.Tests`, and a payload fixture raises the counts in `ShouldFindEveryPayloadFixture_WhenFixturesAreLinked`.

Mutation runs scoped to the contract code:

```bash
(cd cli-python && uv run python scripts/mutate.py "jobranger.contract*")
(cd frontend && pnpm mutate --mutate "src/contract/*.ts,!src/contract/*.gen.*")
(cd dotnet/messages && dotnet stryker)
(cd dotnet/messages && dotnet stryker --mutate "**/EnvelopeRules.cs")
(cd dotnet/messages && dotnet stryker --mutate "**/Payloads/*.cs" --mutate "**/Fields/*.cs")
```
