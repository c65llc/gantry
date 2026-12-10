// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The window: a full-height sidebar (the current view's navigator), a
// unified toolbar over the content and the right pane, the content, and the
// right pane with its Inspector and Agent tabs. The chrome is neutral and
// carries no branding (@ruling:chrome-brand-on-start-only): the start
// screen alone shows the app's icon and name. The toolbar holds the
// project menu (Open Folder…, Recent, Close Project, and in the browser
// About and the docs and source), the view switcher, the problems
// indicator and the pane toggles. There is no footer
// (@ruling:chrome-no-footer); the version is in About
// (@ruling:chrome-version-in-about).

import type { ComponentChildren } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";

import { agentAvailable, agentOpen } from "../agent/store.ts";
import { canOpenInPlace, restoreRecent } from "../host/fsaccess.ts";
import type { RecentEntry } from "../host/fsaccess.ts";
import { ReadonlyHost } from "../host/readonly.ts";
import { hrefFor, route } from "../router.ts";
import type { Route, RouteName } from "../router.ts";
import { aboutOpen, closeProject, inspectorSlot, isNarrowWindow, NARROW_WINDOW, paneOpen, paneShows, sidebarOpen, sidebarSlot, togglePane } from "../shell.ts";
import { app, chooseWatchFolder, cliSetup, desktop, desktopRecents, openDesktopFolder, openDesktopRecent, openInPlace, openRecent } from "../store.ts";
import { AgentPanel } from "./AgentPanel.tsx";
import { Icon } from "./icons.tsx";
import { lintSummary } from "./lint-summary.ts";
import { Pending } from "./Pending.tsx";
import { inShell } from "./Slots.tsx";

export const DOCS = "https://gantry.uijig.com";
export const SOURCE = "https://github.com/c65llc/gantry";
export const TAGLINE = "Design decisions and defects, as plain files.";
/** The app icon, as the PWA's manifest has it. */
export const ICON_URL = `${import.meta.env.BASE_URL}icons/icon-192.png`;

// Lint is not a view of its own here: the toolbar's problems indicator opens it.
const views: { label: string; to: "ledger" | "defects" | "compare"; match: RouteName[] }[] = [
  { label: "Ledger", to: "ledger", match: ["ledger", "ruling", "pass"] },
  { label: "Defects", to: "defects", match: ["defects"] },
  { label: "Compare", to: "compare", match: ["compare"] },
];

/** count is "1 ruling" or "3 defects". */
function count(n: number, one: string): string {
  return `${n} ${one}${n === 1 ? "" : "s"}`;
}

/** subtitleFor is what the toolbar says under the project's name: the selection, or the project's counts. */
export function subtitleFor(r: Route, readonly: boolean): string {
  const model = app.model.value;
  let what = model ? `${count(model.rulings.length, "ruling")} · ${count(model.defects.length, "defect")}` : "";
  if (r.name === "ruling") {
    const x = model?.rulings.find((y) => y.id === r.id);
    what = x ? (x.noun && x.noun !== x.id ? `${x.noun} · ${x.id}` : x.id) : r.id;
  } else if (r.name === "pass") {
    const p = model?.passes.find((y) => y.id === r.id);
    what = p ? `${p.id} ${p.title}`.trim() : r.id;
  } else if (r.name === "lint") {
    what = "Problems";
  }
  return readonly ? (what ? `View only · ${what}` : "View only") : what;
}

/** isDesktop: the desktop app, whose native menus hold About, Help and the shortcuts. */
const isDesktop = () => desktop;

interface MenuItem {
  label: string;
  kbd?: string | undefined;
  run?: () => void;
  href?: string;
  checked?: boolean;
}

type MenuEntry = MenuItem | { heading: string } | "separator";

/**
 * ProjectMenu is the project's name in the toolbar and the menu it opens:
 * the way back to the start screen (Close Project) as well as Open
 * Folder…, the recent projects and, in the browser, About and Help.
 */
