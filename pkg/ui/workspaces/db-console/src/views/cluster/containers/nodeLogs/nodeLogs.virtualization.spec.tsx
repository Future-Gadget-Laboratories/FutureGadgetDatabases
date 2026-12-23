// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0

// This spec pins the virtualization audit for the unpaginated SortedTable call
// sites in db-console. Node logs rows can span several lines (the message is a
// multi-line <pre>), so the node logs table must stay unvirtualized. Fixed-row
// height virtualization is only safe for single-line rows.

import * as fs from "fs";
import * as path from "path";
import React from "react";
import { mount } from "enzyme";
import Long from "long";
import { RouteComponentProps } from "react-router-dom";
import { SortedTable } from "@cockroachlabs/cluster-ui";

import * as protos from "src/js/protos";
import { nodeIDAttr } from "src/util/constants";
import { LogEntriesResponseMessage } from "src/util/api";
import { CachedDataReducerState } from "src/redux/cachedDataReducer";
import { Logs } from "./index";

const ENTRY_COUNT = 30;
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
  const location: RouteComponentProps["location"] = {
    pathname: "/nodes/1/logs",
    search: "",
    hash: "",
    state: undefined,
    key: "test",
  };
  const match = {
    params: { [nodeIDAttr]: "1" },
    isExact: true,
    path: "/nodes/:node_id/logs",
    url: "/nodes/1/logs",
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
  const routeProps = {
    match,
    location,
    history,
  } as unknown as RouteComponentProps;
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

describe("node logs SortedTable is not virtualized", () => {
  it("requests logs and nodes on mount", () => {
    const { wrapper, refreshLogs, refreshNodes } = mountLogs();
    expect(refreshNodes).toHaveBeenCalledTimes(1);
    expect(refreshLogs).toHaveBeenCalledTimes(1);
    wrapper.unmount();
  });

  it("renders every log row with no spacers and no fixed-height viewport", () => {
    const { wrapper } = mountLogs();
    expect(wrapper.find("tbody tr")).toHaveLength(ENTRY_COUNT);
    expect(wrapper.find("[data-virtual-spacer]")).toHaveLength(0);

    // Locate the SortedTable wrapper structurally: it is the direct parent of
    // the rendered <table>. CSS-module class names are hashed in the built
    // cluster-ui bundle, so they cannot be selected on here.
    const table = wrapper.find("table").hostNodes();
    expect(table).toHaveLength(1);
    const node = table.getDOMNode().parentElement as HTMLDivElement;
    expect(node.tagName).toBe("DIV");
    expect(node.querySelectorAll("tbody tr")).toHaveLength(ENTRY_COUNT);
    expect(node.hasAttribute("style")).toBe(false);
    expect(node.hasAttribute("tabindex")).toBe(false);
    wrapper.unmount();
  });

  it("renders each message in a pre, keeping multi-line messages intact", () => {
    const { wrapper } = mountLogs();
    const messages = wrapper.find("pre.logs-table__message").hostNodes();
    expect(messages).toHaveLength(ENTRY_COUNT);
    expect(messages.first().text()).toBe(MULTI_LINE_MESSAGE);
    expect(messages.first().text()).toContain("\n");
    wrapper.unmount();
  });

  it("does not pass the virtualized prop to SortedTable", () => {
    const { wrapper } = mountLogs();
    const table = wrapper.find(SortedTable);
    expect(table).toHaveLength(1);
    expect(table.prop("virtualized")).toBeFalsy();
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

describe("other unpaginated call sites do not pass virtualized (source audit)", () => {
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
    { name: "nodeLogs", file: "./index.tsx" },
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
