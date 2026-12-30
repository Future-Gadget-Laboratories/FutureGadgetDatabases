// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0

// This spec pins the virtualization audit for the unpaginated SortedTable call
// sites in db-console. Node logs adopted variable-height virtualization, since
// its messages are multi-line and fixed-row heights would be wrong. Events,
// cluster settings and statement diagnostics history remain unvirtualized.
//
// The events and cluster settings views are rendered and their actual
// SortedTable props and DOM are inspected. The statement diagnostics history
// view is not exported, so it is covered by a narrower source check on its
// opening JSX tag only.

import * as fs from "fs";
import * as path from "path";
import React from "react";
import { mount, ReactWrapper } from "enzyme";
import Long from "long";
import { RouteComponentProps } from "react-router-dom";
import { api as clusterUiApi, SortedTable } from "@cockroachlabs/cluster-ui";

import * as protos from "src/js/protos";
import { nodeIDAttr } from "src/util/constants";
import { LogEntriesResponseMessage } from "src/util/api";
import { CachedDataReducerState } from "src/redux/cachedDataReducer";
import { Logs } from "./index";
import { EventPageUnconnected } from "../events";
import { Settings } from "../../../reports/containers/settings";

const ENTRY_COUNT = 30;
const EVENT_COUNT = 30;
const PUBLIC_SETTING_COUNT = 20;
const RESERVED_SETTING_COUNT = 20;
const MULTI_LINE_MESSAGE =
  "panic: runtime error: index out of range\n" +
  "goroutine 1 [running]:\n" +
  "main.main()\n" +
  "\t/src/main.go:10 +0x1d";

function makeEntries(count: number): protos.cockroach.util.log.IEntry[] {
  return Array.from({ length: count }, (_, i) => ({
    time: Long.fromNumber((1700000000 + i) * 1e9),
    severity: protos.cockroach.util.log.Severity.INFO,
    file: "server.go",
    line: Long.fromNumber(i + 1),
    // The first entry is multi-line, so the <pre> case is represented.
    message: i === 0 ? MULTI_LINE_MESSAGE : `single line message ${i}`,
  }));
}

function makeRouteProps(
  pathname: string,
  params: Record<string, string>,
): RouteComponentProps {
  const location: RouteComponentProps["location"] = {
    pathname,
    search: "",
    hash: "",
    state: undefined,
    key: "test",
  };
  const match = {
    params,
    isExact: true,
    path: pathname,
    url: pathname,
  };
  const history = {
    length: 1,
    action: "POP",
    location,
    push: jest.fn(),
    replace: jest.fn(),
    go: jest.fn(),
    goBack: jest.fn(),
    goForward: jest.fn(),
    listen: jest.fn(),
    block: jest.fn(),
    createHref: jest.fn(),
  };
  return { match, location, history } as unknown as RouteComponentProps;
}

function mountLogs(count = ENTRY_COUNT) {
  const refreshLogs = jest.fn();
  const refreshNodes = jest.fn();
  const logs: CachedDataReducerState<LogEntriesResponseMessage> = {
    data: new protos.cockroach.server.serverpb.LogEntriesResponse({
      entries: makeEntries(count),
    }),
    inFlight: false,
    valid: true,
    lastError: null,
    unauthorized: false,
  };
  const routeProps = makeRouteProps("/nodes/1/logs", {
    [nodeIDAttr]: "1",
  });
  const wrapper = mount(
    <Logs
      logs={logs}
      currentNode={null}
      refreshLogs={refreshLogs}
      refreshNodes={refreshNodes}
      {...routeProps}
    />,
  );
  return { wrapper, refreshLogs, refreshNodes };
}

function makeEvents(count: number): clusterUiApi.EventsResponse {
  return Array.from({ length: count }, (_, i) => ({
    timestamp: new Date(Date.UTC(2026, 0, 1, 0, i)).toISOString(),
    eventType: "create_database",
    reportingID: "1",
    info: JSON.stringify({
      Timestamp: 1767225600000000000 + i,
      EventType: "create_database",
      NodeID: 1,
      DatabaseName: `db_${i}`,
    }),
    uniqueID: `event-${i}`,
  }));
}

