// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package readinputs

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
)

func readPrefix(base fs.FS, name string, limit int64) (data []byte, err error) {
	file, err := base.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closed := file.Close(); closed != nil {
			err = errors.Join(err, closed)
		}
	}()
	return io.ReadAll(io.LimitReader(file, limit))
}

func (v *View) consistentBytes(name string, data []byte, full bool) error {
	for _, value := range v.inputs {
		previous := value.observation
		if previous.Path != name {
			continue
		}
		if previous.Kind == "missing" {
			return v.refuse(name, "source changed during the read", value.err)
		}
		if previous.Kind != "file" && previous.Kind != "prefix" {
			continue
		}
		length := min(len(data), len(value.data))
		oldFull := previous.Kind == "file" || int64(len(value.data)) < previous.Limit
		if !bytes.Equal(data[:length], value.data[:length]) || (oldFull && len(data) > len(value.data)) || (full && len(data) < len(value.data)) {
			return v.refuse(name, "source changed during the read", nil)
		}
	}
	return nil
}

// ReadPrefix captures at most limit bytes without claiming to consume the tail.
// The owned file is closed before returning; both read and close causes survive.
// Invalid limits, changed versions or provider failures refuse the read set.
func (v *View) ReadPrefix(name string, limit int64) ([]byte, error) {
	if err := v.validate(name); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > maximumFileBytes {
		return nil, v.refuse(name, "prefix limit must be between 1 byte and 8 MiB", fs.ErrInvalid)
	}
	if full, ok := v.inputs["file:"+name]; ok {
		return slices.Clone(full.data[:min(int64(len(full.data)), limit)]), full.err
	}
	key := fmt.Sprintf("prefix:%d:%s", limit, name)
	if value, ok := v.inputs[key]; ok {
		return slices.Clone(value.data), value.err
	}
	data, err := readPrefix(v.base, name, limit)
	value := captured{observation: Observation{Path: name, Kind: "prefix", Limit: limit}, data: data, err: err}
	if err != nil {
		if !isMissing(err) {
			return nil, v.refuse(name, "prefix could not be read completely", err)
		}
		value.observation = Observation{Path: name, Kind: "missing"}
	} else {
		if stable := v.consistentBytes(name, data, int64(len(data)) < limit); stable != nil {
			return nil, stable
		}
		value.observation.Bytes = int64(len(data))
		value.observation.Digest = fmt.Sprintf("%x", sha256.Sum256(data))
	}
	if retained := v.retain(key, value); retained != nil {
		return nil, retained
	}
	return slices.Clone(data), err
}
