package highs

import "strconv"

type ModelStatus int

const (
	StatusNotSet ModelStatus = iota
	StatusLoadError
	StatusModelError
	StatusPresolveError
	StatusSolveError
	StatusPostsolveError
	StatusModelEmpty
	StatusOptimal
	StatusInfeasible
	StatusUnboundedOrInfeasible
	StatusUnbounded
	StatusObjectiveBound
	StatusObjectiveTarget
	StatusTimeLimit
	StatusIterationLimit
	StatusUnknown
	StatusSolutionLimit
	StatusInterrupt
	StatusMemoryLimit
	StatusHighsInterrupt
)

var statusNames = [...]string{
	StatusNotSet:                "not set",
	StatusLoadError:             "load error",
	StatusModelError:            "model error",
	StatusPresolveError:         "presolve error",
	StatusSolveError:            "solve error",
	StatusPostsolveError:        "postsolve error",
	StatusModelEmpty:            "model empty",
	StatusOptimal:               "optimal",
	StatusInfeasible:            "infeasible",
	StatusUnboundedOrInfeasible: "unbounded or infeasible",
	StatusUnbounded:             "unbounded",
	StatusObjectiveBound:        "objective bound",
	StatusObjectiveTarget:       "objective target",
	StatusTimeLimit:             "time limit",
	StatusIterationLimit:        "iteration limit",
	StatusUnknown:               "unknown",
	StatusSolutionLimit:         "solution limit",
	StatusInterrupt:             "interrupt",
	StatusMemoryLimit:           "memory limit",
	StatusHighsInterrupt:        "highs interrupt",
}

func (s ModelStatus) String() string {
	if s >= 0 && int(s) < len(statusNames) {
		return statusNames[s]
	}
	return "model status " + strconv.Itoa(int(s))
}
