// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

jest.mock("src/views/sqlActivity/sqlActivityPage", () => ({
  __esModule: true,
  default: () => <div data-testid="sqlActivityPage" />,
}));
jest.mock("src/views/statements/statementDetails", () => ({
  __esModule: true,
  default: () => <div data-testid="statementDetails" />,
}));
jest.mock("src/views/cluster/containers/nodeGraphs", () => ({
  __esModule: true,
  default: () => <div data-testid="nodeGraphs" />,
}));
jest.mock("src/views/tracez_v2/snapshotRoutes", () => ({
  __esModule: true,
  SnapshotRouter: () => <div data-testid="SnapshotRouter" />,
}));

import React, { Suspense } from "react";
import { render, screen } from "@testing-library/react";
import {
  NodeGraphs,
  RouteLoading,
  SnapshotRouter,
  SQLActivityPage,
  StatementDetails,
} from "./lazyRoutes";

test.each([
  ["SQL activity", SQLActivityPage, "sqlActivityPage"],
  ["statement details", StatementDetails, "statementDetails"],
  ["node graphs", NodeGraphs, "nodeGraphs"],
  ["snapshot router", SnapshotRouter, "SnapshotRouter"],
])("loads %s after displaying a fallback", async (_name, View, testId) => {
  const Component = View as React.ElementType;
  render(
    <Suspense fallback={<RouteLoading />}>
      <Component />
    </Suspense>,
  );
  expect(screen.getByRole("status").textContent).toBe("Loading...");
  expect(await screen.findByTestId(testId as string)).toBeTruthy();
});
