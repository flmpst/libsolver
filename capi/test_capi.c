#include <assert.h>
#include <stdio.h>
#include <string.h>
#include "fmpm_solver.h"

int main(void) {
    /* 1. ABI version */
    assert(fmpm_solver_abi_version() == FMPM_SOLVER_ABI_VERSION);

    /* 2. Null / invalid handle safety (must never crash) */
    fmpm_solver_free(0);
    fmpm_tx_free(0);
    assert(fmpm_tx_count(0) == 0);
    assert(fmpm_solver_add_target(999999, "foo", "INSTALL") == FMPM_SOLVER_ERR_INVALID_HANDLE);

    /* 3. One-shot JSON resolve + repo priority + impact aggregation */
    fmpm_solver_handle_t s = fmpm_solver_new();
    assert(s != 0);

    const char *input_json =
        "{"
        "  \"request\": {\"targets\": [{\"name\": \"app\", \"action\": \"INSTALL\"}]},"
        "  \"remote_repo\": ["
        "    {\"name\": \"glibc\", \"version\": \"2.44\", \"architecture\": \"x86_64\", \"essential\": true, \"repository\": \"core\", \"repo_priority\": 100, \"impact\": \"critical_runtime\"},"
        "    {\"name\": \"glibc\", \"version\": \"2.45\", \"architecture\": \"x86_64\", \"essential\": true, \"repository\": \"thirdparty\", \"repo_priority\": 50, \"impact\": \"critical_runtime\"},"
        "    {\"name\": \"app\", \"version\": \"1.0\", \"architecture\": \"x86_64\", \"repository\": \"extra\", \"repo_priority\": 50, \"impact\": \"session\", \"dependencies\": [{\"any_of\": [{\"name\": \"glibc\", \"constraint\": \">=2.44\"}]}]}"
        "  ]"
        "}";

    fmpm_tx_handle_t tx = 0;
    fmpm_solver_err_t err = fmpm_solver_resolve_json(s, input_json, &tx);
    assert(err == FMPM_SOLVER_OK);
    assert(tx != 0);
    assert(strcmp(fmpm_tx_status(tx), "SUCCESS") == 0);
    assert(fmpm_tx_max_impact(tx) == FMPM_IMPACT_CRITICAL_RUNTIME);
    assert(fmpm_tx_count(tx) == 2);

    /* Struct size validation */
    fmpm_tx_item_t bad_item;
    memset(&bad_item, 0, sizeof(bad_item));
    bad_item.struct_size = 4;
    assert(fmpm_tx_item(tx, 0, &bad_item) == FMPM_SOLVER_ERR_STRUCT_SIZE);

    /* Out-of-range validation */
    fmpm_tx_item_t item;
    memset(&item, 0, sizeof(item));
    item.struct_size = sizeof(item);
    assert(fmpm_tx_item(tx, 99, &item) == FMPM_SOLVER_ERR_OUT_OF_RANGE);

    /* Iterate borrowed items (no free needed per item) */
    int saw_core_glibc = 0;
    for (size_t i = 0; i < fmpm_tx_count(tx); i++) {
        memset(&item, 0, sizeof(item));
        item.struct_size = sizeof(item);
        assert(fmpm_tx_item(tx, i, &item) == FMPM_SOLVER_OK);
        printf("  [%zu] %s %s:%s -> %s (repo=%s, impact=%d)\n",
               i, item.action, item.name, item.arch, item.new_version, item.repository, item.impact);
        if (strcmp(item.name, "glibc") == 0 && strcmp(item.new_version, "2.44") == 0 && strcmp(item.repository, "core") == 0) {
            saw_core_glibc = 1;
        }
    }
    assert(saw_core_glibc == 1);
    fmpm_tx_free(tx);
    /* Double-free must be safe no-op */
    fmpm_tx_free(tx);

    /* 4. Incremental builder + Pinned conflict report */
    assert(fmpm_solver_add_local_json(s, "{\"name\":\"glibc\",\"version\":\"2.44\",\"architecture\":\"x86_64\",\"essential\":true,\"pinned\":true}") == FMPM_SOLVER_OK);
    assert(fmpm_solver_add_remote_json(s, "{\"name\":\"glibc\",\"version\":\"2.45\",\"architecture\":\"x86_64\",\"essential\":true}") == FMPM_SOLVER_OK);
    assert(fmpm_solver_add_target(s, "glibc", "UPGRADE") == FMPM_SOLVER_OK);

    fmpm_tx_handle_t tx2 = 0;
    err = fmpm_solver_resolve(s, &tx2);
    assert(err == FMPM_SOLVER_ERR_CONFLICT);
    assert(tx2 != 0);
    assert(strcmp(fmpm_tx_status(tx2), "ERROR") == 0);
    assert(strstr(fmpm_tx_report_json(tx2), "unhold") != NULL);
    printf("  conflict report: %s\n", fmpm_solver_last_error(s));

    fmpm_tx_free(tx2);
    fmpm_solver_free(s);
    fmpm_solver_free(s); /* Double-free safe */

    printf("C ABI v2 tests PASSED!\n");
    return 0;
}
