package parlia

import (
	"errors"
	"testing"
)

func TestElectKoreonValidatorsAllowsExitScheduledBeforeActivation(t *testing.T) {
	candidate := electionCandidate(1, 1, 11, 10, 10)
	candidate.ExitScheduled = true
	candidate.ActivationEpoch = 10
	candidate.ExitEpoch = 5

	config := electionConfig(1, 0, 1, 1)
	config.CurrentEpoch = 4
	if _, err := ElectKoreonValidators([]KoreonElectionCandidate{candidate}, config); !errors.Is(err, errKoreonElectionInsufficientCandidates) {
		t.Fatalf("candidate with pre-activation exit should be structurally valid but ineligible, got %v", err)
	}

	config.CurrentEpoch = 10
	if _, err := ElectKoreonValidators([]KoreonElectionCandidate{candidate}, config); !errors.Is(err, errKoreonElectionInsufficientCandidates) {
		t.Fatalf("candidate whose exit epoch has passed must remain valid but ineligible, got %v", err)
	}
}
