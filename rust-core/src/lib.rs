use std::ffi::c_void;

struct SessionState {
    rows: u16,
    cols: u16,
    cursor_row: u16,
    cursor_col: u16,
    cursor_visible: bool,
}

#[repr(C)]
pub struct GortSessionHandle {
    opaque: *mut c_void,
}

#[repr(C)]
pub struct GortSnapshot {
    rows: u16,
    cols: u16,
    cursor_row: u16,
    cursor_col: u16,
    cursor_visible: u8,
}

fn session_state_mut<'a>(handle: *mut GortSessionHandle) -> Option<&'a mut SessionState> {
    if handle.is_null() {
        return None;
    }

    let state_ptr = unsafe { (*handle).opaque as *mut SessionState };
    if state_ptr.is_null() {
        return None;
    }

    Some(unsafe { &mut *state_ptr })
}

#[no_mangle]
pub extern "C" fn gort_core_version() -> u32 {
    1
}

#[no_mangle]
pub extern "C" fn gort_session_new() -> *mut GortSessionHandle {
    let state = Box::new(SessionState {
        rows: 24,
        cols: 80,
        cursor_row: 0,
        cursor_col: 0,
        cursor_visible: true,
    });

    Box::into_raw(Box::new(GortSessionHandle {
        opaque: Box::into_raw(state) as *mut c_void,
    }))
}

#[no_mangle]
pub extern "C" fn gort_session_resize(handle: *mut GortSessionHandle, rows: u16, cols: u16) -> i32 {
    let Some(state) = session_state_mut(handle) else {
        return -1;
    };
    if rows == 0 || cols == 0 {
        return -2;
    }

    state.rows = rows;
    state.cols = cols;
    if state.cursor_row >= rows {
        state.cursor_row = rows - 1;
    }
    if state.cursor_col >= cols {
        state.cursor_col = cols - 1;
    }

    0
}

#[no_mangle]
pub extern "C" fn gort_session_snapshot(handle: *mut GortSessionHandle, snapshot: *mut GortSnapshot) -> i32 {
    let Some(state) = session_state_mut(handle) else {
        return -1;
    };
    if snapshot.is_null() {
        return -2;
    }

    unsafe {
        (*snapshot).rows = state.rows;
        (*snapshot).cols = state.cols;
        (*snapshot).cursor_row = state.cursor_row;
        (*snapshot).cursor_col = state.cursor_col;
        (*snapshot).cursor_visible = if state.cursor_visible { 1 } else { 0 };
    }

    0
}

#[no_mangle]
pub extern "C" fn gort_session_free(handle: *mut GortSessionHandle) {
    if handle.is_null() {
        return;
    }

    unsafe {
        let boxed_handle = Box::from_raw(handle);
        if !boxed_handle.opaque.is_null() {
            drop(Box::from_raw(boxed_handle.opaque as *mut SessionState));
        }
    }
}
