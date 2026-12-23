// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

export const loadSQLActivityPage = () =>
  import(
    /* webpackChunkName: "sql-activity" */ "src/views/sqlActivity/sqlActivityPage"
  );
export const loadStatementDetails = () =>
  import(
    /* webpackChunkName: "statement-details" */ "src/views/statements/statementDetails"
  );
export const loadNodeGraphs = () =>
  import(
    /* webpackChunkName: "node-graphs" */ "src/views/cluster/containers/nodeGraphs"
  );
export const loadSnapshotRouter = () =>
  import(
    /* webpackChunkName: "snapshot-router" */ "src/views/tracez_v2/snapshotRoutes"
  ).then(module => ({ default: module.SnapshotRouter }));
