// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// "Disagrees with…": the gesture from a captured frame to a filed defect.
// It opens a picker of the rulings the frame may disagree with (the pass's
// own first, then the other active ones), and the pick opens NewDefect
// pre-filled with the frame, its platform and app, the ruling and a title
// stub. A saved defect is where the app goes next: the board, with that
// card in view. Cancelling either dialog writes nothing and gives focus
// back to the button.

import { useEffect, useId, useRef, useState } from "preact/hooks";
import type { Frame, Model, Pass, Ruling } from "@c65llc/gantry-core";

import { disagreement, rulingPicks } from "../model/pass.ts";
import type { RulingPick } from "../model/pass.ts";
import { navigate } from "../router.ts";
import { NewDefect } from "./NewDefect.tsx";

interface Props {
  model: Model;
  pass: Pass;
  frame: Frame;
}

function Picker({ frame, picks, onPick, onCancel }: { frame: Frame; picks: RulingPick[]; onPick: (r: Ruling) => void; onCancel: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const heading = useId();
  const picked = useRef(false);
  useEffect(() => {
    const d = dialog.current;
    if (d && !d.open) d.showModal();
  }, []);
  const group = (title: string, items: RulingPick[]) =>
    items.length === 0 ? null : (
      <section class="picker__group" aria-label={title}>
        <h3>{title}</h3>
        <ul class="picker__list">
          {items.map(({ ruling: r }) => (
            <li key={r.id}>
              <button
                type="button"
                class="button picker__ruling"
                onClick={() => {
                  // Closing runs onClose, which is a cancel; the pick is taken first.
                  picked.current = true;
                  onPick(r);
                }}
              >
                <code>{r.id}</code> {r.noun}
              </button>
            </li>
          ))}
        </ul>
      </section>
    );
  return (
    <dialog
      ref={dialog}
      class="defect-dialog"
      aria-labelledby={heading}
      onClose={() => {
        if (!picked.current) onCancel();
      }}
    >
      <div class="defect-form">
        <div class="defect-dialog__head">
          <h2 id={heading}>
            Frame <code>{frame.id}</code> disagrees with…
          </h2>
        </div>
        {picks.length === 0 ? <p class="defect-form__hint">This project has no rulings to disagree with.</p> : null}
        {group("Rulings of this pass", picks.filter((p) => p.ofPass))}
        {group("Other rulings", picks.filter((p) => !p.ofPass))}
        <div class="defect-form__actions">
          <button type="button" class="button" onClick={() => dialog.current?.close()}>
            Cancel
          </button>
        </div>
      </div>
    </dialog>
  );
}

type Stage = { at: "idle" } | { at: "pick" } | { at: "file"; ruling: Ruling };

export function Disagrees({ model, pass, frame }: Props) {
  const [stage, setStage] = useState<Stage>({ at: "idle" });
  const [said, setSaid] = useState<string | null>(null);
  const button = useRef<HTMLButtonElement>(null);
  const back = () => setTimeout(() => button.current?.focus());
  return (
    <div class="disagrees">
      <button
        ref={button}
        type="button"
        class="button button--small"
        onClick={() => {
          setSaid(null);
          setStage({ at: "pick" });
        }}
      >
        Disagrees with…<span class="visually-hidden"> ({frame.id})</span>
      </button>
      <p class="disagrees__status" role="status">
        {said}
      </p>
      {stage.at === "pick" ? (
        <Picker
          frame={frame}
          picks={rulingPicks(model, pass)}
          onPick={(ruling) => setStage({ at: "file", ruling })}
          onCancel={() => {
            setStage({ at: "idle" });
            back();
          }}
        />
      ) : null}
      {stage.at === "file" ? (
        <NewDefect
          model={model}
          initial={disagreement(frame, stage.ruling)}
          onDone={(status, filed) => {
            setStage({ at: "idle" });
            if (filed !== null) {
              navigate({ name: "defects", query: { focus: filed } });
              return;
            }
            setSaid(status);
            back();
          }}
        />
      ) : null}
    </div>
  );
}
