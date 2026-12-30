// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at http://www.apache.org/licenses/LICENSE-2.0

import React from "react";
import { mount } from "enzyme";
import { SortedTable, ColumnDescriptor } from "./sortedtable";
import { TableRow } from "./tableRow";

const columns: ColumnDescriptor<number>[] = [
  { name: "value", title: "Value", cell: n => String(n), sort: n => n },
];
const data = (count: number): number[] =>
  Array.from({ length: count }, (_, i) => i);
class NumberTable extends SortedTable<number> {}

function table(
  rows: number[],
  props: Partial<React.ComponentProps<typeof NumberTable>> = {},
) {
  return mount(<NumberTable data={rows} columns={columns} {...props} />);
}

function scroll(wrapper: ReturnType<typeof table>, top: number) {
  const viewport = wrapper.find(".cl-table-wrapper");
  (viewport.getDOMNode() as HTMLDivElement).scrollTop = top;
  viewport.simulate("scroll");
  wrapper.update();
}

// Mocks layout for body rows. jsdom has no layout, so every row reports the
// height returned for its data-virtual-index. Calling it again replaces the mock.
function mockRowHeights(heightOf: (index: number) => number): void {
  jest
    .spyOn(HTMLElement.prototype, "getBoundingClientRect")
    .mockImplementation(function (this: HTMLElement) {
      const index = this.getAttribute("data-virtual-index");
      const height = index === null ? 0 : heightOf(Number(index));
      return { height } as DOMRect;
    });
}

function renderedIndices(wrapper: ReturnType<typeof table>): number[] {
  return Array.from(
    wrapper.getDOMNode().querySelectorAll("tr[data-virtual-index]"),
  ).map(row => Number(row.getAttribute("data-virtual-index")));
}

function spacerHeight(
  wrapper: ReturnType<typeof table>,
  key: "before" | "after",
): string | null {
  const cell = wrapper
    .getDOMNode()
    .querySelector<HTMLTableCellElement>(`[data-virtual-spacer="${key}"] td`);
  return cell ? cell.style.height : null;
}

// Minimal ResizeObserver stand-in. Tests call the captured callback to play the
// role of the browser noticing a size change.
class MockResizeObserver {
  static instances: MockResizeObserver[] = [];
  observed: Element[] = [];
  disconnected = false;
  constructor(readonly callback: () => void) {
    MockResizeObserver.instances.push(this);
  }
  observe(element: Element): void {
    this.observed.push(element);
  }
  unobserve(): void {
    // No-op: these tests never need to stop observing a single element.
  }
  disconnect(): void {
    this.disconnected = true;
  }
}

