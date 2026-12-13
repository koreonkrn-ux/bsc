# Koreon Validator Registry V1 Reader — Gate 64

Status: IMPLEMENTED AND DEFAULT-WIRED / CI PASSED / SOLIDITY GOLDEN VECTORS AND DEPLOYED-BYTECODE INTEGRATION STILL REQUIRED

## Implementation

The branch adds `KoreonValidatorRegistryV1Reader`, which reads the five V1 interface methods using bounded STATICCALLs against the exact parent header/state:

1. `consensusSchemaVersion`
2. `consensusParameters`
3. `candidateCount`
4. `candidateAt(index)` for every declared candidate
5. `snapshotCommitment`

The reader:
- Rejects unsupported schema versions.
- Validates the policy hash and enforces the protocol hard cap of 256 candidates before allocating candidate records or performing BLS verification.
- Rejects malformed ABI records, duplicate operators, duplicate signers, duplicate BLS public keys, unregistered records, and inconsistent exit fields.
- Sorts the complete candidate set by ascending operator address.
- Recomputes `keccak256(abi.encode(uint32(1), policy, canonicalRecords))` using the Solidity V1 tuple layout and compares it with the contract commitment.
- Derives the current epoch from the configured genesis-anchored schedule and the exact parent number; contract data cannot choose the epoch.
- Creates one aggregate gas budget and shares it across every STATICCALL in the snapshot.
- Leaves BLS PoP verification to the existing admission verifier; registry data cannot set `AdmissionVerified`.

Parlia's validator-resolution path now creates this reader by default when no test/custom reader has been injected. Both validator preparation and header verification pass the chain context used for exact historical header lookup. The BNB path remains on its existing validator-contract route.

## Tests and CI

New tests cover deterministic commitment encoding and duplicate operator/signer/BLS-key rejection. The Genesis Supply Guard workflow now includes the reader and commitment files in push and pull-request path filters, and has a targeted reader/codec test step.

Workflow #172 (run ID `49174304294`), job ID `151272135401`, completed successfully. All 26 validation steps passed, including the V1 reader/commitment tests, Parlia package compilation, core package compilation, and the complete `consensus/parlia` test suite. The resolver integration tests also passed after the default-reader wiring change. This is a CI pass for the current Go implementation; it is not yet a Solidity/Go golden-vector proof or an end-to-end execution against deployed registry runtime bytecode.

## Remaining blockers

- Produce shared golden vectors from the Solidity codec and Go implementation using the same nontrivial policy and candidate records; compare the exact commitment bytes/hash.
- Execute the reader end-to-end against deployed-equivalent registry runtime bytecode in a real StateDB, including empty, typical, and maximum candidate populations.
- Benchmark aggregate gas for those populations before selecting a network profile gas ceiling. Existing test fixture limits are not network parameters.
- Add malformed-return, count-overflow, duplicate-record, commitment-mismatch, and aggregate-budget exhaustion reader integration cases.
- Wire the reader into a reviewed, explicit Koreon testnet profile only after the above checks and startup fail-closed audit.

No registry has been deployed, no Genesis JSON has been generated, and no Chain ID, validator economics, mainnet activation, sale, or funds movement is approved by this gate.
