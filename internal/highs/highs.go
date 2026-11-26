package highs

/*
#cgo pkg-config: highs
#include "interfaces/highs_c_api.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"unsafe"
)

var Inf = math.Inf(1)

type Sense int

const (
	Minimize Sense = iota
	Maximize
)

type Matrix struct {
	Start []int
	Index []int
	Value []float64
}

type Problem struct {
	Sense       Sense
	Offset      float64
	Cost        []float64
	ColLower    []float64
	ColUpper    []float64
	RowLower    []float64
	RowUpper    []float64
	Rows        Matrix
	Integrality []bool
}

type Solution struct {
	Status    ModelStatus
	Objective float64
	ColValue  []float64
	RowValue  []float64
}

func Solve(p Problem) (Solution, error) {
	if err := p.validate(); err != nil {
		return Solution{}, fmt.Errorf("invalid problem: %w", err)
	}

	numCol := len(p.Cost)
	numRow := len(p.RowLower)
	numNz := len(p.Rows.Index)

	sense := C.kHighsObjSenseMinimize
	if p.Sense == Maximize {
		sense = C.kHighsObjSenseMaximize
	}

	start := toHighsInt(p.Rows.Start[:numRow])
	index := toHighsInt(p.Rows.Index)
	integrality := make([]C.HighsInt, numCol)
	for i, isInt := range p.Integrality {
		if isInt {
			integrality[i] = C.kHighsVarTypeInteger
		}
	}

	colValue := make([]float64, numCol)
	rowValue := make([]float64, numRow)
	var modelStatus C.HighsInt

	runStatus := C.Highs_mipCall(
		C.HighsInt(numCol), C.HighsInt(numRow), C.HighsInt(numNz),
		C.kHighsMatrixFormatRowwise, C.HighsInt(sense), C.double(p.Offset),
		doubles(p.Cost), doubles(p.ColLower), doubles(p.ColUpper),
		doubles(p.RowLower), doubles(p.RowUpper),
		ints(start), ints(index), doubles(p.Rows.Value),
		ints(integrality), doubles(colValue), doubles(rowValue),
		&modelStatus,
	)

	status := ModelStatus(modelStatus)
	if runStatus == C.kHighsStatusError {
		return Solution{Status: status}, fmt.Errorf("highs run failed: %s", status)
	}

	sol := Solution{Status: status}
	if status != StatusOptimal {
		return sol, nil
	}
	sol.ColValue = colValue
	sol.RowValue = rowValue
	sol.Objective = p.Offset
	for i, c := range p.Cost {
		sol.Objective += c * colValue[i]
	}
	return sol, nil
}

func (p Problem) validate() error {
	numCol := len(p.Cost)
	numRow := len(p.RowLower)
	m := p.Rows

	var errs []error
	if numCol == 0 {
		errs = append(errs, errors.New("no columns"))
	}
	if len(p.ColLower) != numCol || len(p.ColUpper) != numCol {
		errs = append(errs, fmt.Errorf("column bounds length mismatch: cost %d, lower %d, upper %d",
			numCol, len(p.ColLower), len(p.ColUpper)))
	}
	if len(p.RowUpper) != numRow {
		errs = append(errs, fmt.Errorf("row bounds length mismatch: lower %d, upper %d",
			numRow, len(p.RowUpper)))
	}
	if p.Integrality != nil && len(p.Integrality) != numCol {
		errs = append(errs, fmt.Errorf("integrality length %d, want %d", len(p.Integrality), numCol))
	}
	if len(m.Start) != numRow+1 {
		errs = append(errs, fmt.Errorf("matrix start length %d, want %d", len(m.Start), numRow+1))
	}
	if len(m.Index) != len(m.Value) {
		errs = append(errs, fmt.Errorf("matrix index length %d, value length %d",
			len(m.Index), len(m.Value)))
	}
	if max(numCol, numRow, len(m.Index)) > math.MaxInt32 {
		errs = append(errs, errors.New("problem too large"))
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	if m.Start[0] != 0 || m.Start[numRow] != len(m.Index) {
		errs = append(errs, fmt.Errorf("matrix start must go from 0 to %d", len(m.Index)))
	}
	for r := range numRow {
		if m.Start[r] > m.Start[r+1] {
			errs = append(errs, fmt.Errorf("matrix start decreases at row %d", r))
		}
	}
	for k, c := range m.Index {
		if c < 0 || c >= numCol {
			errs = append(errs, fmt.Errorf("matrix entry %d: column %d out of range", k, c))
		}
	}
	return errors.Join(errs...)
}

func toHighsInt(s []int) []C.HighsInt {
	out := make([]C.HighsInt, len(s))
	for i, v := range s {
		out[i] = C.HighsInt(v)
	}
	return out
}

func doubles(s []float64) *C.double {
	if len(s) == 0 {
		return nil
	}
	return (*C.double)(unsafe.Pointer(unsafe.SliceData(s)))
}

func ints(s []C.HighsInt) *C.HighsInt {
	if len(s) == 0 {
		return nil
	}
	return unsafe.SliceData(s)
}
