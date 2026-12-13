# Koreon Registry Aggregate Gas Budget — Gate 62

Status: PARTIAL IMPLEMENTATION / CI #166 PASSED / NOT READER-WIRED

## Purpose

The registry reader will execute up to five V1 ABI query classes:
- `consensusSchemaVersion()`
- `consensusParameters()`
- `candidateCount()`
- `candidateAt(index)` for every bounded candidate
- `snapshotCommitment()`

The existing STATICCALL executor caps each individual call at 2,000,000 regular gas. That per-call cap alone is insufficient: the total work grows with the number of candidate queries.

## Required deterministic budget model

1. One aggregate budget object is created per complete registry snapshot read.
2. Every STATICCALL receives no more than the smaller of:
   - the per-call ceiling (currently 2,000,000 regular gas); and
   - the remaining aggregate budget.
3. After each call, charge actual gas consumed using the VM's returned remaining gas budget. The accounting must include every gas dimension exposed by the VM budget type, not only regular gas if state gas is separately metered.
4. The same budget instance is shared by schema, policy, count, all candidate reads, and commitment verification.
5. Reject before a call if no budget remains; reject after a call if accounting is inconsistent or exceeds the configured aggregate ceiling.
6. Never reset the aggregate budget per candidate and never accept a caller-supplied budget that is not derived from the active Koreon chain profile.
7. Candidate count remains bounded by both the hard implementation cap (256) and the genesis-pinned policy maximum.
8. ABI return sizes and candidate byte arrays remain bounded by canonical V1 decoding (48-byte BLS public key and 96-byte proof of possession).

## Consensus parameter handling

The aggregate ceiling is a consensus/performance parameter because a different ceiling can cause different nodes to accept or reject the same registry snapshot. It must therefore be explicit, validated, serialized, and compared as part of the genesis-pinned `KoreonConsensusConfig`.

Do not silently select a production ceiling from an arbitrary constant, local node setting, RPC setting, or operator preference. Before setting a testnet value, measure the actual V1 registry bytecode against representative candidate populations (including the maximum), record worst-case gas, and add a deterministic safety margin. Mainnet must use a separately reviewed profile value.

## Required tests

- Empty and maximum candidate populations.
- Each query consumes gas; aggregate budget decreases monotonically.
- A candidate query cannot reset or replenish the budget.
- Per-call ceiling is enforced even when aggregate budget is larger.
- Aggregate exhaustion fails closed before another EVM invocation.
- Out-of-gas/revert errors propagate without returning a partial snapshot.
- Regular/state gas accounting matches the VM's GasBudget return value.
- Identical parent state and profile produce identical success/failure and snapshot bytes across repeated/concurrent reads.

## Gate status

This is a design gate only. The aggregate budget is not yet implemented, and the V1 reader is not yet wired into Parlia. The existing 2,000,000 value remains a per-call ceiling only.

No Genesis JSON, chain ID, validator economics, contract deployment, mainnet activation, or funds movement is authorized by this document.

## VM accounting audit (2026-12-13)

The current VM implementation exposes a two-component `vm.GasBudget`:
- `RegularGas`
- `StateGas`

Important implementation details verified in `core/vm/gascosts.go`:
- `NewGasBudget(n)` initializes only `RegularGas=n`; `StateGas` starts at zero.
- `GasBudget.Used(initial)` reports only regular gas consumed.
- `GasBudget.Charge(GasCosts)` currently checks and deducts `RegularGas` only.
- `GasBudget.Exhaust()` clears both components.

Therefore, the registry budget implementation must not assume that subtracting `Used(initial)` accounts for every dimension. Before implementation, trace all active VM paths that charge `StateGas`, the state-gas activation rules for the Koreon profile, and the `StaticCall` return contract. Define explicit behavior for the state component (including a fail-closed rule if state gas is enabled but cannot be bounded by the registry budget). Do not invent a synthetic state-gas price or silently treat a zero state allowance as unlimited.

The per-call executor currently passes `vm.NewGasBudget(2_000_000)` and discards the returned remaining budget. This confirms that aggregate accounting cannot safely be bolted on using `GasBudget.Used` alone. The next code change must introduce an explicit budget object with well-defined component-wise accounting, backed by tests against this exact VM revision.

## Follow-up source audit (2026-12-13)

The executor's `evm.StaticCall` already returns the remaining `vm.GasBudget`; the current implementation discards it. The existing call initializes its allowance with `vm.NewGasBudget(2_000_000)`, which means 2,000,000 regular gas and zero state gas. This is a useful starting point for measuring the actual current execution path, but it is not a substitute for explicit two-dimensional accounting.