describe("SortedTable variable-height virtualization", () => {
  // With 20px estimates, a 100px viewport and overscan 2, the first window
  // renders rows 0-6 and the after spacer covers rows 7-99 (1860px).
  const options = {
    virtualized: true,
    virtualizedHeight: 100,
    virtualizedRowHeight: 20,
    virtualizedOverscan: 2,
    virtualizedVariableHeight: true,
  };

  afterEach(() => {
    jest.restoreAllMocks();
    delete (window as { ResizeObserver?: unknown }).ResizeObserver;
    MockResizeObserver.instances = [];
  });

  it("is off by default and leaves the fixed-height DOM unchanged", () => {
    const fixed = table(data(3), {
      ...options,
      virtualizedVariableHeight: undefined,
    });
    const explicitlyOff = table(data(3), {
      ...options,
      virtualizedVariableHeight: false,
    });
    expect(explicitlyOff.getDOMNode().outerHTML).toBe(
      fixed.getDOMNode().outerHTML,
    );
    expect(renderedIndices(fixed)).toEqual([]);

    const wrapper = table(data(100), {
      ...options,
      virtualizedVariableHeight: false,
    });
    // The fixed path renders rows 0-7 (ceil(100 / 20) + overscan 2 + 1 = 8).
    // The after spacer is the ninth tbody row and there is no before spacer
    // because the window starts at row 0.
    expect(wrapper.find(TableRow)).toHaveLength(8);
    expect(wrapper.find("tbody tr")).toHaveLength(9);
    expect(wrapper.find('[data-virtual-spacer="before"]')).toHaveLength(0);
    expect(wrapper.find('[data-virtual-spacer="after"]')).toHaveLength(1);
    expect(renderedIndices(wrapper)).toEqual([]);
    expect(spacerHeight(wrapper, "after")).toBe("1840px");
    fixed.unmount();
    explicitlyOff.unmount();
    wrapper.unmount();
  });

  it("uses row height estimates when no layout is available", () => {
    const wrapper = table(data(100), options);
    expect(renderedIndices(wrapper)).toEqual([0, 1, 2, 3, 4, 5, 6]);
    expect(spacerHeight(wrapper, "before")).toBeNull();
    expect(spacerHeight(wrapper, "after")).toBe("1860px");
    wrapper.unmount();
  });

  it.each([0, -5, NaN, Infinity])(
    "ignores the non-positive measurement %p and keeps the estimate",
    measured => {
      mockRowHeights(() => measured);
      const wrapper = table(data(100), options);
      expect(renderedIndices(wrapper)).toEqual([0, 1, 2, 3, 4, 5, 6]);
      expect(spacerHeight(wrapper, "after")).toBe("1860px");
      wrapper.unmount();
    },
  );

  it("sizes spacers from measured heights once rows are measured", () => {
    mockRowHeights(() => 40);
    const wrapper = table(data(100), options);
    // Rows 0-6 measure 40px, so the window shrinks to rows 0-4. The after
    // spacer is 2140px (7 * 40 + 93 * 20) minus the 200px of rows 0-4.
    expect(renderedIndices(wrapper)).toEqual([0, 1, 2, 3, 4]);
    expect(spacerHeight(wrapper, "before")).toBeNull();
    expect(spacerHeight(wrapper, "after")).toBe("1940px");
    wrapper.unmount();
  });

  it("uses prefix sums to find the window and size the before spacer", () => {
    // Rows 0-9 are 50px and the rest keep the 20px estimate, so the total is 2300px.
    mockRowHeights(index => (index < 10 ? 50 : 20));
    const wrapper = table(data(100), options);
    expect(renderedIndices(wrapper)).toEqual([0, 1, 2, 3]);

    scroll(wrapper, 400);
    // The row at 400px starts at 400 and is row 8. Overscan 2 starts the
    // window at row 6. Rows 6-11 cover the viewport through 500px.
    expect(renderedIndices(wrapper)).toEqual([6, 7, 8, 9, 10, 11]);
    expect(spacerHeight(wrapper, "before")).toBe("300px");
    expect(spacerHeight(wrapper, "after")).toBe("1760px");
    wrapper.unmount();
  });

  it("clamps the window to the bottom so the last rows stay reachable", () => {
    mockRowHeights(index => (index < 10 ? 50 : 20));
    const wrapper = table(data(100), options);
    scroll(wrapper, 10000);
    const indices = renderedIndices(wrapper);
    expect(indices[indices.length - 1]).toBe(99);
    expect(spacerHeight(wrapper, "after")).toBeNull();
    wrapper.unmount();
  });

  it("ignores measurements within the 0.5px tolerance", () => {
    mockRowHeights(() => 20.3);
    const wrapper = table(data(100), options);
    expect(wrapper.state("rowHeights")).toHaveLength(0);
    expect(spacerHeight(wrapper, "after")).toBe("1860px");
    wrapper.unmount();
  });

  it("stops updating once the measurements settle", () => {
    mockRowHeights(() => 40);
    const wrapper = table(data(100), options);
    const settled = wrapper.state("rowHeights");
    const setState = jest.spyOn(wrapper.instance(), "setState");
    wrapper.setProps({ data: data(100) });
    expect(setState).not.toHaveBeenCalled();
    expect(wrapper.state("rowHeights")).toBe(settled);
    wrapper.unmount();
  });

  it("does not re-render for scrolling that keeps the same window", () => {
    mockRowHeights(() => 40);
    const wrapper = table(data(100), options);
    scroll(wrapper, 40);
    const setState = jest.spyOn(wrapper.instance(), "setState");
    scroll(wrapper, 45);
    expect(setState).not.toHaveBeenCalled();
    setState.mockRestore();
    wrapper.unmount();
  });

  it("drops measured heights when the sort changes", () => {
    mockRowHeights(() => 40);
    const wrapper = table(data(100), options);
    expect(renderedIndices(wrapper)).toEqual([0, 1, 2, 3, 4]);

    // Measurements are unavailable after the sort. The stale cache must not
    // be used, so the estimates return.
    mockRowHeights(() => 0);
    wrapper.setProps({
      sortSetting: { columnTitle: "value", ascending: false },
    });
    wrapper.update();
    expect(renderedIndices(wrapper)).toEqual([0, 1, 2, 3, 4, 5, 6]);
    expect(spacerHeight(wrapper, "after")).toBe("1860px");
    wrapper.unmount();
  });

  it("is ignored when the table is not virtualized or is expandable", () => {
    const plain = table(data(100), {
      ...options,
      virtualized: false,
    });
    expect(plain.find("tbody tr")).toHaveLength(100);
    expect(renderedIndices(plain)).toEqual([]);
    plain.unmount();

    const expandable = table(data(100), {
      ...options,
      expandableConfig: { expansionKey: String, expandedContent: String },
    });
    expect(expandable.find("tbody tr")).toHaveLength(100);
    expect(renderedIndices(expandable)).toEqual([]);
    expect(spacerHeight(expandable, "after")).toBeNull();
    expandable.unmount();
  });

  it("keeps the window on the row containing a mid-row scroll position", () => {
    // Rows 0-6 measure 40px and the rest keep the 20px estimate. Scrolling to
    // 250px lands inside row 6 (240-280px), not on a row boundary.
    mockRowHeights(index => (index < 7 ? 40 : 20));
    const wrapper = table(data(100), options);
    scroll(wrapper, 250);
    // Overscan 2 starts the window at row 4. Row 11 (360px) is the first row
    // starting at or past the 350px bottom, so the window ends at row 12.
    expect(renderedIndices(wrapper)).toEqual([4, 5, 6, 7, 8, 9, 10, 11, 12]);
    expect(spacerHeight(wrapper, "before")).toBe("160px");
    expect(spacerHeight(wrapper, "after")).toBe("1740px");
    wrapper.unmount();
  });

  it("renders no rows or spacers for empty data", () => {
    const wrapper = table([], options);
    expect(wrapper.find("tbody tr")).toHaveLength(0);
    expect(renderedIndices(wrapper)).toEqual([]);
    expect(spacerHeight(wrapper, "before")).toBeNull();
    expect(spacerHeight(wrapper, "after")).toBeNull();
    wrapper.unmount();
  });

  it("renders every row without an after spacer when data is shorter than the viewport", () => {
    const wrapper = table(data(3), options);
    // Three 20px rows fill 60px of the 100px viewport.
    expect(renderedIndices(wrapper)).toEqual([0, 1, 2]);
    expect(spacerHeight(wrapper, "before")).toBeNull();
    expect(spacerHeight(wrapper, "after")).toBeNull();
    wrapper.unmount();
  });

  it("keeps measured heights across a recreated array with the same rows", () => {
    mockRowHeights(() => 40);
    const wrapper = table(data(100), options);
    expect(spacerHeight(wrapper, "after")).toBe("1940px");

    // The same values in a new array must not reset the cache. Without the
    // cache, the 0px measurement below would restore the 1860px estimate.
    mockRowHeights(() => 0);
    wrapper.setProps({ data: data(100) });
    wrapper.update();
    expect(spacerHeight(wrapper, "after")).toBe("1940px");
    wrapper.unmount();
  });

  it("drops measured heights when a different dataset has the same length", () => {
    mockRowHeights(() => 40);
    const wrapper = table(data(100), options);
    expect(spacerHeight(wrapper, "after")).toBe("1940px");

    // Same length and sort, but the sampled rows differ, so the old heights
    // must not be used. Measurements are 0 so the estimates are visible.
    mockRowHeights(() => 0);
    wrapper.setProps({ data: data(100).map(n => n + 1000) });
    wrapper.update();
    expect(spacerHeight(wrapper, "after")).toBe("1860px");
    wrapper.unmount();
  });

  it("does not reuse a cache left from an earlier key when the key returns", () => {
    mockRowHeights(() => 40);
    const wrapper = table(data(100), options);
    expect(spacerHeight(wrapper, "after")).toBe("1940px");

    // Switching to another dataset with no measurable rows clears the cache.
    mockRowHeights(() => 0);
    const other = data(100).map(n => n + 1000);
    wrapper.setProps({ data: other });
    wrapper.update();
    expect(spacerHeight(wrapper, "after")).toBe("1860px");

    // Returning to the original data must not restore the old heights.
    wrapper.setProps({ data: data(100) });
    wrapper.update();
    expect(spacerHeight(wrapper, "after")).toBe("1860px");
    wrapper.unmount();
  });

  it("attaches no resize listener when variable-height mode is off", () => {
    const addSpy = jest.spyOn(window, "addEventListener");
    const fixed = table(data(100), {
      ...options,
      virtualizedVariableHeight: false,
    });
    expect(addSpy.mock.calls.map(call => call[0])).not.toContain("resize");
    fixed.unmount();
  });

  it("re-measures on a width change through the window resize fallback", () => {
    // jsdom has no ResizeObserver, so the window resize listener is used.
    expect(typeof ResizeObserver).toBe("undefined");
    const addSpy = jest.spyOn(window, "addEventListener");
    const removeSpy = jest.spyOn(window, "removeEventListener");
    let width = 300;
    jest
      .spyOn(Element.prototype, "clientWidth", "get")
      .mockImplementation(() => width);

    mockRowHeights(() => 40);
    const wrapper = table(data(100), options);
    expect(addSpy).toHaveBeenCalledWith("resize", expect.any(Function));
    expect(spacerHeight(wrapper, "after")).toBe("1940px");

    // A height-only change with the same width is ignored, so the cache stays.
    mockRowHeights(() => 20);
    window.dispatchEvent(new Event("resize"));
    expect(spacerHeight(wrapper, "after")).toBe("1940px");

    // A width change re-measures the rendered rows, which are now 20px.
    width = 500;
    window.dispatchEvent(new Event("resize"));
    wrapper.update();
    expect(spacerHeight(wrapper, "after")).toBe("1860px");

    wrapper.unmount();
    expect(removeSpy).toHaveBeenCalledWith("resize", expect.any(Function));
  });

  it("uses a ResizeObserver on the viewport when one is available", () => {
    (window as { ResizeObserver?: unknown }).ResizeObserver =
      MockResizeObserver;
    const addSpy = jest.spyOn(window, "addEventListener");
    let width = 300;
    jest
      .spyOn(Element.prototype, "clientWidth", "get")
      .mockImplementation(() => width);

    mockRowHeights(() => 40);
    const wrapper = table(data(100), options);
    expect(MockResizeObserver.instances).toHaveLength(1);
    const observer = MockResizeObserver.instances[0];
    expect(observer.observed[0]).toBe(
      wrapper.find(".cl-table-wrapper").getDOMNode(),
    );
    expect(addSpy.mock.calls.map(call => call[0])).not.toContain("resize");
    expect(spacerHeight(wrapper, "after")).toBe("1940px");

    // Height-only notifications are ignored, as in the window fallback.
    mockRowHeights(() => 20);
    observer.callback();
    expect(spacerHeight(wrapper, "after")).toBe("1940px");

    width = 500;
    observer.callback();
    wrapper.update();
    expect(spacerHeight(wrapper, "after")).toBe("1860px");

    wrapper.unmount();
    expect(observer.disconnected).toBe(true);
  });

  it("does not create a ResizeObserver when variable-height mode is off", () => {
    (window as { ResizeObserver?: unknown }).ResizeObserver =
      MockResizeObserver;
    const wrapper = table(data(100), {
      ...options,
      virtualizedVariableHeight: false,
    });
    expect(MockResizeObserver.instances).toHaveLength(0);
    wrapper.unmount();
  });
});
