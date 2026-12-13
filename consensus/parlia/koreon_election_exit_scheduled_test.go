package parlia

import (
	"errors"
	"testing"
)

func TestElectKoreonValidatorsDistinguishesNoExitFromScheduledEpochZero(t *testing.T) {
	neverScheduled := electionCandidate(1, 1, 11, 10, 0)
	scheduledAtZero := electionCandidate(2, 2, 12, 10, 0)
	scheduledAtZero.ExitScheduled = true
	scheduledAtZero.ExitEpoch = 0

	config := electionConfig(1, 0, 1, 1)
	config.CurrentEpoch = 0
	got, err := ElectKoreonValidators([]KoreonElectionCandidate{neverScheduled}, config)
	if err != nil {
		t.Fatalf("candidate without an exit must remain eligible: %v", err)
	}
	if len(got.Active) != 1 || got.Active[0].Signer != neverScheduled.Signer {
		t.Fatalf("unexpected no-exit result: %+v", got)
	}

	_, err = ElectKoreonValidators([]KoreonElectionCandidate{scheduledAtZero}, config)
	if !errors.Is(err, errKoreonElectionInsufficientCandidates) {
		t.Fatalf("explicit exit at epoch zero must be effective at epoch zero, got %v", err)
	}
}

func TestElectKoreonValidatorsRejectsLegacyExitFlagWithoutEpochZeroMarker(t *testing.T) {
	candidate := electionCandidate(1, 1, 11, 10, 0)
	candidate.Retiring = true // Legacy representation cannot encode scheduled epoch zero.
	config := electionConfig(1, 0, 1, 1)
	if _, err := ElectKoreonValidators([]KoreonElectionCandidate{candidate}, config); !errors.Is(err, errKoreonElectionInvalidCandidate) {
		t.Fatalf("legacy exit flag without explicit epoch-zero marker must fail closed, got %v", err)
	}
}
