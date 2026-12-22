// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package project

import (
	"errors"
	"io/fs"
	"path"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
)

// ErrBaseReadChanged means provider selection changed during a read. Retry
// after stabilizing the base settings; no provenance record may be returned.
var ErrBaseReadChanged = errors.New("base provider settings changed during the read")

// BaseRead is one read-only provider selection. FS is authoritative for this
// base, Info/Diagnostics retain the actual provider's load result, and Provider
// is a portable kebab-case identity. Revalidate, when non-nil, checks selection
// inputs not represented by FS; it must not write or fetch. A returned FS that
// implements io.Closer is owned by the caller, including on error.
type BaseRead struct {
	FS          fs.FS
	Info        BaseInfo
	Diagnostics []diag.Diagnostic
	Provider    string
	Revalidate  func() error
}

// BaseReader is an optional capability of a BaseSource. ReadBase must select
// the same actual provider as Base without writing or fetching. app supplies
// the project context and e validated extends settings. Errors retain original
// causes; partial results must never be certified as complete. The caller
// observes returned FS operations, invokes Revalidate after loading and closes
// any owned provider, even when a read or validation fails.
type BaseReader interface {
	ReadBase(app fs.FS, e *config.Extends) (BaseRead, error)
}

// ReadBase serves the actual vendored copy through app, preserving underlying
// stat failures instead of reducing them to diagnostic strings. All selection
// inputs are app operations, so no additional Revalidate callback is needed.
func (v Vendored) ReadBase(app fs.FS, e *config.Extends) (BaseRead, error) {
	files, info, ds := v.Base(app, e)
	result := BaseRead{FS: files, Info: info, Diagnostics: ds, Provider: "vendored"}
	if files == nil {
		_, err := fs.Stat(app, path.Join(VendorPath(e.Name), config.FileName))
		if err == nil {
			err = fs.ErrInvalid
		}
		return result, err
	}
	return result, nil
}
