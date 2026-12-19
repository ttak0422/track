import { RailTip } from "./RailTip";
import { useRef } from "react";
import { Link, Outlet, useRouterState } from "@tanstack/react-router";
import { GraphPanel } from "./GraphPanel";
import { HierarchyMenu } from "./HierarchyMenu";
import { BrandMark } from "./Logo";
import { MobileDock } from "./MobileDock";
import { FloatingLayer } from "./preview/FloatingLayer";
import { FloatingProvider } from "./preview/floatingStore";
import { SidebarSearch } from "./SidebarSearch";
import { SidebarHistory } from "./SidebarHistory";
import { TabBar } from "./tabs/TabBar";
import { TabsProvider } from "./tabs/tabsStore";
import { ThemeMenu } from "./ThemeMenu";
import { useSiteQuery } from "../queries";
import { START_PAGE_ID } from "../runtime";
import { SearchProvider } from "../searchState";
import { CalendarPreferencesProvider } from "../calendarPreferences";
import { IconAffiliate, IconCalendar, RailIcon } from "./icons";

export function Shell() {
  return (
    <SearchProvider>
      <FloatingProvider>
        <TabsProvider>
          <CalendarPreferencesProvider>
            <ShellView />
          </CalendarPreferencesProvider>
        </TabsProvider>
      </FloatingProvider>
    </SearchProvider>
  );
}

function ShellView() {
  const pathname = useRouterState({ select: (state) => state.location.pathname });
  // Normalize a trailing slash: the prerendered static site serves routes as directories (/graph/).
  const path = pathname.replace(/\/$/, "") || "/";
  const isHome = path === "/";
  const isGraph = path === "/graph";
  const isCalendar = path === "/calendar";
  // Note pages carry their own always-on local graph in the aside; the static "/" renders the
  // start note, so it counts as one too — but only when a start page exists (without one, static
  // "/" is the empty state, which should keep the floating graph launcher).
  const isNote = /^\/notes\/[^/]+$/.test(path) || (isHome && START_PAGE_ID !== "");

  // A published site opts into the calendar explicitly (`track export-site --calendar`): reference
  // sites (help docs) skip it, activity-shaped ones (a blog over a vault) include it.
  const site = useSiteQuery();
  const showCalendar = site.data?.calendar === true;

  return (
    <main className="workspace">
      <aside className="sidebar">
        <nav className="activity-rail" aria-label="Workspace views">
          <div className="rail-scroll">
            <RailTip label="Start page">
              <Link className="rail-button rail-brand" to="/" aria-label={"Start page"}>
                <BrandMark icon={site.data?.icon} className="rail-mark" />
              </Link>
            </RailTip>
            <SidebarSearch />
            <SidebarHistory />
            {showCalendar && (
              <RailTip label="Calendar">
                <Link className="rail-button" to="/calendar" aria-label="Calendar">
                  <RailIcon Icon={IconCalendar} />
                </Link>
              </RailTip>
            )}
            {/* The deliberate "up" tree, beside the link graph it is a hand-drawn path through. */}
            <HierarchyMenu />
            <RailTip label="Full graph">
              <Link className="rail-button" to="/graph" aria-label="Full graph">
                <RailIcon Icon={IconAffiliate} />
              </Link>
            </RailTip>
          </div>
          {/* Settings is outside the scrolling group so it stays reachable on a short window. */}
          <ThemeMenu />
        </nav>
      </aside>
      <div className="reader-pane">
        <TabBar />
        <section className="reader">
          <Outlet />
        </section>
      </div>
      {/* The floating launcher serves the views without a graph of their own (day, tags, search);
            note pages show the local graph in their aside instead. */}
      {isGraph || isCalendar || isNote ? null : <GraphPanel />}
      <FloatingLayer />
      <MobileDock />
    </main>
  );
}
