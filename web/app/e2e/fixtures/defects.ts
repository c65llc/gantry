// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// examples/reference-slice with defects added in each status, for the
// defects board's specs. The slice's own D-042 (closed, ios, unseen,
// blocking) stays as it is.

import type { Files } from "../helpers.ts";
import { referenceSlice } from "./reference-slice.ts";

function defect(id: string, front: string): [string, string] {
  return [`docs/design/defects/${id}.md`, `---\nid: ${id}\n${front}---\nSeen in a test.\n`];
}

/** withDefects is reference-slice plus D-043 (open), D-044 (fixed) and D-045 (wontfix). */
export function withDefects(): Files {
  return {
    ...referenceSlice(),
    ...Object.fromEntries([
      defect(
        "D-043",
        "title: The tab bar's New button has no label\nplatforms: [ios]\napps: [edit]\nrulings: [mobile-tab-bar]\n" +
          "severity: polish\nclass: unruled\nstatus: open\n",
      ),
      defect(
        "D-044",
        "title: Labels wrap on a narrow window\nplatforms: [web, macos]\nrulings: [naming-labels]\n" +
          "severity: blocking\nclass: unread\nstatus: fixed\n",
      ),
      defect(
        "D-045",
        "title: The bar flickers on rotate\nplatforms: [android]\nseverity: future\nclass: unread\nstatus: wontfix\n" +
          "wontfixReason: The platform redraws the bar; nothing in the app can stop it.\n",
      ),
    ]),
  };
}