function ProjectMenu({ name, subtitle, externalLinks }: { name: string; subtitle: string; externalLinks: boolean }) {
  const [open, setOpen] = useState(false);
  const [recent, setRecent] = useState<{ label: string; run: () => void; current: boolean }[]>([]);
  const button = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const desktop = isDesktop();

  useEffect(() => {
    if (!open) return;
    let live = true;
    const shown = (list: { label: string; run: () => void; current: boolean }[]) => live && setRecent(list.slice(0, 6));
    if (desktop) {
      desktopRecents()
        .then((rs) => shown(rs.map((r) => ({ label: r.name, run: () => void openDesktopRecent(r.path), current: r.name === name }))))
        .catch(() => undefined);
    } else if (canOpenInPlace()) {
      restoreRecent()
        .then((rs: RecentEntry[]) => shown(rs.map((r) => ({ label: r.name, run: () => void openRecent(r), current: r.name === name }))))
        .catch(() => undefined);
    }
    menu.current?.querySelector<HTMLElement>('[role="menuitem"]')?.focus();
    const outside = (e: PointerEvent) => {
      if (!menu.current?.contains(e.target as Node) && !button.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("pointerdown", outside);
    return () => {
      live = false;
      document.removeEventListener("pointerdown", outside);
    };
  }, [open, name]);

  const close = (refocus: boolean) => {
    setOpen(false);
    if (refocus) setTimeout(() => button.current?.focus(), 0);
  };
  const cli = cliSetup;
  const entries: MenuEntry[] = [
    {
      label: "Open Folder…",
      kbd: desktop ? "⌘O" : undefined,
      run: () => {
        if (desktop) void openDesktopFolder();
        else if (canOpenInPlace()) void openInPlace();
        else closeProject();
      },
    },
    ...(recent.length > 0 ? [{ heading: "Recent" }, ...recent.map((r) => ({ label: r.label, run: r.run, checked: r.current }))] : []),
    // A desktop project's captures folder, and the CLI, as the File menu has it.
    ...(app.host.value?.kind === "tauri" ? (["separator", { label: "Watch Folder…", run: () => void chooseWatchFolder() }] as MenuEntry[]) : []),
    ...(desktop && cli ? (["separator", { label: "Install Command Line Tools…", run: () => void cli.install().catch(() => undefined) }] as MenuEntry[]) : []),
    ...(desktop
      ? []
      : ([
          "separator",
          { label: "About Gantry", run: () => (aboutOpen.value = true) },
          externalLinks ? { label: "Documentation", href: DOCS } : null,
          externalLinks ? { label: "Source Code (AGPL-3.0)", href: SOURCE } : null,
        ].filter(Boolean) as MenuEntry[])),
    "separator",
    { label: "Close Project", kbd: desktop ? "⇧⌘W" : undefined, run: () => void closeProject() },
  ];

  const onKeyDown = (e: KeyboardEvent) => {
    const items = [...(menu.current?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])];
    const at = items.indexOf(document.activeElement as HTMLElement);
    if (e.key === "Escape") {
      e.preventDefault();
      close(true);
    } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const by = e.key === "ArrowDown" ? 1 : -1;
      items[(at + by + items.length) % items.length]?.focus();
    } else if (e.key === "Home" || e.key === "End") {
      e.preventDefault();
      (e.key === "Home" ? items[0] : items[items.length - 1])?.focus();
    } else if (e.key === "Tab") {
      close(false);
    }
  };

  return (
    <div class="project-menu">
      <button
        ref={button}
        type="button"
        class="toolbar__title"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? "project-menu" : undefined}
        onClick={() => setOpen(!open)}
        onKeyDown={(e) => {
          if (e.key === "ArrowDown") {
            e.preventDefault();
            setOpen(true);
          }
        }}
      >
        <span class="toolbar__name">
          {name}
          <Icon name="chev" class="icon--small" />
        </span>
        <span class="toolbar__subtitle">{subtitle}</span>
      </button>
      {open ? (
        <div ref={menu} id="project-menu" class="menu" role="menu" aria-label={`Project ${name}`} onKeyDown={onKeyDown}>
          {entries.map((entry, i) => {
            if (entry === "separator") return <div key={i} class="menu__separator" role="separator" />;
            if ("heading" in entry)
              return (
                <div key={i} class="menu__heading" role="presentation">
                  {entry.heading}
                </div>
              );
            const body = (
              <>
                <span class="menu__label">{entry.label}</span>
                {entry.checked ? <span class="menu__check" aria-hidden="true">✓</span> : null}
                {entry.kbd ? <kbd class="menu__kbd">{entry.kbd}</kbd> : null}
              </>
            );
            return entry.href ? (
              <a key={i} class="menu__item" role="menuitem" tabIndex={-1} href={entry.href} onClick={() => close(false)}>
                {body}
              </a>
            ) : (
              <button
                key={i}
                type="button"
                class="menu__item"
                role={entry.checked !== undefined ? "menuitemradio" : "menuitem"}
                aria-checked={entry.checked !== undefined ? entry.checked : undefined}
                tabIndex={-1}
                onClick={() => {
                  close(false);
                  entry.run?.();
                }}
              >
                {body}
              </button>
            );
          })}
        </div>
      ) : null}
    </div>
  );
}

