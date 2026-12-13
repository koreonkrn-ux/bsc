# Koreon Registry Real EVM / StateDB Tests — Gate 63

Status: CI PASSED / TEST-ONLY BYTECODE / NOT PRODUCTION-WIRED

## Scope added

The new `consensus/parlia/koreon_registry_staticcall_evm_test.go` exercises the registry STATICCALL executor with an actual Geth `StateDB`, deployed test bytecode, a parent header bound to the state root, and the existing isolated-copy execution path.

The tests cover:

1. A successful EVM read returning a 32-byte word.
2. An attempted `SSTORE` rejected by STATICCALL, with canonical parent storage/root unchanged.
3. A reverting registry call, with canonical parent root unchanged.
4. An infinite-loop call exhausting its gas allowance, with canonical parent root unchanged.
5. A one-byte malformed return, passed through by the executor and rejected by the strict V1 ABI schema decoder.

The Koreon Genesis Supply Guard workflow path filters were extended to include this new test file. The existing STATICCALL test step matches the new test names.

## Verification state

Workflow #167 (run ID `49170488564`), job ID `151259902592`, completed successfully. All 25 validation steps passed, including the targeted registry aggregate gas budget tests, the STATICCALL test step (which runs the five real EVM/StateDB tests), core compilation, and the complete `consensus/parlia` package test suite.

This confirms the committed test code passes the recorded CI job. It does not certify production deployment or full consensus integration.

## Limitations

- These tests use small synthetic bytecode, not the deployed Koreon Validator Registry V1 runtime bytecode.
- They do not yet prove gas costs for real candidate populations.
- They do not implement or wire the complete V1 snapshot reader into Parlia.
- They do not replace audit of exact-parent ancestry, state-root availability, BLS admission, runtime supply conservation, or BNB-specific behavior isolation.

No Genesis JSON, Chain ID, validator economics, registry deployment identity, mainnet activation, sale, or funds movement is approved by this gate.
