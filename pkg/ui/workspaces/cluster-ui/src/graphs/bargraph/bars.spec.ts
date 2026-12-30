// Copyright 2026 The Cockroach Authors.
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

import uPlot, { Options } from "uplot";
import { AxisDomain, AxisUnits } from "../utils/domain";
import { getBarChartOpts } from "./bars";

type Rect = { width: number; height: number };

// uPlot types hooks as either a single hook or a list of hooks.
const firstHook = <T>(hook: T | T[] | undefined): T =>
  Array.isArray(hook) ? hook[0] : (hook as T);

const axisDomain = {
  extent: [0, 1],
  ticks: [],
  label: "",
  tickFormat: (v: number) => `${v}`,
  guideFormat: (v: number) => `${v}`,
} as unknown as AxisDomain;

const buildOpts = (extra: Partial<Options> = {}): Options =>
  getBarChartOpts(
    { series: [{}], ...extra },
    axisDomain,
    axisDomain,
    AxisUnits.Count,
    undefined,
    "UTC",
  );

describe("getBarChartOpts chart sizing", () => {
  let rect: Rect;
  let container: HTMLDivElement;

  const fakePlot = () =>
    ({
      root: { parentElement: container },
      setSize: jest.fn(),
    } as unknown as uPlot & { setSize: jest.Mock });

  // responsiveWidthPlugin is added after the tooltip plugin.
  const sizingPlugin = (opts: Options) => opts.plugins[opts.plugins.length - 1];

  beforeEach(() => {
    rect = { width: 640, height: 300 };
    container = document.createElement("div");
    jest
      .spyOn(container, "getBoundingClientRect")
      .mockImplementation(() => rect as DOMRect);
    jest.spyOn(window, "requestAnimationFrame").mockImplementation(callback => {
      callback(0);
      return 0;
    });
    jest
      .spyOn(window, "cancelAnimationFrame")
      .mockImplementation(() => undefined);
  });

  afterEach(() => {
    jest.restoreAllMocks();
  });

  it("sizes the chart to its container when it is ready", () => {
    const plot = fakePlot();
    const plugin = sizingPlugin(buildOpts());

    firstHook(plugin.hooks.ready)(plot as unknown as uPlot);

    expect(plot.setSize).toHaveBeenCalledWith({ width: 640, height: 300 });
  });

  it("resizes the chart when the container resizes", () => {
    const plot = fakePlot();
    const plugin = sizingPlugin(buildOpts());
    firstHook(plugin.hooks.ready)(plot as unknown as uPlot);

    rect = { width: 800, height: 300 };
    window.dispatchEvent(new Event("resize"));

    expect(plot.setSize).toHaveBeenLastCalledWith({ width: 800, height: 300 });
  });

  it("keeps the height the chart was built with", () => {
    const plot = fakePlot();
    const plugin = sizingPlugin(buildOpts({ height: 200 }));

    firstHook(plugin.hooks.ready)(plot as unknown as uPlot);

    expect(plot.setSize).toHaveBeenCalledWith({ width: 640, height: 200 });
  });

  it("stops resizing the chart once it is destroyed", () => {
    const plot = fakePlot();
    const plugin = sizingPlugin(buildOpts());
    firstHook(plugin.hooks.ready)(plot as unknown as uPlot);
    firstHook(plugin.hooks.destroy)(plot as unknown as uPlot);

    rect = { width: 800, height: 300 };
    window.dispatchEvent(new Event("resize"));

    expect(plot.setSize).toHaveBeenCalledTimes(1);
  });

  it("does not size the chart while its container has no width", () => {
    rect = { width: 0, height: 0 };
    const plot = fakePlot();
    const plugin = sizingPlugin(buildOpts());

    firstHook(plugin.hooks.ready)(plot as unknown as uPlot);

    expect(plot.setSize).not.toHaveBeenCalled();
  });
});
