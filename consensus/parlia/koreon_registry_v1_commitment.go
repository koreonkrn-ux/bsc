package parlia

import (
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
)

const koreonRegistryV1CommitmentABIJSON = `[
  {"type":"function","name":"encodeSnapshot","stateMutability":"pure","inputs":[
    {"name":"version","type":"uint32"},
    {"name":"policy","type":"tuple","components":[
      {"name":"minimumSelfBond","type":"uint256"},
      {"name":"minimumTotalEligibleBond","type":"uint256"},
      {"name":"maximumCandidates","type":"uint256"},
      {"name":"activeValidatorLimit","type":"uint16"},
      {"name":"standbyValidatorLimit","type":"uint16"},
      {"name":"policyHash","type":"bytes32"}
    ]},
    {"name":"records","type":"tuple[]","components":[
      {"name":"operator","type":"address"},
      {"name":"signerAddress","type":"address"},
      {"name":"votePubkey","type":"bytes"},
      {"name":"voteProof","type":"bytes"},
      {"name":"selfBond","type":"uint256"},
      {"name":"delegatedBond","type":"uint256"},
      {"name":"activationEpoch","type":"uint64"},
      {"name":"exitScheduled","type":"bool"},
      {"name":"exitEpoch","type":"uint64"},
      {"name":"registered","type":"bool"},
      {"name":"jailed","type":"bool"}
    ]}
  ],"outputs":[]}
]`

// packKoreonRegistryV1SnapshotCommitment returns exactly the abi.encode payload
// hashed by Solidity: abi.encode(uint32(1), policy, canonicalRecords).
func packKoreonRegistryV1SnapshotCommitment(policy koreonRegistryV1ConsensusParameters, records []koreonRegistryV1CandidateRecord) ([]byte, error) {
	parsed, err := abi.JSON(strings.NewReader(koreonRegistryV1CommitmentABIJSON))
	if err != nil {
		return nil, errKoreonRegistryV1ABI
	}
	method, ok := parsed.Methods["encodeSnapshot"]
	if !ok {
		return nil, errKoreonRegistryV1ABI
	}
	encoded, err := method.Inputs.Pack(uint32(koreonRegistryV1SchemaVersion), policy, records)
	if err != nil {
		return nil, errKoreonRegistryV1ABI
	}
	return encoded, nil
}
