package parlia

import (
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func electionCandidate(operator, signer, voteKey byte, self, delegated int64) KoreonElectionCandidate {
	key := make([]byte, 48)
	for i := range key {
		key[i] = voteKey
	}
	return KoreonElectionCandidate{
		Operator:          common.BytesToAddress([]byte{operator}),
		Signer:            common.BytesToAddress([]byte{signer}),
		VotePubkey:        key,
		SelfBond:          big.NewInt(self),
		DelegatedBond:     big.NewInt(delegated),
		AdmissionVerified: true,
	}
}

func electionConfig(active, standby int, minSelf, minTotal int64) KoreonElectionConfig {
	return KoreonElectionConfig{
		ActiveCount:      active,
		StandbyCount:     standby,
		MaximumCandidates: 1000,
		MinimumSelfBond:  big.NewInt(minSelf),
		MinimumTotalBond: big.NewInt(minTotal),
	}
}

func TestElectKoreonValidatorsStakeOrderAndSignerTieBreak(t *testing.T) {
	candidates := []KoreonElectionCandidate{
		electionCandidate(1, 9, 19, 10, 5),
		electionCandidate(2, 3, 23, 10, 5),
		electionCandidate(3, 7, 27, 20, 0),
	}
	got, err := ElectKoreonValidators(candidates, electionConfig(2, 1, 10, 10))
	if err != nil {
		t.Fatal(err)
	}
	if got.Active[0].Signer != common.BytesToAddress([]byte{7}) ||
		got.Active[1].Signer != common.BytesToAddress([]byte{3}) ||
		got.Standby[0].Signer != common.BytesToAddress([]byte{9}) {
		t.Fatalf("unexpected election order: active=%v standby=%v", got.Active, got.Standby)
	}
}

func TestElectKoreonValidatorsFiltersIneligibleCandidates(t *testing.T) {
	jailed := electionCandidate(1, 1, 11, 100, 0)
	jailed.Jailed = true
	retiring := electionCandidate(2, 2, 12, 100, 0)
	retiring.Retiring = true
	retiring.ExitEpoch = 1
	unadmitted := electionCandidate(3, 3, 13, 100, 0)
	unadmitted.AdmissionVerified = false
	underbonded := electionCandidate(4, 4, 14, 9, 100)
	eligible := electionCandidate(5, 5, 15, 10, 0)

	config := electionConfig(1, 0, 10, 10)
	config.CurrentEpoch = 1 // The scheduled exit is effective at this epoch.
	got, err := ElectKoreonValidators(
		[]KoreonElectionCandidate{jailed, retiring, unadmitted, underbonded, eligible},
		config,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Active) != 1 || got.Active[0].Signer != eligible.Signer {
		t.Fatalf("unexpected eligible set: %+v", got)
	}
}

func TestElectKoreonValidatorsRejectsDuplicateIdentities(t *testing.T) {
	first := electionCandidate(1, 1, 11, 10, 0)
	duplicateSigner := electionCandidate(2, 1, 12, 10, 0)
	if _, err := ElectKoreonValidators(
		[]KoreonElectionCandidate{first, duplicateSigner}, electionConfig(1, 0, 1, 1),
	); !errors.Is(err, errKoreonElectionDuplicateSigner) {
		t.Fatalf("expected duplicate signer error, got %v", err)
	}

	duplicateKey := electionCandidate(2, 2, 11, 10, 0)
	if _, err := ElectKoreonValidators(
		[]KoreonElectionCandidate{first, duplicateKey}, electionConfig(1, 0, 1, 1),
	); !errors.Is(err, errKoreonElectionDuplicateVoteKey) {
		t.Fatalf("expected duplicate BLS key error, got %v", err)
	}
}

func TestElectKoreonValidatorsRejectsDuplicateOperatorAndZeroVoteKey(t *testing.T) {
	first := electionCandidate(1, 1, 11, 10, 0)
	duplicateOperator := electionCandidate(1, 2, 12, 10, 0)
	if _, err := ElectKoreonValidators(
		[]KoreonElectionCandidate{first, duplicateOperator}, electionConfig(1, 0, 1, 1),
	); !errors.Is(err, errKoreonElectionDuplicateOperator) {
		t.Fatalf("expected duplicate operator error, got %v", err)
	}

	zeroKey := electionCandidate(2, 2, 0, 10, 0)
	if _, err := ElectKoreonValidators(
		[]KoreonElectionCandidate{zeroKey}, electionConfig(1, 0, 1, 1),
	); !errors.Is(err, errKoreonElectionInvalidCandidate) {
		t.Fatalf("expected zero vote key rejection, got %v", err)
	}
}

func TestElectKoreonValidatorsHonorsActivationAndExitEpochs(t *testing.T) {
	future := electionCandidate(1, 1, 11, 100, 0)
	future.ActivationEpoch = 10
	exited := electionCandidate(2, 2, 12, 100, 0)
	exited.Retiring = true
	exited.ExitEpoch = 7
	active := electionCandidate(3, 3, 13, 10, 0)
	active.ActivationEpoch = 5
	active.Retiring = true
	active.ExitEpoch = 9

	config := electionConfig(1, 0, 1, 1)
	config.CurrentEpoch = 7
	got, err := ElectKoreonValidators([]KoreonElectionCandidate{future, exited, active}, config)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Active) != 1 || got.Active[0].Signer != active.Signer {
		t.Fatalf("unexpected validator set at epoch 7: %+v", got)
	}

	config.CurrentEpoch = 9
	if _, err := ElectKoreonValidators([]KoreonElectionCandidate{future, exited, active}, config); !errors.Is(err, errKoreonElectionInsufficientCandidates) {
		t.Fatalf("expected scheduled exit to remove candidate at epoch 9, got %v", err)
	}
}