function mountEvents(count = EVENT_COUNT) {
  const wrapper = mount(
    <EventPageUnconnected
      events={makeEvents(count)}
      eventsValid={true}
      refreshEvents={jest.fn()}
      sortSetting={{ ascending: false, columnTitle: "timestamp" }}
      setSort={jest.fn()}
      lastError={null}
      maxSizeApiReached={false}
      timezone="UTC"
    />,
  );
  return { wrapper };
}

function makeSettings(): protos.cockroach.server.serverpb.SettingsResponse {
  const keyValues: {
    [key: string]: protos.cockroach.server.serverpb.SettingsResponse.IValue;
  } = {};
  for (let i = 0; i < PUBLIC_SETTING_COUNT; i++) {
    keyValues[`public.setting.${i}`] = {
      value: `${i}`,
      type: "string",
      description: `public setting ${i}`,
      public: true,
    };
  }
  for (let i = 0; i < RESERVED_SETTING_COUNT; i++) {
    // public is omitted for reserved settings, matching the API response.
    // Settings filters reserved rows with `public === undefined`.
    keyValues[`reserved.setting.${i}`] = {
      value: `${i}`,
      type: "string",
      description: `reserved setting ${i}`,
    };
  }
  return new protos.cockroach.server.serverpb.SettingsResponse({
    key_values: keyValues,
  });
}

type SettingsCache =
  CachedDataReducerState<protos.cockroach.server.serverpb.SettingsResponse>;

function mountSettings() {
  const refreshSettings = jest.fn();
  const settings: SettingsCache = {
    data: makeSettings(),
    inFlight: false,
    valid: true,
    lastError: null,
    unauthorized: false,
  };
  const routeProps = makeRouteProps("/debug/settings", {});
  const wrapper = mount(
    <Settings
      settings={settings}
      refreshSettings={refreshSettings}
      {...routeProps}
    />,
  );
  return { wrapper, refreshSettings };
}

// True for a SortedTable itself or any subclass of it. Events uses the
// unexported EventSortedTable subclass, so an exact-constructor find would miss
// it.
function isSortedTableType(type: unknown): boolean {
  return (
    type === SortedTable ||
    (typeof type === "function" && type.prototype instanceof SortedTable)
  );
}

function findSortedTables(wrapper: ReactWrapper): ReactWrapper {
  return wrapper.findWhere(node => isSortedTableType(node.type()));
}

// Asserts on one rendered SortedTable: its props, its rendered rows, the
// absence of virtual spacers, and the DOM wrapper around its <table>.
function expectUnvirtualizedSortedTable(
  table: ReactWrapper,
  expectedRows: number,
) {
  expect(table.prop("virtualized")).toBeFalsy();
  expect(table.prop<unknown[]>("data")).toHaveLength(expectedRows);

  expect(table.find("[data-virtual-spacer]").hostNodes()).toHaveLength(0);

  const domTable = table.find("table").hostNodes();
  expect(domTable).toHaveLength(1);
  expect(domTable.find("tbody tr")).toHaveLength(expectedRows);

  // Locate the SortedTable wrapper structurally: it is the direct parent of
  // the rendered <table>. CSS-module class names are hashed in the built
  // cluster-ui bundle, so they cannot be selected on here.
  const parent = domTable.getDOMNode<HTMLElement>().parentElement;
  expect(parent?.tagName).toBe("DIV");
  expect(parent?.querySelectorAll("tbody tr")).toHaveLength(expectedRows);
  expect(parent?.hasAttribute("style")).toBe(false);
  expect(parent?.hasAttribute("tabindex")).toBe(false);
}