/** Problems is the toolbar's lint glyph and count; it opens the Lint view (#/lint). */
function Problems() {
  const summary = lintSummary(app.lint.value);
  const glyph = summary.tone === "error" ? "error" : summary.tone === "warn" ? "warn" : "ok";
  return (
    <a
      class={`tb-btn problems problems--${summary.tone}`}
      href={hrefFor({ name: "lint" })}
      aria-label={summary.label}
      aria-current={route.value.name === "lint" ? "page" : undefined}
      title={summary.text}
    >
      <Icon name={glyph} />
      <span class="tb-btn__count">{summary.shown}</span>
    </a>
  );
}

/** About is the browser's About box: the app's icon, name, version and licence (the desktop app has the OS's). */
export function AboutDialog({ externalLinks }: { externalLinks: boolean }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const isOpen = aboutOpen.value;
  useEffect(() => {
    const d = dialog.current;
    if (!d) return;
    if (isOpen && !d.open) d.showModal();
    if (!isOpen && d.open) d.close();
  }, [isOpen]);
  return (
    <dialog ref={dialog} class="about" aria-labelledby="about-title" onClose={() => (aboutOpen.value = false)}>
      <img class="about__icon" src={ICON_URL} width={64} height={64} alt="" />
      <h2 id="about-title" class="about__name">
        Gantry
      </h2>
      <p class="about__version">Version {__APP_VERSION__}</p>
      <p class="about__line">{TAGLINE}</p>
      <p class="about__line about__fine">© 2026 C65 LLC · AGPL-3.0-only · No account, no server, no telemetry.</p>
      <p class="about__links">
        {externalLinks ? (
          <>
            <a href={DOCS}>Documentation</a>
            <a href={SOURCE}>Source code</a>
          </>
        ) : (
          <>
            <span>Documentation: {DOCS}</span>
            <span>Source code: {SOURCE}</span>
          </>
        )}
      </p>
      <form method="dialog" class="about__actions">
        <button type="submit" class="button button--primary">
          OK
        </button>
      </form>
    </dialog>
  );
}

/** setSlot is a ref callback that keeps a slot signal on its element. */
const setSlot = (slot: typeof sidebarSlot) => (el: HTMLElement | null) => {
  if (slot.value !== el) slot.value = el;
};
const sidebarRef = setSlot(sidebarSlot);
const inspectorRef = setSlot(inspectorSlot);

interface Props {
  /** The project's view, or null on the start screen. */
  children: ComponentChildren;
  inProject: boolean;
  externalLinks: boolean;
}

