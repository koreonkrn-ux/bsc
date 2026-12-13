# Koreon Registry Aggregate Gas Budget — Gate 62

Status: DESIGN LOCKED / IMPLEMENTATION PENDING / NOT CONSENSUS-WIRED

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