The current `params.KoreonConsensusConfig` does not yet contain an aggregate registry snapshot gas limit. Its `Validate()` and `koreonConsensusConfigEqual()` methods enumerate the existing genesis-pinned fields, so adding the limit requires updating both methods and the corresponding configuration tests. The config is JSON-tagged; the new field must use an explicit stable JSON name and be covered by JSON round-trip / mismatch tests. Until then, no aggregate value is genesis-pinned.

### Safe implementation sequence

1. Add a dedicated aggregate regular-gas ceiling to `KoreonConsensusConfig`, require it to be nonzero for Koreon profiles, and include it in config equality and serialization tests. Do not choose the actual network value until measurement.
2. Introduce a per-snapshot budget object initialized only from that validated chain profile. The helper must cap each call by the lesser of 2,000,000 and remaining aggregate regular gas, and charge the difference between initial and returned regular gas with underflow/overflow checks.
3. Because `NewGasBudget` currently initializes `StateGas=0`, assert that the returned state-gas component remains zero for this execution path. If it becomes nonzero under a future VM/fork change, fail closed until a genesis-pinned state-gas budget and component-wise accounting are specified and tested.
4. Add unit tests for exact charging, exhausted budget, per-call cap, OOG, and unexpected state-gas consumption before wiring the helper into a production reader.
5. Measure real registry bytecode at minimum, typical, and maximum candidate populations; then select and document a testnet ceiling with margin. Mainnet profile remains separately reviewed.

No code implementation or consensus wiring is claimed by this audit update.


## Implementation update (2026-12-13)

The following code pieces are now present on `koreon-dev`:

- `KoreonConsensusConfig.RegistrySnapshotGasLimit` is serialized as `registrySnapshotGasLimit`, required to be nonzero, included in consensus-config equality/compatibility, and covered by a JSON round-trip test.
- `koreonRegistrySnapshotGasBudget` is initialized from a validated `KoreonConsensusConfig`; it retains the profile limit to prevent cross-profile reuse, provides a shared remaining allowance, caps each call at the lesser of 2,000,000 and the remaining aggregate amount, and rejects exhausted or inconsistent budgets.
- `executeKoreonRegistryStaticCall` now requires the shared budget, uses the per-call allowance, and charges the actual regular-gas difference from the VM-returned budget.
- The current execution path fails closed if the VM returns nonzero state gas, because the initial budget sets state gas to zero and no Koreon state-gas policy has been selected.
- Unit tests cover actual regular-gas charging, last-call capping, exhaustion, invalid returned gas, unexpected state gas, and invalid profiles.

This is still not a complete registry snapshot reader: no production caller yet creates one budget and shares it across the schema, policy, count, candidate, and commitment queries. The current tests are unit-level accounting and STATICCALL guard tests; real StateDB/EVM execution tests and CI confirmation remain required. A full Parlia package test has also been added to the CI workflow. No benchmark against deployed V1 registry bytecode has been recorded, so the fixture value is not a testnet or mainnet parameter.


## CI verification update (2026-12-13)

GitHub Actions workflow run #166 (run ID `49169610127`) completed successfully on the `koreon-dev` branch. The job completed all 25 substantive checks, including:
- Koreon consensus configuration validation and compatibility;
- candidate proof-of-possession admission boundary;
- parent-state registry adapter and Parlia resolver integration;
- exact-parent read-only state view and epoch schedule boundaries;
- aggregate registry gas budget unit tests;
- STATICCALL guard tests;
- compilation of `params`, `consensus/parlia`, and `core`;
- the complete `go test ./consensus/parlia -count=1` package suite.

This confirms the committed code compiles and the listed CI tests pass. It does **not** prove real StateDB/EVM execution behavior, deployed registry bytecode gas consumption, or production reader integration.

## Remaining blockers before reader wiring

1. Add real StateDB/EVM tests using an isolated parent state and executable bytecode. Cover successful read, attempted storage write under STATICCALL, revert, out-of-gas, malformed return data, and unchanged canonical parent state.
2. Implement the complete V1 snapshot reader with one shared budget across all five query classes and every candidate.
3. Verify canonical ABI decoding, policy hash, duplicate identities, candidate ordering, and Solidity-compatible snapshot commitment against test vectors.
4. Benchmark the actual V1 registry bytecode at small, representative, and maximum candidate populations before selecting any testnet gas ceiling.

The aggregate gas budget remains a code-level fixture, not an approved network parameter. No genesis file, chain ID, validator economics, deployment, mainnet activation, or funds movement is authorized by this gate.
