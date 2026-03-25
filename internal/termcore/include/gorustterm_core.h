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
} GortSnapshot;

uint32_t gort_core_version(void);
GortSessionHandle* gort_session_new(void);
int32_t gort_session_resize(GortSessionHandle* handle, uint16_t rows, uint16_t cols);
int32_t gort_session_snapshot(GortSessionHandle* handle, GortSnapshot* snapshot);
void gort_session_free(GortSessionHandle* handle);

#endif
