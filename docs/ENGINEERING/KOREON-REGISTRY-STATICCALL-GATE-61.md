# Koreon Registry STATICCALL Executor — Gate 61

Status: IMPLEMENTED DRAFT / NOT CI-VERIFIED / NOT CONSENSUS-WIRED

## Scope

The executor in `consensus/parlia/koreon_registry_staticcall.go` performs a registry query using a disposable copy of the StateDB bound to the exact parent header. It uses an explicit zero author to avoid recursive Parlia author resolution, installs the parent-relative BLOCKHASH function, and uses STATICCALL.

## Implemented fail-closed checks

- Reject nil chain/config/header/state view and invalid parent number.
- Require parent hash, number, and state root to match the supplied parent view.
- Reject parent state errors before and after execution.
- Require the concrete parent view and a copy-capable StateDB.
- Execute against a copied StateDB, not the canonical parent state.
- Require the registry address and runtime code hash to match the genesis-pinned Koreon consensus profile at the exact parent state.
- Reject missing contract code and EVM execution errors.
- Copy calldata and returned bytes to avoid caller aliasing.
- Bound each individual call to 2,000,000 regular gas.

## Test coverage added

`koreon_registry_staticcall_test.go` covers missing context, mismatched parent identity, rejection of a read-only test double that cannot provide a concrete copyable StateDB, and rejection of a registry whose parent-state code hash differs from the genesis-pinned hash.

These are guard tests only. They do not yet prove actual EVM execution, state-root immutability, STATICCALL write protection, deterministic BLOCKHASH behavior, revert/OOG handling, or concurrent byte-identical results.

## Blocking issues before reader integration

1. **Aggregate gas budget:** 2,000,000 gas is currently a per-call cap. A V1 reader that invokes `candidateAt` repeatedly must also enforce a deterministic total budget across all calls. Without this, a 256-candidate registry can multiply the work by the number of calls. Do not wire the reader until aggregate gas accounting is implemented.
2. **Aggregate gas budget:** still not implemented. The reader must share one deterministic budget across the schema, policy, count, candidate, and commitment calls. Do not multiply the per-call cap by candidate count without a total ceiling.
3. **Real StateDB tests:** add tests backed by an actual StateDB and EVM, not only fake parent views.
4. **ABI reader:** implement all five V1 queries, canonical output decoding, bounded candidate enumeration, duplicate identity checks, policy hash verification, and snapshot commitment verification.
5. **CI:** the executor change has a new workflow run in progress; the test-only follow-up has no separate run reported yet. Do not mark this gate PASS until the relevant Go and project workflows succeed.

## Safety boundary

This code is not activated in the consensus path. No genesis, chain ID, validator economics, deployment, mainnet, or funds configuration is authorized by this gate.
