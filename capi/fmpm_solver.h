#ifndef FMPM_SOLVER_H
#define FMPM_SOLVER_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

#define FMPM_SOLVER_ABI_VERSION 2U

/* Opaque cgo.Handle-backed integer handle. 0 means invalid/null handle. */
typedef uint64_t fmpm_solver_handle_t;
typedef uint64_t fmpm_tx_handle_t;

typedef enum {
    FMPM_SOLVER_OK                  = 0,
    FMPM_SOLVER_ERR_INVALID_HANDLE  = 1,
    FMPM_SOLVER_ERR_INVALID_ARG     = 2,
    FMPM_SOLVER_ERR_JSON_PARSE      = 3,
    FMPM_SOLVER_ERR_CONFLICT        = 4,
    FMPM_SOLVER_ERR_OUT_OF_RANGE    = 5,
    FMPM_SOLVER_ERR_STRUCT_SIZE     = 6,
    FMPM_SOLVER_ERR_INTERNAL        = 99
} fmpm_solver_err_t;

typedef enum {
    FMPM_IMPACT_NONE             = 0,
    FMPM_IMPACT_SESSION          = 1,
    FMPM_IMPACT_REBOOT           = 2,
    FMPM_IMPACT_CRITICAL_RUNTIME = 3
} fmpm_impact_t;

/*
 * Versioned read-only transaction item.
 * Caller MUST initialize `struct_size = sizeof(fmpm_tx_item_t)` before calling fmpm_tx_item().
 * All `const char*` pointers are borrowed from the tx handle and remain valid until fmpm_tx_free(tx).
 * Caller MUST NOT free any string pointer in this struct.
 */
typedef struct {
    size_t      struct_size;
    const char *action;      /* INSTALL / UPGRADE / DOWNGRADE / REMOVE */
    const char *name;
    const char *arch;
    const char *old_version; /* "" when not applicable */
    const char *new_version; /* "" when not applicable */
    const char *reason;      /* user-request / dependency / conflict / replacement */
    const char *repository;  /* "" when not applicable */
    int32_t     impact;      /* fmpm_impact_t */
} fmpm_tx_item_t;

#ifndef FMPM_SOLVER_BUILDING_CGO

/* ABI version check */
uint32_t fmpm_solver_abi_version(void);

/* Solver lifecycle */
fmpm_solver_handle_t fmpm_solver_new(void);
void                 fmpm_solver_free(fmpm_solver_handle_t solver);

/* Borrowed last error string owned by the solver handle (never free; "" if no error). */
const char *fmpm_solver_last_error(fmpm_solver_handle_t solver);

/* Incremental input builders (preserve full v2 semantics: any_of, pinned, priority, multi_arch, impact). */
fmpm_solver_err_t fmpm_solver_add_local_json(fmpm_solver_handle_t solver, const char *pkg_json);
fmpm_solver_err_t fmpm_solver_add_remote_json(fmpm_solver_handle_t solver, const char *pkg_json);
fmpm_solver_err_t fmpm_solver_add_target(fmpm_solver_handle_t solver, const char *name, const char *action);
fmpm_solver_err_t fmpm_solver_set_flags(fmpm_solver_handle_t solver, int allow_remove, int allow_vendor_change);

/* Resolve from incrementally built solver state.
 * Always writes a valid tx handle to *out_tx on FMPM_SOLVER_OK or FMPM_SOLVER_ERR_CONFLICT
 * so caller can inspect fmpm_tx_report_json(*out_tx); caller must free *out_tx with fmpm_tx_free().
 */
fmpm_solver_err_t fmpm_solver_resolve(fmpm_solver_handle_t solver, fmpm_tx_handle_t *out_tx);

/* One-shot JSON resolve (InputData JSON -> tx handle). */
fmpm_solver_err_t fmpm_solver_resolve_json(
    fmpm_solver_handle_t solver,
    const char          *input_json,
    fmpm_tx_handle_t    *out_tx
);

/* Transaction inspection (zero per-field malloc/free leaks). */
size_t            fmpm_tx_count(fmpm_tx_handle_t tx);
fmpm_solver_err_t fmpm_tx_item(fmpm_tx_handle_t tx, size_t index, fmpm_tx_item_t *out_item);
fmpm_impact_t     fmpm_tx_max_impact(fmpm_tx_handle_t tx);
const char       *fmpm_tx_status(fmpm_tx_handle_t tx);      /* borrowed: "SUCCESS" or "ERROR" */
const char       *fmpm_tx_report_json(fmpm_tx_handle_t tx); /* borrowed: full OutputData JSON */
void              fmpm_tx_free(fmpm_tx_handle_t tx);

#endif /* !FMPM_SOLVER_BUILDING_CGO */

#ifdef __cplusplus
}
#endif

#endif /* FMPM_SOLVER_H */