// Returns the source text of every JSX opening tag for `name`, from `<name` to
// its closing ">" at brace depth 0. Braces are tracked so that JSX nested in an
// attribute value (for example renderNoResult={<EmptyTable ... />}) does not
// end the tag early. Quotes are only tracked at depth 0, where attribute string
// values live.
function jsxOpeningTags(source: string, name: string): string[] {
  const tags: string[] = [];
  let from = 0;
  for (;;) {
    const start = source.indexOf(`<${name}`, from);
    if (start < 0) {
      return tags;
    }
    // Skip longer identifiers that merely share the prefix.
    const next = source.charAt(start + name.length + 1);
    if (!/[\s/>]/.test(next)) {
      from = start + 1;
      continue;
    }
    let depth = 0;
    let quote: string | null = null;
    let end = -1;
    for (let i = start; i < source.length && end < 0; i++) {
      const c = source.charAt(i);
      if (quote !== null) {
        if (c === quote) {
          quote = null;
        }
      } else if (depth === 0 && (c === '"' || c === "'")) {
        quote = c;
      } else if (c === "{") {
        depth++;
      } else if (c === "}") {
        depth--;
      } else if (c === ">" && depth === 0) {
        end = i + 1;
      }
    }
    if (end < 0) {
      throw new Error(`unterminated <${name} opening tag`);
    }
    tags.push(source.slice(start, end));
    from = end;
  }
}

describe("node logs SortedTable uses variable-height virtualization", () => {
  it("requests logs and nodes on mount", () => {
    const { wrapper, refreshLogs, refreshNodes } = mountLogs();
    expect(refreshNodes).toHaveBeenCalledTimes(1);
    expect(refreshLogs).toHaveBeenCalledTimes(1);
    wrapper.unmount();
  });

  it("passes virtualized and virtualizedVariableHeight to SortedTable", () => {
    const { wrapper } = mountLogs();
    const table = wrapper.find(SortedTable);
    expect(table).toHaveLength(1);
    expect(table.prop("virtualized")).toBe(true);
    expect(table.prop("virtualizedVariableHeight")).toBe(true);
    wrapper.unmount();
  });

  it("renders a window of rows with an after spacer when entries exceed the viewport", () => {
    const { wrapper } = mountLogs();
    // Rows are rendered only for the window; the rest is covered by spacers.
    const renderedRows = wrapper
      .find("tbody tr")
      .hostNodes()
      .not("[data-virtual-spacer]");
    expect(renderedRows.length).toBeGreaterThan(0);
    expect(renderedRows.length).toBeLessThan(ENTRY_COUNT);
    // The window starts at the top, so only the after spacer exists.
    const before = wrapper.find('[data-virtual-spacer="before"]').hostNodes();
    const after = wrapper.find('[data-virtual-spacer="after"]').hostNodes();
    expect(before).toHaveLength(0);
    expect(after).toHaveLength(1);

    // Locate the SortedTable viewport structurally: it is the direct parent of
    // the rendered <table>. CSS-module class names are hashed in the built
    // cluster-ui bundle, so they cannot be selected on here.
    const table = wrapper.find("table").hostNodes();
    expect(table).toHaveLength(1);
    const node = table.getDOMNode().parentElement as HTMLDivElement;
    expect(node.tagName).toBe("DIV");
    expect(node.style.height).toBe("600px");
    expect(node.getAttribute("tabindex")).toBe("0");
    wrapper.unmount();
  });

  it("renders each rendered message in a pre, keeping multi-line messages intact", () => {
    const { wrapper } = mountLogs();
    const renderedRows = wrapper
      .find("tbody tr")
      .hostNodes()
      .not("[data-virtual-spacer]");
    // The first entry is always in the first window, so its multi-line
    // message is rendered.
    const messages = wrapper.find("pre.logs-table__message").hostNodes();
    expect(messages).toHaveLength(renderedRows.length);
    expect(messages.first().text()).toBe(MULTI_LINE_MESSAGE);
    expect(messages.first().text()).toContain("\n");
    wrapper.unmount();
  });
});

