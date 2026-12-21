//go:build linux && cgo

package transform

/*
#include <malloc.h>

static void set_malloc_arena_max(int n) {
#ifdef M_ARENA_MAX
	mallopt(M_ARENA_MAX, n);
#endif
}
*/
import "C"

import "os"

// mallocArenaMax limits the number of glibc malloc arenas. By default glibc creates up to
// 8 arenas per CPU: libvips threads allocate image buffers in their own arena, and the memory
// they free stays reserved by the process, which inflates the RSS under concurrent load.
const mallocArenaMax = 2

// setMallocArenaMax applies mallocArenaMax unless MALLOC_ARENA_MAX is already set in the environment.
func setMallocArenaMax() {
	if _, ok := os.LookupEnv("MALLOC_ARENA_MAX"); ok {
		return
	}
	C.set_malloc_arena_max(C.int(mallocArenaMax))
}
