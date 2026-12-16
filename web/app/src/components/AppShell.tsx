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
//
// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff; what differs between the apps
// is in shell-adapter.ts (the ShellHost of shell-host.ts).

import type { ComponentChildren } from "preact";
import "./studio.css";
import { useEffect, useRef, useState } from "preact/hooks";

import { agentAvailable, agentOpen } from "../agent/store.ts";
import { canOpenInPlace, restoreRecent } from "../host/fsaccess.ts";
import type { RecentEntry } from "../host/fsaccess.ts";
import { ReadonlyHost } from "../host/readonly.ts";
import { appCommands, followNativeMenu, projectMenuEntries } from "../menu-commands.ts";
import { hrefFor, route } from "../router.ts";
import { shellHost } from "../shell-adapter.ts";
import type { ShellMenuEntry, ShellRecent } from "../shell-host.ts";
import { aboutOpen, closeProject, inspectorSlot, isNarrowWindow, NARROW_WINDOW, paneOpen, paneShows, sidebarOpen, sidebarSlot, togglePane } from "../shell.ts";
import { app, openInPlace, openRecent } from "../store.ts";
import { AgentPanel } from "./AgentPanel.tsx";
import { Icon } from "./icons.tsx";
import { lintSummary } from "./lint-summary.ts";
import { StudioPalette, StudioTitlebar } from "./StudioChrome.tsx";
import { displayedInspector, shortcutFor, SUITE_APPS } from "../studio.ts";
import type { SuiteApp } from "../studio.ts";
import { Pending } from "./Pending.tsx";
import { inShell } from "./Slots.tsx";

/** isDesktop: the desktop app, whose native menus hold About, Help and the shortcuts. */
const isDesktop = () => shellHost.desktop() !== null;