func TestElectKoreonValidatorsKeepsExitPendingCandidateUntilEffectiveEpoch(t *testing.T) {
	pendingExit := electionCandidate(1, 1, 11, 10, 0)
	pendingExit.Retiring = true
	pendingExit.ExitEpoch = 8

	config := electionConfig(1, 0, 1, 1)
	config.CurrentEpoch = 7
	got, err := ElectKoreonValidators([]KoreonElectionCandidate{pendingExit}, config)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Active) != 1 || got.Active[0].Signer != pendingExit.Signer {
		t.Fatalf("exit-pending candidate was removed before its effective epoch: %+v", got)
	}

	config.CurrentEpoch = 8
	if _, err := ElectKoreonValidators([]KoreonElectionCandidate{pendingExit}, config); !errors.Is(err, errKoreonElectionInsufficientCandidates) {
		t.Fatalf("candidate must be excluded at its effective exit epoch, got %v", err)
	}
}

func TestElectKoreonValidatorsRejectsInconsistentExitLifecycle(t *testing.T) {
	withoutEpoch := electionCandidate(1, 1, 11, 10, 0)
	withoutEpoch.Retiring = true
	if _, err := ElectKoreonValidators([]KoreonElectionCandidate{withoutEpoch}, electionConfig(1, 0, 1, 1)); !errors.Is(err, errKoreonElectionInvalidCandidate) {
		t.Fatalf("expected retiring candidate without effective epoch to fail closed, got %v", err)
	}

	withoutRetiringFlag := electionCandidate(2, 2, 12, 10, 0)
	withoutRetiringFlag.ExitEpoch = 8
	if _, err := ElectKoreonValidators([]KoreonElectionCandidate{withoutRetiringFlag}, electionConfig(1, 0, 1, 1)); !errors.Is(err, errKoreonElectionInvalidCandidate) {
		t.Fatalf("expected exit epoch without pending-exit state to fail closed, got %v", err)
	}
}

