// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

export function loadSQLActivityPage(): Promise<
  typeof import("src/views/sqlActivity/sqlActivityPage")
>;
export function loadStatementDetails(): Promise<
  typeof import("src/views/statements/statementDetails")
>;
export function loadNodeGraphs(): Promise<
  typeof import("src/views/cluster/containers/nodeGraphs")
>;
export function loadSnapshotRouter(): Promise<{
  default: typeof import("src/views/tracez_v2/snapshotRoutes").SnapshotRouter;
}>;
