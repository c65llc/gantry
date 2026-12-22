// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package figmaclient

import (
	"strings"

	"github.com/c65llc/gantry/internal/refs"
)

type sourceBatch struct {
	fileKey string
	ids     []string
}

func (c *Client) prepareBatch(addresses []string, version, operation string) (sourceBatch, error) {
	if len(addresses) == 0 || strings.TrimSpace(version) == "" {
		return sourceBatch{}, c.operationFailure(operation, "The request needs at least one frame and a file version. Read metadata and retry", nil)
	}
	batch := sourceBatch{}
	seen := map[string]bool{}
	for _, address := range addresses {
		source, err := refs.ParseFigmaAddress(address)
		if err != nil {
			return sourceBatch{}, err
		}
		if batch.fileKey != "" && source.FileKey != batch.fileKey {
			return sourceBatch{}, c.operationFailure(operation, "The request must name one file per batch. Group frames by file and retry", nil)
		}
		batch.fileKey = source.FileKey
		if !seen[source.NodeID] {
			batch.ids = append(batch.ids, source.NodeID)
			seen[source.NodeID] = true
		}
	}
	return batch, nil
}