describe("events SortedTable is not virtualized (render)", () => {
  it("renders every event row unvirtualized", () => {
    const { wrapper } = mountEvents();
    const tables = findSortedTables(wrapper);
    expect(tables).toHaveLength(1);
    tables.forEach(table => expectUnvirtualizedSortedTable(table, EVENT_COUNT));
    wrapper.unmount();
  });
});

describe("cluster settings SortedTables are not virtualized (render)", () => {
  it("renders both the public and reserved tables unvirtualized", () => {
    const { wrapper } = mountSettings();
    const tables = findSortedTables(wrapper);
    // Public table first, then reserved, in render order.
    const expectedRows = [PUBLIC_SETTING_COUNT, RESERVED_SETTING_COUNT];
    expect(tables).toHaveLength(expectedRows.length);
    tables.forEach((table, i) =>
      expectUnvirtualizedSortedTable(table, expectedRows[i]),
    );
    wrapper.unmount();
  });
});

describe("virtualization contract used by the audit (positive control)", () => {
  it("virtualizes rows, adds spacers and fixes the viewport height when enabled", () => {
    const rows = Array.from({ length: 100 }, (_, i) => i);
    const columns = [
      {
        name: "value",
        title: "Value",
        cell: (n: number) => String(n),
        sort: (n: number) => n,
      },
    ];
    const wrapper = mount(
      <SortedTable
        data={rows}
        columns={columns}
        virtualized
        virtualizedHeight={100}
        virtualizedRowHeight={20}
        virtualizedOverscan={2}
      />,
    );
    const renderedRows = wrapper.find("tbody tr").not("[data-virtual-spacer]");
    expect(renderedRows.length).toBeGreaterThan(0);
    expect(renderedRows.length).toBeLessThan(rows.length);
    const after = wrapper.find('[data-virtual-spacer="after"]').hostNodes();
    expect(after).toHaveLength(1);

    // Same structural lookup as above: the viewport is the <table>'s parent.
    const table = wrapper.find("table").hostNodes();
    expect(table).toHaveLength(1);
    const node = table.getDOMNode().parentElement as HTMLDivElement;
    expect(node.tagName).toBe("DIV");
    expect(node.style.height).toBe("100px");
    expect(node.getAttribute("tabindex")).toBe("0");
    wrapper.unmount();
  });
});

describe("statement diagnostics history is not virtualized (source)", () => {
  // The view class is not exported, so it cannot be rendered here. Check only
  // the opening JSX tag of its SortedTable subclass usage.
  const sourcePath = path.resolve(
    __dirname,
    "../../../reports/containers/statementDiagnosticsHistory/index.tsx",
  );

  it("the SortedTable subclass opening tag has no virtualized prop or spread", () => {
    expect(fs.existsSync(sourcePath)).toBe(true);
    const source = fs.readFileSync(sourcePath, "utf8");
    const tags = jsxOpeningTags(source, "StatementDiagnosticsHistoryTable");
    expect(tags.length).toBeGreaterThan(0);
    tags.forEach(tag => {
      expect(tag).not.toMatch(/virtualized/);
      expect(tag).not.toMatch(/\{\s*\.\.\./);
    });
  });
});

describe("other unpaginated call sites do not reference virtualized (secondary source audit)", () => {
  const auditedSources = [
    { name: "events", file: "../events/index.tsx" },
    {
      name: "settings",
      file: "../../../reports/containers/settings/index.tsx",
    },
    {
      name: "statementDiagnosticsHistory",
      file: "../../../reports/containers/statementDiagnosticsHistory/index.tsx",
    },
  ];

  auditedSources.forEach(({ name, file }) => {
    it(`${name} does not reference virtualized`, () => {
      const absolutePath = path.resolve(__dirname, file);
      // A missing source must fail, not skip: under Bazel a missing runfile
      // would otherwise hide a regression.
      expect(fs.existsSync(absolutePath)).toBe(true);
      expect(fs.readFileSync(absolutePath, "utf8")).not.toMatch(/virtualized/);
    });
  });
});