export function AppShell({ children, inProject, externalLinks }: Props) {
  inShell.value = true;
  const host = app.host.value;
  const r = route.value;
  const current = r.name;
  const shows = paneShows();
  const agentOffered = agentAvailable(host?.kind);
  // The Agent tab exists only where the agent is offered; elsewhere the pane is the inspector's alone.
  const tab = shows === "agent" && agentOffered ? "agent" : "inspector";
  const [narrow, setNarrow] = useState(isNarrowWindow);
  // The start screen's sidebar is its Recent list: on a wide window it shows
  // whether or not the project hid its navigator, and on a narrow one it is
  // shown and hidden from the toolbar, as a project's is.
  const sidebar = sidebarOpen.value || (!inProject && !narrow);
  // Crossing the narrow breakpoint hides the sidebar (it would cover the toolbar) or shows it again.
  useEffect(() => {
    if (typeof matchMedia !== "function") return;
    const query = matchMedia(NARROW_WINDOW);
    const change = () => {
      setNarrow(query.matches);
      sidebarOpen.value = !query.matches;
    };
    query.addEventListener("change", change);
    return () => query.removeEventListener("change", change);
  }, []);
  const classes = ["window", inProject ? "window--project" : "window--start", sidebar ? "" : "window--no-sidebar", inProject && shows ? "window--pane" : ""]
    .filter(Boolean)
    .join(" ");
  return (
    <div class={classes}>
      <a
        class="skip-link"
        href="#main"
        onClick={(e) => {
          // The hash is the router's: going to #main would leave the view. Focus the content instead.
          e.preventDefault();
          const main = document.getElementById("main");
          if (!main) return;
          if (!main.hasAttribute("tabindex")) main.setAttribute("tabindex", "-1");
          main.focus();
        }}
      >
        Skip to content
      </a>
      <aside class="sidebar" aria-label={inProject ? "Navigator" : "Recent projects"} hidden={!sidebar}>
        <div class="sidebar__top" data-tauri-drag-region>
          {inProject || narrow ? (
            <button type="button" class="tb-btn" aria-label="Hide sidebar" title="Hide sidebar" onClick={() => (sidebarOpen.value = false)}>
              <Icon name="sidebar" />
            </button>
          ) : null}
        </div>
        <div class="sidebar__slot" ref={sidebarRef} />
      </aside>
      <header class="window-toolbar" data-tauri-drag-region>
        {sidebar ? null : (
          <button type="button" class="tb-btn" aria-label="Show sidebar" title="Show sidebar" onClick={() => (sidebarOpen.value = true)}>
            <Icon name="sidebar" />
          </button>
        )}
        {inProject && host ? (
          <>
            <ProjectMenu name={host.name} subtitle={subtitleFor(r, host.kind === "readonly")} externalLinks={externalLinks} />
            <div class="toolbar__spacer" data-tauri-drag-region />
            <nav class="segmented view-switcher" aria-label="Project">
              {views.map((v) => (
                <a key={v.to} href={hrefFor({ name: v.to })} aria-current={v.match.includes(current) ? "page" : undefined}>
                  {v.label}
                </a>
              ))}
            </nav>
            <div class="toolbar__spacer" data-tauri-drag-region />
            {host instanceof ReadonlyHost ? <Pending host={host} /> : null}
            <Problems />
            <span class="toolbar__sep" aria-hidden="true" />
            {agentOffered ? (
              <button
                type="button"
                class="tb-btn agent-toggle"
                aria-label="Agent"
                title="Agent"
                aria-pressed={tab === "agent" && shows !== null}
                onClick={() => togglePane("agent")}
              >
                <Icon name="sparkle" />
              </button>
            ) : null}
            <button
              type="button"
              class="tb-btn"
              aria-label="Inspector"
              title="Inspector"
              aria-pressed={tab === "inspector" && shows !== null}
              onClick={() => togglePane("inspector")}
            >
              <Icon name="inspector" />
            </button>
          </>
        ) : null}
      </header>
      <div class="window-main">{children}</div>
      {inProject ? (
        <div class="pane" hidden={shows === null}>
          {agentOffered ? (
            <div class="pane__head">
              <div class="segmented segmented--small" role="tablist" aria-label="Right pane">
                {(["inspector", "agent"] as const).map((t) => (
                  <button
                    key={t}
                    type="button"
                    role="tab"
                    id={`pane-tab-${t}`}
                    aria-selected={tab === t}
                    aria-controls={`pane-${t}`}
                    tabIndex={tab === t ? 0 : -1}
                    onClick={() => {
                      paneOpen.value = true;
                      agentOpen.value = t === "agent";
                    }}
                  >
                    {t === "agent" ? "Agent" : "Inspector"}
                  </button>
                ))}
              </div>
            </div>
          ) : null}
          <div class="pane__body" id="pane-inspector" role={agentOffered ? "tabpanel" : undefined} aria-labelledby={agentOffered ? "pane-tab-inspector" : undefined} hidden={tab !== "inspector"}>
            <div class="pane__slot" ref={inspectorRef} />
            <p class="pane__empty">No selection</p>
          </div>
          {agentOffered ? (
            <div class="pane__body pane__body--agent" id="pane-agent" role="tabpanel" aria-labelledby="pane-tab-agent" hidden={tab !== "agent"}>
              <AgentPanel />
            </div>
          ) : null}
        </div>
      ) : null}
      <AboutDialog externalLinks={externalLinks} />
    </div>
  );
}
