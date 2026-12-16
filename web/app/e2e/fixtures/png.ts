// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A real, decodable PNG built here (so no binary is checked in): width ×
// height of one grey, as the evidence specs need an image a browser shows.

import { createHash } from "node:crypto";
import { crc32, deflateSync } from "node:zlib";

function chunk(type: string, data: Uint8Array): Buffer {
  const head = Buffer.alloc(8);
  head.writeUInt32BE(data.length, 0);
  head.write(type, 4, "ascii");
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(Buffer.concat([head.subarray(4), data])) >>> 0, 0);
  return Buffer.concat([head, data, crc]);
}

/** png is a greyscale PNG of width × height. */
export function png(width: number, height: number, grey = 0x80): Uint8Array {
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(width, 0);
  ihdr.writeUInt32BE(height, 4);
  ihdr[8] = 8; // bit depth
  ihdr[9] = 0; // greyscale
  const rows = Buffer.alloc((width + 1) * height, grey);
  for (let y = 0; y < height; y++) rows[y * (width + 1)] = 0; // filter: none
  const sig = Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]);
  return new Uint8Array(
    Buffer.concat([sig, chunk("IHDR", ihdr), chunk("IDAT", deflateSync(rows)), chunk("IEND", new Uint8Array())]),
  );
}

/**
 * storedPng is a greyscale PNG of width × height, each pixel grey, whose
 * image data is zlib with one stored (uncompressed) deflate block: no
 * compressor is involved, so its bytes are the ones internal/cli's
 * storedPNG builds for capture-golden-pngs.json.
 */
export function storedPng(width: number, height: number, grey: number): Uint8Array {
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(width, 0);
  ihdr.writeUInt32BE(height, 4);
  ihdr[8] = 8; // bit depth
  ihdr[9] = 0; // greyscale
  const rows = Buffer.alloc((width + 1) * height, grey);
  for (let y = 0; y < height; y++) rows[y * (width + 1)] = 0; // filter: none
  const z = Buffer.alloc(2 + 5 + rows.length + 4);
  z[0] = 0x78;
  z[1] = 0x01;
  z[2] = 1; // a final stored block
  z.writeUInt16LE(rows.length, 3);
  z.writeUInt16LE(~rows.length & 0xffff, 5);
  rows.copy(z, 7);
  z.writeUInt32BE(adler32(rows), 7 + rows.length);
  const sig = Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]);
  return new Uint8Array(Buffer.concat([sig, chunk("IHDR", ihdr), chunk("IDAT", z), chunk("IEND", new Uint8Array())]));
}

function adler32(data: Uint8Array): number {
  let a = 1;
  let b = 0;
  for (const x of data) {
    a = (a + x) % 65521;
    b = (b + a) % 65521;
  }
  return ((b << 16) | a) >>> 0;
}

export const sha256 = (data: Uint8Array) => createHash("sha256").update(data).digest("hex");

/** blobPath is where a frame's PNG lives under docs/design (internal/evidence.BlobPath). */
export const blobPath = (oid: string) => `docs/design/evidence/blobs/${oid.slice(0, 2)}/${oid}.png`;

/** lfsPointer is a Git LFS pointer file for oid. */
export const lfsPointer = (oid: string, size: number) =>
  `version https://git-lfs.github.com/spec/v1\noid sha256:${oid}\nsize ${size}\n`;
