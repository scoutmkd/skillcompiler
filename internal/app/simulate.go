package app

import (
	"errors"

	"github.com/scoutmkd/skillcompiler/internal/simulate"
)

// Simulate runs the fictional client scenario with the same engine, estimate
// range and assessment bank as the developer workspace. relax lists mandatory
// requirements to treat as desirable, hypothetically.
//
// It reads no database and writes nothing: the scenario is embedded, so no real
// profile, answer or attempt can appear in it.
func (s *Service) Simulate(relax []string) (simulate.Result, error) {
	fx, err := simulate.Load()
	if err != nil {
		return simulate.Result{}, err
	}
	res, err := simulate.Run(simulate.Engine{Tax: s.tax, Policy: s.policy, NoAssessment: s.noAssessment}, fx, relax)
	if errors.Is(err, simulate.ErrUnknownChange) {
		return simulate.Result{}, &InputError{"That requirement cannot be changed in the simulation."}
	}
	return res, err
}
