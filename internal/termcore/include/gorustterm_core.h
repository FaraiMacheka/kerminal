#ifndef GORUSTTERM_CORE_H
#define GORUSTTERM_CORE_H

#include <stdint.h>

typedef struct GortSessionHandle GortSessionHandle;

typedef struct GortSnapshot {
    uint16_t rows;
    uint16_t cols;
    uint16_t cursor_row;
    uint16_t cursor_col;
    uint8_t cursor_visible;
    uint8_t running;
    int32_t exit_code;
    uint32_t preview_len;
    uint8_t preview[512];
    uint16_t cell_rows;
    uint16_t cell_cols;
    uint32_t cells_len;
    uint8_t cells[4096];
    uint32_t cell_fg[4096];
    uint32_t cell_bg[4096];
    uint16_t cell_attrs[4096];
} GortSnapshot;

uint32_t gort_core_version(void);
GortSessionHandle* gort_session_new(void);
GortSessionHandle* gort_session_new_with_command(const uint8_t* data, uintptr_t len);
int32_t gort_session_resize(GortSessionHandle* handle, uint16_t rows, uint16_t cols);
int32_t gort_session_write_input(GortSessionHandle* handle, const uint8_t* data, uintptr_t len);
int32_t gort_session_snapshot(GortSessionHandle* handle, GortSnapshot* snapshot);
void gort_session_free(GortSessionHandle* handle);
uintptr_t gort_last_error_message(uint8_t* buf, uintptr_t cap);

#endif
