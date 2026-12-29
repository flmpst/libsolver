package main

/*
#include <stdlib.h>
#define FMPM_SOLVER_BUILDING_CGO 1
#include "fmpm_solver.h"
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"runtime/cgo"
	"sync"
	"unsafe"

	"github.com/flmpst/libsolver/v2"
)

func main() {}

type solverState struct {
	mu                sync.Mutex
	localDB           []libsolver.Package
	remoteRepo        []libsolver.Package
	targets           []libsolver.Target
	allowRemove       bool
	allowVendorChange bool
	lastErrC          *C.char
}

func (s *solverState) setErr(msg string) {
	if s.lastErrC != nil {
		C.free(unsafe.Pointer(s.lastErrC))
		s.lastErrC = nil
	}
	if msg != "" {
		s.lastErrC = C.CString(msg)
	}
}

func (s *solverState) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastErrC != nil {
		C.free(unsafe.Pointer(s.lastErrC))
		s.lastErrC = nil
	}
}

type cachedTxItem struct {
	action     *C.char
	name       *C.char
	arch       *C.char
	oldVersion *C.char
	newVersion *C.char
	reason     *C.char
	repository *C.char
	impact     C.int32_t
}

type txState struct {
	result     libsolver.OutputData
	statusC    *C.char
	reportJSON *C.char
	items      []cachedTxItem
}

func newTxState(out libsolver.OutputData) *txState {
	raw, _ := json.Marshal(out)
	ts := &txState{
		result:     out,
		statusC:    C.CString(out.Status),
		reportJSON: C.CString(string(raw)),
		items:      make([]cachedTxItem, len(out.TransactionPlan)),
	}
	for i, rec := range out.TransactionPlan {
		ts.items[i] = cachedTxItem{
			action:     C.CString(rec.Action),
			name:       C.CString(rec.PackageName),
			arch:       C.CString(rec.Architecture),
			oldVersion: C.CString(rec.OldVersion),
			newVersion: C.CString(rec.NewVersion),
			reason:     C.CString(rec.Reason),
			repository: C.CString(rec.Repository),
			impact:     C.int32_t(libsolver.ImpactRank(rec.Impact)),
		}
	}
	return ts
}

func (ts *txState) close() {
	if ts.statusC != nil {
		C.free(unsafe.Pointer(ts.statusC))
	}
	if ts.reportJSON != nil {
		C.free(unsafe.Pointer(ts.reportJSON))
	}
	for _, it := range ts.items {
		C.free(unsafe.Pointer(it.action))
		C.free(unsafe.Pointer(it.name))
		C.free(unsafe.Pointer(it.arch))
		C.free(unsafe.Pointer(it.oldVersion))
		C.free(unsafe.Pointer(it.newVersion))
		C.free(unsafe.Pointer(it.reason))
		C.free(unsafe.Pointer(it.repository))
	}
	ts.items = nil
}

// Track live handles in a registry so invalid/double-freed handles never panic cgo.Handle.Value().
var (
	handleMu      sync.RWMutex
	solverHandles = make(map[uint64]cgo.Handle)
	txHandles     = make(map[uint64]cgo.Handle)
	emptyCString  = C.CString("")
)

func lookupSolver(h C.fmpm_solver_handle_t) (*solverState, bool) {
	if h == 0 {
		return nil, false
	}
	handleMu.RLock()
	ch, ok := solverHandles[uint64(h)]
	handleMu.RUnlock()
	if !ok {
		return nil, false
	}
	st, ok := ch.Value().(*solverState)
	return st, ok
}

func lookupTx(h C.fmpm_tx_handle_t) (*txState, bool) {
	if h == 0 {
		return nil, false
	}
	handleMu.RLock()
	ch, ok := txHandles[uint64(h)]
	handleMu.RUnlock()
	if !ok {
		return nil, false
	}
	st, ok := ch.Value().(*txState)
	return st, ok
}

//export fmpm_solver_abi_version
func fmpm_solver_abi_version() C.uint32_t {
	return C.FMPM_SOLVER_ABI_VERSION
}

//export fmpm_solver_new
func fmpm_solver_new() (ret C.fmpm_solver_handle_t) {
	defer func() {
		if recover() != nil {
			ret = 0
		}
	}()
	st := &solverState{}
	ch := cgo.NewHandle(st)
	id := uint64(ch)
	handleMu.Lock()
	solverHandles[id] = ch
	handleMu.Unlock()
	return C.fmpm_solver_handle_t(id)
}

//export fmpm_solver_free
func fmpm_solver_free(h C.fmpm_solver_handle_t) {
	defer func() { _ = recover() }()
	if h == 0 {
		return
	}
	handleMu.Lock()
	ch, ok := solverHandles[uint64(h)]
	if ok {
		delete(solverHandles, uint64(h))
	}
	handleMu.Unlock()
	if !ok {
		return
	}
	if st, ok := ch.Value().(*solverState); ok {
		st.close()
	}
	ch.Delete()
}

//export fmpm_solver_last_error
func fmpm_solver_last_error(h C.fmpm_solver_handle_t) (ret *C.char) {
	defer func() {
		if recover() != nil {
			ret = emptyCString
		}
	}()
	st, ok := lookupSolver(h)
	if !ok {
		return emptyCString
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.lastErrC == nil {
		return emptyCString
	}
	return st.lastErrC
}

//export fmpm_solver_add_local_json
func fmpm_solver_add_local_json(h C.fmpm_solver_handle_t, pkgJSON *C.char) (ret C.fmpm_solver_err_t) {
	defer func() {
		if recover() != nil {
			ret = C.FMPM_SOLVER_ERR_INTERNAL
		}
	}()
	st, ok := lookupSolver(h)
	if !ok {
		return C.FMPM_SOLVER_ERR_INVALID_HANDLE
	}
	if pkgJSON == nil {
		st.mu.Lock()
		st.setErr("pkg_json is null")
		st.mu.Unlock()
		return C.FMPM_SOLVER_ERR_INVALID_ARG
	}
	var pkg libsolver.Package
	if err := json.Unmarshal([]byte(C.GoString(pkgJSON)), &pkg); err != nil {
		st.mu.Lock()
		st.setErr(fmt.Sprintf("parse local pkg json: %v", err))
		st.mu.Unlock()
		return C.FMPM_SOLVER_ERR_JSON_PARSE
	}
	st.mu.Lock()
	st.localDB = append(st.localDB, pkg)
	st.setErr("")
	st.mu.Unlock()
	return C.FMPM_SOLVER_OK
}

//export fmpm_solver_add_remote_json
func fmpm_solver_add_remote_json(h C.fmpm_solver_handle_t, pkgJSON *C.char) (ret C.fmpm_solver_err_t) {
	defer func() {
		if recover() != nil {
			ret = C.FMPM_SOLVER_ERR_INTERNAL
		}
	}()
	st, ok := lookupSolver(h)
	if !ok {
		return C.FMPM_SOLVER_ERR_INVALID_HANDLE
	}
	if pkgJSON == nil {
		st.mu.Lock()
		st.setErr("pkg_json is null")
		st.mu.Unlock()
		return C.FMPM_SOLVER_ERR_INVALID_ARG
	}
	var pkg libsolver.Package
	if err := json.Unmarshal([]byte(C.GoString(pkgJSON)), &pkg); err != nil {
		st.mu.Lock()
		st.setErr(fmt.Sprintf("parse remote pkg json: %v", err))
		st.mu.Unlock()
		return C.FMPM_SOLVER_ERR_JSON_PARSE
	}
	st.mu.Lock()
	st.remoteRepo = append(st.remoteRepo, pkg)
	st.setErr("")
	st.mu.Unlock()
	return C.FMPM_SOLVER_OK
}

//export fmpm_solver_add_target
func fmpm_solver_add_target(h C.fmpm_solver_handle_t, name, action *C.char) (ret C.fmpm_solver_err_t) {
	defer func() {
		if recover() != nil {
			ret = C.FMPM_SOLVER_ERR_INTERNAL
		}
	}()
	st, ok := lookupSolver(h)
	if !ok {
		return C.FMPM_SOLVER_ERR_INVALID_HANDLE
	}
	if name == nil || action == nil {
		st.mu.Lock()
		st.setErr("name or action is null")
		st.mu.Unlock()
		return C.FMPM_SOLVER_ERR_INVALID_ARG
	}
	st.mu.Lock()
	st.targets = append(st.targets, libsolver.Target{
		Name:   C.GoString(name),
		Action: C.GoString(action),
	})
	st.setErr("")
	st.mu.Unlock()
	return C.FMPM_SOLVER_OK
}

//export fmpm_solver_set_flags
func fmpm_solver_set_flags(h C.fmpm_solver_handle_t, allowRemove, allowVendorChange C.int) (ret C.fmpm_solver_err_t) {
	defer func() {
		if recover() != nil {
			ret = C.FMPM_SOLVER_ERR_INTERNAL
		}
	}()
	st, ok := lookupSolver(h)
	if !ok {
		return C.FMPM_SOLVER_ERR_INVALID_HANDLE
	}
	st.mu.Lock()
	st.allowRemove = allowRemove != 0
	st.allowVendorChange = allowVendorChange != 0
	st.mu.Unlock()
	return C.FMPM_SOLVER_OK
}

func resolveAndWrap(st *solverState, input libsolver.InputData, outTx *C.fmpm_tx_handle_t) C.fmpm_solver_err_t {
	out := libsolver.Resolve(input)
	ts := newTxState(out)
	ch := cgo.NewHandle(ts)
	id := uint64(ch)
	handleMu.Lock()
	txHandles[id] = ch
	handleMu.Unlock()
	*outTx = C.fmpm_tx_handle_t(id)

	if out.Status != "SUCCESS" {
		msg := "dependency conflict"
		if out.ConflictReport != nil && out.ConflictReport.Message != "" {
			msg = out.ConflictReport.Message
		}
		st.mu.Lock()
		st.setErr(msg)
		st.mu.Unlock()
		return C.FMPM_SOLVER_ERR_CONFLICT
	}

	st.mu.Lock()
	st.setErr("")
	st.mu.Unlock()
	return C.FMPM_SOLVER_OK
}

//export fmpm_solver_resolve
func fmpm_solver_resolve(h C.fmpm_solver_handle_t, outTx *C.fmpm_tx_handle_t) (ret C.fmpm_solver_err_t) {
	defer func() {
		if recover() != nil {
			ret = C.FMPM_SOLVER_ERR_INTERNAL
		}
	}()
	st, ok := lookupSolver(h)
	if !ok {
		return C.FMPM_SOLVER_ERR_INVALID_HANDLE
	}
	if outTx == nil {
		st.mu.Lock()
		st.setErr("out_tx is null")
		st.mu.Unlock()
		return C.FMPM_SOLVER_ERR_INVALID_ARG
	}
	*outTx = 0

	st.mu.Lock()
	input := libsolver.InputData{
		Request: libsolver.Request{
			Targets:           append([]libsolver.Target(nil), st.targets...),
			AllowRemove:       st.allowRemove,
			AllowVendorChange: st.allowVendorChange,
		},
		LocalDB:    append([]libsolver.Package(nil), st.localDB...),
		RemoteRepo: append([]libsolver.Package(nil), st.remoteRepo...),
	}
	st.mu.Unlock()

	return resolveAndWrap(st, input, outTx)
}

//export fmpm_solver_resolve_json
func fmpm_solver_resolve_json(h C.fmpm_solver_handle_t, inputJSON *C.char, outTx *C.fmpm_tx_handle_t) (ret C.fmpm_solver_err_t) {
	defer func() {
		if recover() != nil {
			ret = C.FMPM_SOLVER_ERR_INTERNAL
		}
	}()
	st, ok := lookupSolver(h)
	if !ok {
		return C.FMPM_SOLVER_ERR_INVALID_HANDLE
	}
	if inputJSON == nil || outTx == nil {
		st.mu.Lock()
		st.setErr("input_json or out_tx is null")
		st.mu.Unlock()
		return C.FMPM_SOLVER_ERR_INVALID_ARG
	}
	*outTx = 0

	var input libsolver.InputData
	if err := json.Unmarshal([]byte(C.GoString(inputJSON)), &input); err != nil {
		st.mu.Lock()
		st.setErr(fmt.Sprintf("parse input json: %v", err))
		st.mu.Unlock()
		return C.FMPM_SOLVER_ERR_JSON_PARSE
	}
	return resolveAndWrap(st, input, outTx)
}

//export fmpm_tx_count
func fmpm_tx_count(h C.fmpm_tx_handle_t) (ret C.size_t) {
	defer func() {
		if recover() != nil {
			ret = 0
		}
	}()
	ts, ok := lookupTx(h)
	if !ok {
		return 0
	}
	return C.size_t(len(ts.items))
}

//export fmpm_tx_item
func fmpm_tx_item(h C.fmpm_tx_handle_t, index C.size_t, outItem *C.fmpm_tx_item_t) (ret C.fmpm_solver_err_t) {
	defer func() {
		if recover() != nil {
			ret = C.FMPM_SOLVER_ERR_INTERNAL
		}
	}()
	ts, ok := lookupTx(h)
	if !ok {
		return C.FMPM_SOLVER_ERR_INVALID_HANDLE
	}
	if outItem == nil {
		return C.FMPM_SOLVER_ERR_INVALID_ARG
	}
	if outItem.struct_size != C.size_t(unsafe.Sizeof(*outItem)) {
		return C.FMPM_SOLVER_ERR_STRUCT_SIZE
	}
	idx := int(index)
	if idx < 0 || idx >= len(ts.items) {
		return C.FMPM_SOLVER_ERR_OUT_OF_RANGE
	}
	it := ts.items[idx]
	outItem.action = it.action
	outItem.name = it.name
	outItem.arch = it.arch
	outItem.old_version = it.oldVersion
	outItem.new_version = it.newVersion
	outItem.reason = it.reason
	outItem.repository = it.repository
	outItem.impact = it.impact
	return C.FMPM_SOLVER_OK
}

//export fmpm_tx_max_impact
func fmpm_tx_max_impact(h C.fmpm_tx_handle_t) (ret C.fmpm_impact_t) {
	defer func() {
		if recover() != nil {
			ret = C.FMPM_IMPACT_NONE
		}
	}()
	ts, ok := lookupTx(h)
	if !ok {
		return C.FMPM_IMPACT_NONE
	}
	return C.fmpm_impact_t(libsolver.ImpactRank(ts.result.MaxImpact))
}

//export fmpm_tx_status
func fmpm_tx_status(h C.fmpm_tx_handle_t) (ret *C.char) {
	defer func() {
		if recover() != nil {
			ret = emptyCString
		}
	}()
	ts, ok := lookupTx(h)
	if !ok || ts.statusC == nil {
		return emptyCString
	}
	return ts.statusC
}

//export fmpm_tx_report_json
func fmpm_tx_report_json(h C.fmpm_tx_handle_t) (ret *C.char) {
	defer func() {
		if recover() != nil {
			ret = emptyCString
		}
	}()
	ts, ok := lookupTx(h)
	if !ok || ts.reportJSON == nil {
		return emptyCString
	}
	return ts.reportJSON
}

//export fmpm_tx_free
func fmpm_tx_free(h C.fmpm_tx_handle_t) {
	defer func() { _ = recover() }()
	if h == 0 {
		return
	}
	handleMu.Lock()
	ch, ok := txHandles[uint64(h)]
	if ok {
		delete(txHandles, uint64(h))
	}
	handleMu.Unlock()
	if !ok {
		return
	}
	if ts, ok := ch.Value().(*txState); ok {
		ts.close()
	}
	ch.Delete()
}
