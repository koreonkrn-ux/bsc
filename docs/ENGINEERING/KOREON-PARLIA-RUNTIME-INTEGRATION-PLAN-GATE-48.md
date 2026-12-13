# Koreon Parlia Runtime Integration Plan — Gate 48

Status: engineering integration plan; no runtime activation or consensus parameter values are approved by this document.

## Objective

Define the complete implementation boundary for moving Koreon from the isolated epoch-schedule helper into an explicitly configured Parlia runtime, while preserving BNB behavior for BNB networks.

## Verified current state

- `params.ChainConfig` already has an explicit `Koreon bool` profile marker and `IsKoreon()` / `IsBNBNetwork()` helpers.
- `params.ParliaConfig` is currently empty.
- `consensus/parlia/koreon_epoch.go` contains a pure `KoreonEpochSchedule` helper with genesis anchor and epoch length, but runtime callers do not yet use it.
- `consensus/parlia/snapshot.go` initializes new snapshots with BNB defaults: epoch length, block interval and turn length.
- Snapshot loading fills missing fields with those same BNB defaults, which is unsafe for a Koreon snapshot.
- Parlia header parsing and validator-set preparation use modulo-based epoch checks. A non-zero Koreon genesis anchor cannot safely use those checks.
- Snapshot validator-set switching currently follows BNB's miner-history offset rule. This is not yet proven equivalent to Koreon's intended effective-epoch transition.
- `ChainConfig.CheckCompatible` exists and must be extended or otherwise made aware of all consensus-critical Koreon profile fields before a chain config is considered safe.

## Runtime call-site inventory

The integration must audit and update all of these paths together:

1. Chain configuration definition, validation, serialization and compatibility checks in `params/config.go`.
2. Parlia engine initialization and access to chain configuration in `consensus/parlia/parlia.go`.
3. Genesis snapshot construction in `consensus/parlia/snapshot.go`.
4. Snapshot persistence, deserialization, schema/version checks and legacy migration policy.
5. Epoch detection in validator preparation and verification.
6. Validator and vote-attestation extraction from header extra-data.
7. Turn-length extraction and validation.
8. Snapshot transition / validator activation and the exact checkpoint header selected.
9. Block interval validation and timestamp preparation.
10. RPC or snapshot helper methods that calculate the next validator-set change or next proposal window.
11. Tests proving BNB behavior remains byte-for-byte / rule-for-rule unchanged where applicable.

A partial change that only replaces `blockNumber % epochLength` in one function is not an acceptable integration.

## Required Koreon configuration fields

A chain-profile configuration must explicitly pin, at minimum:

- Genesis epoch anchor block.
- Epoch length in blocks.
- Block interval in milliseconds.
- Turn length.
- Snapshot schema version.
- Validator-set activation rule at epoch boundaries (including which parent/checkpoint state is authoritative).

Every required field must be validated as non-zero / in-range where appropriate. Missing or invalid Koreon configuration must fail closed; it must never silently fall back to BNB defaults.

No production values are selected here. In particular, this plan does not approve an epoch length, 450 ms block interval, turn length, activation offset, validator count, bond threshold, jail duration or slashing parameter.

## Snapshot compatibility policy

- Koreon snapshots need an explicit schema version and must be checked against the active Koreon chain profile.
- A snapshot with missing/unknown schema or incompatible epoch anchor/length must be rejected, not silently repaired with BNB defaults.
- Existing BNB snapshots retain the existing BNB migration behavior.
- Snapshot transition code must distinguish BNB's miner-history window from Koreon's validator activation boundary. The BNB history window may remain relevant to recent-signer protection, but must not implicitly determine Koreon activation timing.
- The active validator set and snapshot version must transition deterministically from the same canonical parent/checkpoint data on every node.

## Chain-config compatibility requirements

Changing any Koreon consensus-critical field after the chain has progressed must produce a compatibility error requiring an appropriate rewind, or be rejected outright where rewind is not safe. Compatibility must cover the Koreon profile marker and every field listed above. Nodes must not continue with different epoch schedules or snapshot interpretations.

## Implementation sequence

1. Add a dedicated Koreon consensus configuration type to `params`, separate from BNB `ParliaConfig`.
2. Add strict validation and chain-config compatibility checks, with tests for missing fields and each mismatched field.
3. Pass the complete chain profile into genesis snapshot creation and snapshot loading.
4. Add a versioned Koreon snapshot path; reject legacy/unversioned Koreon snapshots rather than applying BNB defaults.
5. Wire the genesis-anchored epoch schedule into every epoch-sensitive header parsing, preparation and verification path.
6. Implement a Koreon-specific snapshot transition at the explicitly selected epoch boundary, independent of BNB's miner-history offset.
7. Add regression tests proving BNB defaults and transitions are unchanged.
8. Run focused Parlia/params tests and the repository CI workflow before marking the runtime gate passed.

## Acceptance criteria

- Koreon cannot start Parlia without a complete valid Koreon consensus configuration.
- No Koreon runtime path reads BNB epoch, block-interval or turn-length defaults.
- All epoch boundary decisions derive from the same genesis-pinned schedule.
- Snapshot load/store and validator transitions are deterministic and version-checked.
- Config mismatches are detected by compatibility checks.
- BNB behavior remains unchanged.
- Focused tests and CI pass.

## Gate 48 conclusion

The current helper is a foundation, not runtime integration. Gate 48 records the full implementation boundary and prevents an unsafe partial wiring. Runtime activation remains blocked until the required configuration schema and validator activation boundary are implemented and tested.
