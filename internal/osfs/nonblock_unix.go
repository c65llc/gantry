// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//go:build !windows

package osfs

import "syscall"

// nonblock makes an open of a pipe return at once instead of waiting for
// a writer.
const nonblock = syscall.O_NONBLOCK
