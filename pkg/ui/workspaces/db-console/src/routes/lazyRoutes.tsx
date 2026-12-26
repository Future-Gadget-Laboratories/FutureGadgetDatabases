// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

import React from "react";
import {
  loadNodeGraphs,
  loadSnapshotRouter,
  loadSQLActivityPage,
  loadStatementDetails,
} from "./lazyRouteLoaders";

export const SQLActivityPage = React.lazy(loadSQLActivityPage);
export const StatementDetails = React.lazy(loadStatementDetails);
export const NodeGraphs = React.lazy(loadNodeGraphs);
export const SnapshotRouter = React.lazy(loadSnapshotRouter);

export const RouteLoading = () => <div role="status">Loading...</div>;
