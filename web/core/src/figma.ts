// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

/** Constructs a Figma HTTPS node URL from a complete validated citation identity. */
export function figmaNodeURL(id: string): string | null {
  const match = /^([A-Za-z0-9]+)\/([0-9]+):([0-9]+)$/.exec(id);
  if (!match || match[0] !== id) return null;
  return `https://www.figma.com/design/${match[1]}?node-id=${match[2]}-${match[3]}`;
}
