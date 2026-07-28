#ifndef GORUSTTERM_CORE_H
#define GORUSTTERM_CORE_H

#include <stdint.h>

typedef struct GortSessionHandle GortSessionHandle;

/* Fixed-size snapshot metadata. The cell grid travels through
 * caller-provided buffers (see gort_session_snapshot) so it has no ceiling. */
typedef struct GortSnapshotMeta {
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
    /* Cells actually written to the caller's buffers this call. */
    uint32_t cells_len;
    /* Cells the full grid requires (cell_rows * cell_cols). Greater than the
     * capacity passed means nothing was written; grow and call again. */
    uint32_t cells_needed;
} GortSnapshotMeta;

/* Cell width classes reported in the widths array. */
#define GORT_WIDTH_CONT   0 /* trailing column of a double-width character */
#define GORT_WIDTH_NARROW 1
#define GORT_WIDTH_WIDE   2 /* leading column of a double-width character */

uint32_t gort_core_version(void);
GortSessionHandle* gort_session_new(void);
GortSessionHandle* gort_session_new_with_command(const uint8_t* data, uintptr_t len);
int32_t gort_session_resize(GortSessionHandle* handle, uint16_t rows, uint16_t cols);
int32_t gort_session_write_input(GortSessionHandle* handle, const uint8_t* data, uintptr_t len);

/* Fills meta plus the five parallel cell arrays, each of which must have room
 * for cell_cap entries. Returns 0 on success. A short buffer is not an error:
 * meta.cells_len is 0, meta.cells_needed reports the required size, and the
 * caller should grow its buffers and call again. */
int32_t gort_session_snapshot(GortSessionHandle* handle,
                              GortSnapshotMeta* meta,
                              uint32_t* out_chars,
                              uint32_t* out_fg,
                              uint32_t* out_bg,
                              uint16_t* out_attrs,
                              uint8_t* out_widths,
                              uintptr_t cell_cap);

void gort_session_free(GortSessionHandle* handle);
uintptr_t gort_last_error_message(uint8_t* buf, uintptr_t cap);

#endif
