// Copyright 2021 The Cockroach Authors.
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

import { AxisDomain, ComputeByteAxisDomain } from "@cockroachlabs/cluster-ui";
import uPlot from "uplot";
import * as protos from "src/js/protos";
import { configureUPlotLineChart } from "src/views/cluster/util/graphs";

type AxisElement = Parameters<typeof configureUPlotLineChart>[1];

// uPlot types hooks as either a single hook or a list of hooks.
const firstHook = <T>(hook: T | T[] | undefined): T =>
  Array.isArray(hook) ? hook[0] : (hook as T);

describe("ComputeByteAxisDomain", () => {
  it("should compute an IEC-based domain", () => {
    const domain = ComputeByteAxisDomain([0, 1000000]);
    expect(domain.ticks).toEqual([256000, 512000, 768000]);
    expect(domain.tickFormat(256000)).toBe("250");
    expect(domain.guideFormat(256000)).toBe("250.00 KiB");
    expect(domain.label).toBe("KiB");
  });
  // This test is here to demonstrate some of the issues that arise
  // when reusing a tick formatter with different ranges of data than
  // it was created with
  it("will produce odd data when extent changes but same tickformat is used", () => {
    const originalDomain = ComputeByteAxisDomain([0, 1000000]);
    expect(originalDomain.ticks).toEqual([256000, 512000, 768000]);
    expect(originalDomain.tickFormat(256000)).toBe("250");
    expect(originalDomain.guideFormat(256000)).toBe("250.00 KiB");
    expect(originalDomain.label).toBe("KiB");

    const newDomain = ComputeByteAxisDomain([0, 1000000000]);
    expect(newDomain.ticks).toEqual([262144000, 524288000, 786432000]);
    expect(newDomain.tickFormat(262144000)).toBe("250");
    expect(newDomain.guideFormat(262144000)).toBe("250.00 MiB");
    expect(newDomain.label).toBe("MiB");
    // Now trying new domain with old ticks
    // The `m` in this case is "milli" meaning `10^-3`
    // see: https://github.com/d3/d3-format#locale_formatPrefix
    expect(newDomain.tickFormat(256000)).toBe("0.2441");
    expect(newDomain.guideFormat(256000)).toBe("0.24 MiB");
  });
});

describe("configureUPlotLineChart chart sizing", () => {
  let width: number;
  let container: HTMLDivElement;

  const domain = {
    extent: [0, 1],
    ticks: [],
    label: "",
    tickFormat: (v: number) => `${v}`,
    guideFormat: (v: number) => `${v}`,
  } as unknown as AxisDomain;

  const buildOpts = () =>
    configureUPlotLineChart(
      [],
      { props: { label: "queries" } } as unknown as AxisElement,
      new protos.cockroach.ts.tspb.TimeSeriesQueryResponse(),
      jest.fn(),
      () => domain,
      () => domain,
    );

  // responsiveWidthPlugin is added after the hover tooltip plugin.
  const sizingPlugin = () => {
    const { plugins } = buildOpts();
    return plugins[plugins.length - 1];
  };

  const fakePlot = () =>
    ({
      root: { parentElement: container },
      setSize: jest.fn(),
    } as unknown as uPlot & { setSize: jest.Mock });

  beforeEach(() => {
    width = 640;
    container = document.createElement("div");
    jest
      .spyOn(container, "getBoundingClientRect")
      .mockImplementation(() => ({ width, height: 300 } as DOMRect));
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
    firstHook(sizingPlugin().hooks.ready)(plot as unknown as uPlot);

    expect(plot.setSize).toHaveBeenCalledWith({ width: 640, height: 300 });
  });

  it("resizes the chart when the container resizes", () => {
    const plot = fakePlot();
    firstHook(sizingPlugin().hooks.ready)(plot as unknown as uPlot);

    width = 800;
    window.dispatchEvent(new Event("resize"));

    expect(plot.setSize).toHaveBeenLastCalledWith({ width: 800, height: 300 });
  });

  it("stops resizing the chart once it is destroyed", () => {
    const plot = fakePlot();
    const plugin = sizingPlugin();
    firstHook(plugin.hooks.ready)(plot as unknown as uPlot);
    firstHook(plugin.hooks.destroy)(plot as unknown as uPlot);

    width = 800;
    window.dispatchEvent(new Event("resize"));

    expect(plot.setSize).toHaveBeenCalledTimes(1);
  });

  it("does not size the chart while its container has no width", () => {
    width = 0;
    const plot = fakePlot();
    firstHook(sizingPlugin().hooks.ready)(plot as unknown as uPlot);

    expect(plot.setSize).not.toHaveBeenCalled();
  });
});