type MenuEntry = ShellMenuEntry;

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
    const opener = shellHost.desktop();
    const shown = (list: { label: string; run: () => void; current: boolean }[]) => live && setRecent(list.slice(0, 6));
    if (opener) {
      opener
        .recents()
        .then((rs: ShellRecent[]) => shown(rs.map((r) => ({ label: r.name, run: () => void shellHost.openDesktopRecent(r.path), current: r.name === name }))))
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
  const cli = shellHost.cliSetup();
  const commands = appCommands();
  const fileCommands = projectMenuEntries(commands, "file", desktop);
  const projectCommands = projectMenuEntries(commands, "project", desktop);
  const entries: MenuEntry[] = [
    ...(fileCommands.length > 0 ? [...fileCommands, "separator" as const] : []),
    {
      label: "Open Folder…",
      kbd: desktop ? shellHost.openFolderKbd : undefined,
      run: () => {
        if (desktop) void shellHost.openDesktopFolder();
        else if (canOpenInPlace()) void openInPlace();
        else closeProject();
      },
    },
    ...(recent.length > 0 ? [{ heading: "Recent" }, ...recent.map((r) => ({ label: r.label, run: r.run, checked: r.current }))] : []),
    ...(projectCommands.length > 0 ? ["separator" as const, ...projectCommands] : []),
    ...(desktop && cli ? (["separator", { label: "Install Command Line Tools…", run: () => void cli.install().catch(() => undefined) }] as MenuEntry[]) : []),
    ...(desktop
      ? []
      : ([
          "separator",
          { label: `About ${shellHost.name}`, run: () => (aboutOpen.value = true) },
          externalLinks ? { label: "Documentation", href: shellHost.docs } : null,
          externalLinks ? { label: "Source Code (AGPL-3.0)", href: shellHost.source } : null,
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

/** Problems is the toolbar's lint glyph and count; it opens the app's lint view (ShellHost problems). */
function Problems({ studio }: { studio: boolean }) {
  const lint = lintSummary(app.lint.value);
  const summary = studio ? shellHost.studio?.status?.() ?? lint : lint;
  const glyph = summary.tone === "error" ? "error" : summary.tone === "warn" ? "warn" : "ok";
  const { to, isView } = shellHost.problems;
  return (
    <a
      class={`tb-btn problems problems--${summary.tone}`}
      href={hrefFor(to)}
      aria-label={summary.label}
      aria-current={isView && route.value.name === to.name ? "page" : undefined}
      title={summary.text}
    >
      <Icon name={glyph} />
      <span class="tb-btn__count">{studio ? summary.text : lint.shown}</span>
    </a>
  );
}

/** About is the browser's About box: the app's icon, name, version and licence (the desktop app has the OS's). */
export function AboutDialog({ externalLinks = true }: { externalLinks?: boolean }) {
  const { ExternalLink } = shellHost;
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
      <img class="about__icon" src={shellHost.iconUrl} width={64} height={64} alt="" />
      <h2 id="about-title" class="about__name">
        {shellHost.name}
      </h2>
      <p class="about__version">Version {__APP_VERSION__}</p>
      <p class="about__line">{shellHost.tagline}</p>
      <p class="about__line about__fine">© 2026 C65 LLC · AGPL-3.0-only · No account, no server, no telemetry.</p>
      <p class="about__links">
        <ExternalLink href={shellHost.docs} external={externalLinks}>
          Documentation
        </ExternalLink>
        <ExternalLink href={shellHost.source} external={externalLinks}>
          Source code
        </ExternalLink>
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
  /** False where a link would take the window away from the app: links show as text (ShellHost ExternalLink). */
  externalLinks?: boolean;
}

export function AppShell({ children, inProject, externalLinks = true }: Props) {
  inShell.value = true;
  // The desktop app's native menu shows the same commands as the project menu, kept in step.
  useEffect(() => {
    const menu = shellHost.nativeMenu;
    if (!menu) return;
    return followNativeMenu(menu, (err: unknown) => console.warn(`${shellHost.name} could not update the app's menu.`, err));
  }, []);
  const host = app.host.value;
  const r = route.value;
  const current = r.name;
  const studio = inProject ? shellHost.studio : undefined;
  const [presenting, setPresenting] = useState(false);
  const [searching, setSearching] = useState(false);
  const [sidebarChoice, setSidebarChoice] = useState<boolean | null>(null);
  const [inspectorChoice, setInspectorChoice] = useState<boolean | null>(null);
  const [inspectorContent, setInspectorContent] = useState(false);
  const slot = inspectorSlot.value;
  useEffect(() => {
    if (!studio || !slot) return;
    const update = () => setInspectorContent(slot.childElementCount > 0);
    const observer = new MutationObserver(update);
    observer.observe(slot, { childList: true });
    update();
    return () => observer.disconnect();
  }, [studio, slot]);
  useEffect(() => {
    setSidebarChoice(null);
    setInspectorChoice(null);
  }, [current, host]);
  const agentSelected = agentOpen.value && agentAvailable(host?.kind);
  const shows = studio
    ? displayedInspector(inspectorChoice, inspectorContent, agentSelected, presenting) ? (agentSelected ? "agent" : "inspector") : null
    : paneShows();
  const agentOffered = agentAvailable(host?.kind);
  // The Agent tab exists only where the agent is offered; elsewhere the pane is the inspector's alone.
  const tab = shows === "agent" && agentOffered ? "agent" : "inspector";
  const [narrow, setNarrow] = useState(isNarrowWindow);
  // The start screen's sidebar is its Recent list: on a wide window it shows
  // whether or not the project hid its navigator, and on a narrow one it is
  // shown and hidden from the toolbar, as a project's is.
  const sidebar = studio
    ? sidebarChoice ?? (sidebarOpen.value && !presenting && !studio.wideStage(r))
    : sidebarOpen.value || (!inProject && !narrow);
  function toggleStudioPane(tabName: "agent" | "inspector") {
    if (!studio) {
      togglePane(tabName);
    } else {
      setInspectorChoice(shows !== tabName);
      agentOpen.value = tabName === "agent" && shows !== "agent";
    }
  }
  function togglePresentation() {
    setPresenting(!presenting);
    setSidebarChoice(null);
    setInspectorChoice(null);
  }
  function switchApp(target: SuiteApp) {
    if (studio && target !== studio.app) studio.switchApp(target);
  }
  useEffect(() => {
    if (!studio) return;
    const keydown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.isComposing || event.repeat || searching) return;
      const action = shortcutFor(event, /Mac/.test(navigator.platform));
      if (!action) return;
      switch (action) {
        case "search": setSearching(true); break;
        case "presentation": togglePresentation(); break;
        case "sidebar": setSidebarChoice(!sidebar); break;
        case "inspector": toggleStudioPane("inspector"); break;
        case "agent":
          if (!agentOffered) return;
          toggleStudioPane("agent");
          break;
        case "back": history.back(); break;
        case "forward": history.forward(); break;
        case "filter": {
          const filter = document.querySelector<HTMLInputElement>(".sidebar input[type=search]");
          if (!filter) return;
          setSidebarChoice(true);
          requestAnimationFrame(() => filter.focus());
          break;
        }
        default: switchApp(action);
      }
      event.preventDefault();
    };
    window.addEventListener("keydown", keydown);
    return () => window.removeEventListener("keydown", keydown);
  }, [studio, sidebar, presenting, searching, shows, agentOffered]);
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
  const persistence = studio?.persistence();
  const classes = ["window", inProject ? "window--project" : "window--start", sidebar ? "" : "window--no-sidebar", inProject && shows ? "window--pane" : "",
    studio ? "window--studio" : "", studio && presenting ? "window--presenting" : ""]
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
      {studio ? (
        <StudioTitlebar studio={studio} sidebar={sidebar} presenting={presenting} toggleSidebar={() => setSidebarChoice(!sidebar)}
          togglePresentation={togglePresentation} openSearch={() => setSearching(true)} switchApp={switchApp} />
      ) : null}
      <aside class="sidebar" aria-label={inProject ? "Navigator" : "Recent projects"} hidden={!sidebar}>
        <div class="sidebar__top" data-tauri-drag-region>
          {!studio && (inProject || narrow) ? (
            <button type="button" class="tb-btn" aria-label="Hide sidebar" title="Hide sidebar" onClick={() => (sidebarOpen.value = false)}>
              <Icon name="sidebar" />
            </button>
          ) : null}
        </div>
        <div class="sidebar__slot" ref={sidebarRef} />
      </aside>
      <header class="window-toolbar" data-tauri-drag-region>
        {sidebar || studio ? null : (
          <button type="button" class="tb-btn" aria-label="Show sidebar" title="Show sidebar" onClick={() => (sidebarOpen.value = true)}>
            <Icon name="sidebar" />
          </button>
        )}
        {inProject && host ? (
          <>
            {persistence ? (
              <div class="studio-context">
                <ProjectMenu name={host.name} subtitle={shellHost.subtitle(r, host.kind === "readonly")} externalLinks={externalLinks} />
                <span class="studio-persistence" title={persistence.detail}>{persistence.label}</span>
              </div>
            ) : <ProjectMenu name={host.name} subtitle={shellHost.subtitle(r, host.kind === "readonly")} externalLinks={externalLinks} />}
            <div class="toolbar__spacer" data-tauri-drag-region />
            <nav class="segmented view-switcher" aria-label="Project">
              {shellHost.views.map((v) => (
                <a key={v.label} href={hrefFor(v.to)} aria-current={v.match.includes(current) ? "page" : undefined}>
                  {v.label}
                </a>
              ))}
            </nav>
            <div class="toolbar__spacer" data-tauri-drag-region />
            {host instanceof ReadonlyHost ? <Pending host={host} /> : null}
            <Problems studio={studio !== undefined} />
            <span class="toolbar__sep" aria-hidden="true" />
            {agentOffered ? (
              <button
                type="button"
                class="tb-btn agent-toggle"
                aria-label="Agent"
                title="Agent"
                aria-pressed={tab === "agent" && shows !== null}
                onClick={() => toggleStudioPane("agent")}
              >
                {studio ? "Agent" : <Icon name="sparkle" />}
              </button>
            ) : null}
            <button
              type="button"
              class="tb-btn"
              aria-label="Inspector"
              title="Inspector"
              aria-pressed={tab === "inspector" && shows !== null}
              onClick={() => toggleStudioPane("inspector")}
            >
              {studio ? "Inspector" : <Icon name="inspector" />}
            </button>
          </>
        ) : null}
      </header>
      <div class="window-main">{children}</div>
      {inProject ? (
        <div class="pane" hidden={shows === null}>
          {agentOffered && !studio ? (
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
          <div class="pane__body" id="pane-inspector" role={agentOffered && !studio ? "tabpanel" : undefined} aria-labelledby={agentOffered && !studio ? "pane-tab-inspector" : undefined} aria-label={studio ? "Inspector" : undefined} hidden={tab !== "inspector"}>
            <div class="pane__slot" ref={inspectorRef} />
            <p class="pane__empty">No selection</p>
          </div>
          {agentOffered ? (
            <div class="pane__body pane__body--agent" id="pane-agent" role={studio ? "region" : "tabpanel"} aria-labelledby={studio ? undefined : "pane-tab-agent"} aria-label={studio ? "Agent" : undefined} hidden={tab !== "agent"}>
              <AgentPanel />
            </div>
          ) : null}
        </div>
      ) : null}
      {studio && searching ? (
        <StudioPalette close={() => setSearching(false)} entries={[
          ...studio.entries(),
          { app: "suite", kind: "action", id: "presentation", label: presenting ? "Exit presentation" : "Present workspace", detail: "⇧⌘P", run: togglePresentation },
          { app: "suite", kind: "action", id: "open-project", label: "Open Folder…", detail: "⌘O", run: () => void shellHost.openDesktopFolder() },
          ...(Object.keys(SUITE_APPS) as SuiteApp[]).filter(target => target !== studio.app).map(target => ({
            app: "suite" as const, kind: "action" as const, id: "open-" + target, label: "Open " + SUITE_APPS[target], run: () => switchApp(target),
          })),
        ]} />
      ) : null}
      <AboutDialog externalLinks={externalLinks} />
    </div>
  );
}