func TestElectKoreonValidatorsRejectsInvalidLifecycleRange(t *testing.T) {
	candidate := electionCandidate(1, 1, 11, 10, 0)
	candidate.ActivationEpoch = 9
	candidate.ExitEpoch = 9
	if _, err := ElectKoreonValidators([]KoreonElectionCandidate{candidate}, electionConfig(1, 0, 1, 1)); !errors.Is(err, errKoreonElectionInvalidCandidate) {
		t.Fatalf("expected invalid lifecycle range rejection, got %v", err)
	}
}

func TestElectKoreonValidatorsRejectsStakeOutsideUint256(t *testing.T) {
	candidate := electionCandidate(1, 1, 11, 10, 0)
	candidate.SelfBond = new(big.Int).Lsh(big.NewInt(1), 256)
	if _, err := ElectKoreonValidators(
		[]KoreonElectionCandidate{candidate}, electionConfig(1, 0, 1, 1),
	); !errors.Is(err, errKoreonElectionInvalidCandidate) {
		t.Fatalf("expected uint256 stake bound rejection, got %v", err)
	}
}

func TestElectKoreonValidatorsFailsClosedOnInsufficientCandidates(t *testing.T) {
	candidate := electionCandidate(1, 1, 11, 10, 0)
	if _, err := ElectKoreonValidators(
		[]KoreonElectionCandidate{candidate}, electionConfig(2, 0, 1, 1),
	); !errors.Is(err, errKoreonElectionInsufficientCandidates) {
		t.Fatalf("expected insufficient candidates, got %v", err)
	}
}

func TestElectKoreonValidatorsRejectsMalformedCandidateAndConfig(t *testing.T) {
	candidate := electionCandidate(1, 1, 11, 10, 0)
	candidate.VotePubkey = candidate.VotePubkey[:47]
	if _, err := ElectKoreonValidators(
		[]KoreonElectionCandidate{candidate}, electionConfig(1, 0, 1, 1),
	); !errors.Is(err, errKoreonElectionInvalidCandidate) {
		t.Fatalf("expected malformed candidate error, got %v", err)
	}

	candidate = electionCandidate(1, 1, 11, 10, 0)
	if _, err := ElectKoreonValidators([]KoreonElectionCandidate{candidate}, KoreonElectionConfig{}); !errors.Is(err, errKoreonElectionInvalidConfig) {
		t.Fatalf("expected invalid config error, got %v", err)
	}
}

func TestElectKoreonValidatorsIsDeterministicAndDoesNotMutateInput(t *testing.T) {
	candidates := []KoreonElectionCandidate{
		electionCandidate(1, 9, 19, 10, 0),
		electionCandidate(2, 3, 23, 10, 0),
		electionCandidate(3, 7, 27, 20, 0),
	}
	before := append([]byte(nil), candidates[0].VotePubkey...)

	first, err := ElectKoreonValidators(candidates, electionConfig(2, 1, 1, 1))
	if err != nil {
		t.Fatal(err)
	}
	second, err := ElectKoreonValidators(candidates, electionConfig(2, 1, 1, 1))
	if err != nil {
		t.Fatal(err)
	}
	for i := range first.Active {
		if first.Active[i].Signer != second.Active[i].Signer {
			t.Fatal("active set is nondeterministic")
		}
	}
	if string(before) != string(candidates[0].VotePubkey) {
		t.Fatal("input vote key mutated")
	}
	first.Active[0].VotePubkey[0] ^= 0xff
	if candidates[2].VotePubkey[0] == first.Active[0].VotePubkey[0] {
		t.Fatal("result aliases candidate input")
	}
}

func TestElectKoreonValidatorsRejectsCandidatePopulationAboveConfiguredMaximum(t *testing.T) {
    candidates := []KoreonElectionCandidate{
        electionCandidate(1, 1, 11, 10, 0),
        electionCandidate(2, 2, 12, 10, 0),
    }
    config := electionConfig(1, 0, 1, 1)
    config.MaximumCandidates = 1
    if _, err := ElectKoreonValidators(candidates, config); !errors.Is(err, errKoreonElectionCandidateLimitExceeded) {
        t.Fatalf("expected candidate limit rejection, got %v", err)
    }
}

