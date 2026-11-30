package highs

/*
#cgo pkg-config: highs
#include <stdlib.h>
#include "interfaces/highs_c_api.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"time"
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

type Options struct {
	TimeLimit   time.Duration
	MIPRelGap   float64
	MIPMaxNodes int
}

type Problem struct {
	Options     Options
	Sense       Sense
	Offset      float64
	Cost        []float64
	ColLower    []float64
	ColUpper    []float64
	RowLower    []float64
	RowUpper    []float64
	Rows        Matrix
	Integrality []bool
	Start       []float64
}

type Solution struct {
	Status    ModelStatus
	Objective float64
	Gap       float64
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

	h := C.Highs_create()
	if h == nil {
		return Solution{}, errors.New("highs create failed")
	}
	defer C.Highs_destroy(h)

	if err := p.Options.apply(h); err != nil {
		return Solution{}, err
	}

	passStatus := C.Highs_passMip(h,
		C.HighsInt(numCol), C.HighsInt(numRow), C.HighsInt(numNz),
		C.kHighsMatrixFormatRowwise, C.HighsInt(sense), C.double(p.Offset),
		doubles(p.Cost), doubles(p.ColLower), doubles(p.ColUpper),
		doubles(p.RowLower), doubles(p.RowUpper),
		ints(start), ints(index), doubles(p.Rows.Value),
		ints(integrality),
	)
	if passStatus == C.kHighsStatusError {
		return Solution{}, errors.New("highs pass model failed")
	}
	if p.Start != nil &&
		C.Highs_setSolution(h, doubles(p.Start), nil, nil, nil) == C.kHighsStatusError {
		return Solution{}, errors.New("highs set start solution failed")
	}

	runStatus := C.Highs_run(h)
	status := ModelStatus(C.Highs_getModelStatus(h))
	if runStatus == C.kHighsStatusError {
		return Solution{Status: status}, fmt.Errorf("highs run failed: %s", status)
	}

	sol := Solution{Status: status, Gap: mipGap(h, status)}
	if !hasPrimal(h, status) {
		return sol, nil
	}
	colValue := make([]float64, numCol)
	rowValue := make([]float64, numRow)
	if C.Highs_getSolution(h, doubles(colValue), nil, doubles(rowValue), nil) ==
		C.kHighsStatusError {
		return Solution{Status: status}, errors.New("highs get solution failed")
	}
	sol.ColValue = colValue
	sol.RowValue = rowValue
	sol.Objective = p.Offset
	for i, c := range p.Cost {
		sol.Objective += c * colValue[i]
	}
	return sol, nil
}

func (o Options) apply(h unsafe.Pointer) error {
	var errs []error
	setBool := func(name string, v bool) {
		cname := C.CString(name)
		defer C.free(unsafe.Pointer(cname))
		var iv C.HighsInt
		if v {
			iv = 1
		}
		if C.Highs_setBoolOptionValue(h, cname, iv) == C.kHighsStatusError {
			errs = append(errs, fmt.Errorf("set highs option %s", name))
		}
	}
	setDouble := func(name string, v float64) {
		cname := C.CString(name)
		defer C.free(unsafe.Pointer(cname))
		if C.Highs_setDoubleOptionValue(h, cname, C.double(v)) == C.kHighsStatusError {
			errs = append(errs, fmt.Errorf("set highs option %s to %v", name, v))
		}
	}
	setBool("output_flag", false)
	if o.TimeLimit > 0 {
		setDouble("time_limit", o.TimeLimit.Seconds())
	}
	if o.MIPRelGap > 0 {
		setDouble("mip_rel_gap", o.MIPRelGap)
	}
	if o.MIPMaxNodes > 0 {
		cname := C.CString("mip_max_nodes")
		defer C.free(unsafe.Pointer(cname))
		if C.Highs_setIntOptionValue(h, cname, C.HighsInt(o.MIPMaxNodes)) == C.kHighsStatusError {
			errs = append(errs, fmt.Errorf("set highs option mip_max_nodes to %d", o.MIPMaxNodes))
		}
	}
	return errors.Join(errs...)
}

func mipGap(h unsafe.Pointer, status ModelStatus) float64 {
	fallback := Inf
	if status == StatusOptimal {
		fallback = 0
	}
	cname := C.CString("mip_gap")
	defer C.free(unsafe.Pointer(cname))
	var v C.double
	if C.Highs_getDoubleInfoValue(h, cname, &v) == C.kHighsStatusError {
		return fallback
	}
	gap := float64(v)
	if !(gap >= 0) || math.IsInf(gap, 1) {
		return fallback
	}
	return gap
}

func hasPrimal(h unsafe.Pointer, status ModelStatus) bool {
	if status == StatusOptimal {
		return true
	}
	if status != StatusTimeLimit && status != StatusIterationLimit &&
		status != StatusSolutionLimit && status != StatusInterrupt {
		return false
	}
	cname := C.CString("primal_solution_status")
	defer C.free(unsafe.Pointer(cname))
	var v C.HighsInt
	if C.Highs_getIntInfoValue(h, cname, &v) == C.kHighsStatusError {
		return false
	}
	return v == C.kHighsSolutionStatusFeasible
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
	if p.Start != nil && len(p.Start) != numCol {
		errs = append(errs, fmt.Errorf("start length %d, want %d", len(p.Start), numCol))
	}
	if len(m.Start) != numRow+1 {
		errs = append(errs, fmt.Errorf("matrix start length %d, want %d", len(m.Start), numRow+1))
	}
	if len(m.Index) != len(m.Value) {
		errs = append(errs, fmt.Errorf("matrix index length %d, value length %d",
			len(m.Index), len(m.Value)))
	}
	if p.Options.TimeLimit < 0 {
		errs = append(errs, fmt.Errorf("negative time limit %v", p.Options.TimeLimit))
	}
	if !(p.Options.MIPRelGap >= 0) {
		errs = append(errs, fmt.Errorf("mip relative gap must be non-negative, got %v",
			p.Options.MIPRelGap))
	}
	if p.Options.MIPMaxNodes < 0 || p.Options.MIPMaxNodes > math.MaxInt32 {
		errs = append(errs, fmt.Errorf("mip max nodes out of range: %d", p.Options.MIPMaxNodes))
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
