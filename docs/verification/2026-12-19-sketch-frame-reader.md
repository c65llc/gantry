# Sketch frame inventory verification

- **Related:** #118
- **Status:** Offline frame reader

The failing-first tests read repository-owned portable 146 and actual free
Sketch CLI-migrated 197 archives. Both yield the same named frame with its
stable ID, page identity and geometry; the nested rectangle does not resolve
as a frame. The archive SHA-256 uses the exact input bytes. Additional tests
verify nested native frames, duplicate IDs, ambiguous names, invalid
references, missing pages, size/depth limits, malformed JSON, symlinks and
corrupt or unsupported ZIP entries.

The package race tests passed with 98.4% statement coverage. Go vet and
Gantry lint passed. The dependent design citation seam, generated pages,
render adapter and evidence persistence remain subsequent layers.
