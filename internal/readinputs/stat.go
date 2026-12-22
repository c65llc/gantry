// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package readinputs

import (
	"errors"
	"io/fs"
	"strings"
	"time"
)

// Metadata identifies the portable fields actually read from a stat result.
// Used flags distinguish a consumed zero value from an unobserved property.
type Metadata struct {
	NameUsed      bool   `json:"nameUsed"`
	SizeUsed      bool   `json:"sizeUsed"`
	ModeUsed      bool   `json:"modeUsed"`
	DirectoryUsed bool   `json:"directoryUsed"`
	Name          string `json:"name,omitempty"`
	Size          int64  `json:"size,omitempty"`
	Mode          uint32 `json:"mode,omitempty"`
	Directory     bool   `json:"directory,omitempty"`
}

type metadataInfo struct {
	view       *View
	path, name string
	size       int64
	mode       fs.FileMode
	directory  bool
	used       Metadata
}

func (i *metadataInfo) Name() string {
	if !fs.ValidPath(i.name) || strings.ContainsAny(i.name, `\/:`) || len(i.name) > 1024 {
		_ = i.view.refuse(i.path, "provider name is not portable metadata", fs.ErrInvalid)
	}
	i.used.NameUsed, i.used.Name = true, i.name
	return i.name
}
func (i *metadataInfo) Size() int64 { i.used.SizeUsed, i.used.Size = true, i.size; return i.size }
func (i *metadataInfo) Mode() fs.FileMode {
	i.used.ModeUsed, i.used.Mode = true, uint32(i.mode)
	return i.mode
}
func (i *metadataInfo) IsDir() bool {
	i.used.DirectoryUsed, i.used.Directory = true, i.directory
	return i.directory
}
func (i *metadataInfo) ModTime() time.Time {
	_ = i.view.refuse(i.path, "timestamp metadata cannot be represented in portable read inputs", fs.ErrInvalid)
	return time.Time{}
}
func (i *metadataInfo) Sys() any {
	_ = i.view.refuse(i.path, "opaque native metadata cannot be represented in portable read inputs", fs.ErrInvalid)
	return nil
}
func (i *metadataInfo) matches(current fs.FileInfo) bool {
	return (!i.used.NameUsed || i.name == current.Name()) && (!i.used.SizeUsed || i.size == current.Size()) &&
		(!i.used.ModeUsed || i.mode == current.Mode()) && (!i.used.DirectoryUsed || i.directory == current.IsDir())
}

func stat(base fs.FS, name string) (info fs.FileInfo, err error) {
	if provider, ok := base.(fs.StatFS); ok {
		return provider.Stat(name)
	}
	file, err := base.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closed := file.Close(); closed != nil {
			err = errors.Join(err, closed)
		}
	}()
	return file.Stat()
}

// Stat memoizes metadata and tracks its field access. Timestamp and native
// getters make Seal refuse rather than silently expose an unrecorded input.
func (v *View) Stat(name string) (fs.FileInfo, error) {
	if err := v.validate(name); err != nil {
		return nil, err
	}
	key := "stat:" + name
	if value, ok := v.inputs[key]; ok {
		if value.err != nil {
			return nil, value.err
		}
		return value.info, nil
	}
	info, err := stat(v.base, name)
	value := captured{observation: Observation{Path: name, Kind: "stat"}, err: err}
	if err != nil {
		if !isMissing(err) {
			return nil, v.refuse(name, "metadata could not be read completely", err)
		}
		value.observation.Kind = "missing"
	} else {
		value.info = &metadataInfo{view: v, path: name, name: info.Name(), size: info.Size(), mode: info.Mode(), directory: info.IsDir()}
		value.observation.Metadata = &value.info.used
	}
	if retained := v.retain(key, value); retained != nil {
		return nil, retained
	}
	if err != nil {
		return nil, err
	}
	return value.info, nil
}
