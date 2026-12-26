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

describe("SortedTable virtualization", () => {
  const options = {
    virtualized: true,
    virtualizedHeight: 100,
    virtualizedRowHeight: 20,
    virtualizedOverscan: 2,
  };

  it("preserves the default full table", () => {
    const wrapper = table(data(100));
    const baseline = table(data(1));
    expect(wrapper.find(TableRow)).toHaveLength(100);
    expect(wrapper.find("tbody tr")).toHaveLength(100);
    expect(wrapper.find("[data-virtual-spacer]")).toHaveLength(0);
    expect(
      wrapper.find(".cl-table-wrapper").getDOMNode().hasAttribute("style"),
    ).toBe(false);
    expect(
      wrapper.find(".cl-table-wrapper").getDOMNode().hasAttribute("tabindex"),
    ).toBe(false);
    expect(baseline.getDOMNode().outerHTML).toBe(
      '<div class="cl-table-wrapper"><table class="sort-table"><thead><tr class="head-wrapper__row head-wrapper__row--header"><th class="head-wrapper__cell sorted__cell sorted__cell--sortable"><div class="inner-content-wrapper"><span class="column-title">Value </span><span class="sortable__actions"></span></div></th></tr></thead><tbody><tr class="row-wrapper__row row-wrapper__row--body"><td class="row-wrapper__cell">0</td></tr></tbody></table></div>',
    );
    wrapper.unmount();
    baseline.unmount();
  });

  it.each(["virtualized", "expandableConfig"])(
    "resets the window when %s disables and re-enables virtualization",
    toggle => {
      const wrapper = table(data(100), options);
      scroll(wrapper, 400);
      expect(wrapper.find(TableRow).first().text()).toBe("18");
      if (toggle === "virtualized") {
        wrapper.setProps({ virtualized: false });
        (
          wrapper.find(".cl-table-wrapper").getDOMNode() as HTMLDivElement
        ).scrollTop = 0;
        wrapper.setProps({ virtualized: true });
      } else {
        wrapper.setProps({
          expandableConfig: { expansionKey: String, expandedContent: String },
        });
        (
          wrapper.find(".cl-table-wrapper").getDOMNode() as HTMLDivElement
        ).scrollTop = 0;
        wrapper.setProps({ expandableConfig: undefined });
      }
      expect(wrapper.find(TableRow).first().text()).toBe("0");
      expect(wrapper.find('[data-virtual-spacer="before"]')).toHaveLength(0);
      wrapper.unmount();
    },
  );

  it("preserves the window when equivalent data and pagination are passed", () => {
    const wrapper = table(data(100), {
      ...options,
      pagination: { current: 1, pageSize: 100 },
    });
    scroll(wrapper, 400);
    wrapper.setProps({
      data: data(100),
      pagination: { current: 1, pageSize: 100 },
    });
    expect(wrapper.find(TableRow).first().prop("rowIndex")).toBe(18);
    expect(
      (wrapper.find(".cl-table-wrapper").getDOMNode() as HTMLDivElement)
        .scrollTop,
    ).toBe(400);
    expect(wrapper.find(".cl-table-wrapper").prop("tabIndex")).toBe(0);
  });

  it("does not rerender for scrolling within the same row", () => {
    const wrapper = table(data(100), options);
    scroll(wrapper, 400);
    const setState = jest.spyOn(wrapper.instance(), "setState");
    scroll(wrapper, 405);
    expect(setState).not.toHaveBeenCalled();
    expect(wrapper.find(TableRow).first().prop("rowIndex")).toBe(18);
    setState.mockRestore();
  });

  it("moves the window and sizes spacers, including at the bottom", () => {
    const wrapper = table(data(100), options);
    expect(wrapper.find(TableRow)).toHaveLength(8);
    expect(
      (
        wrapper
          .find('[data-virtual-spacer="after"] td')
          .getDOMNode() as HTMLTableCellElement
      ).style.height,
    ).toBe("1840px");
    scroll(wrapper, 400);
    expect(wrapper.find(TableRow).first().prop("rowIndex")).toBe(18);
    expect(
      (
        wrapper
          .find('[data-virtual-spacer="before"] td')
          .getDOMNode() as HTMLTableCellElement
      ).style.height,
    ).toBe("360px");
    expect(wrapper.find(TableRow).first().text()).toBe("18");
    scroll(wrapper, 10000);
    expect(wrapper.find(TableRow).last().text()).toBe("99");
    expect(wrapper.find('[data-virtual-spacer="after"]')).toHaveLength(0);
  });

  it("sorts and paginates before windowing and resets on a sort change", () => {
    const wrapper = table(data(100).reverse(), {
      ...options,
      pagination: { current: 2, pageSize: 20 },
      sortSetting: { columnTitle: "value", ascending: true },
    });
    expect(wrapper.find(TableRow).first().text()).toBe("20");
    scroll(wrapper, 200);
    expect(wrapper.find(TableRow).first().text()).toBe("28");
    wrapper.setProps({
      sortSetting: { columnTitle: "value", ascending: false },
    });
    wrapper.update();
    expect(wrapper.find(TableRow).first().text()).toBe("79");
  });

  it("handles empty, loading, small and invalid row heights", () => {
    const wrapper = table([], options);
    expect(wrapper.find(TableRow)).toHaveLength(0);
    expect(wrapper.find("[data-virtual-spacer]")).toHaveLength(0);
    wrapper.setProps({ data: data(3) });
    expect(wrapper.find(TableRow)).toHaveLength(3);
    wrapper.setProps({ loading: true });
    expect(wrapper.find("tbody tr")).toHaveLength(0);
    wrapper.setProps({
      loading: false,
      data: data(100),
      virtualizedRowHeight: 0,
    });
    expect(wrapper.find(TableRow)).toHaveLength(5);
    wrapper.setProps({ virtualizedRowHeight: NaN });
    expect(wrapper.find(TableRow)).toHaveLength(5);
  });

  it("renders all expandable rows", () => {
    const wrapper = table(data(100), {
      ...options,
      expandableConfig: { expansionKey: String, expandedContent: String },
    });
    expect(wrapper.find(TableRow)).toHaveLength(100);
    expect(wrapper.find("[data-virtual-spacer]")).toHaveLength(0);
  });

  it.each([5000, 20000])(
    "reports initial render timings for %i rows",
    count => {
      const rows = data(count);
      let start = Date.now();
      let full: ReturnType<typeof table>;
      let virtual: ReturnType<typeof table>;
      try {
        full = table(rows);
        const fullMs = Date.now() - start;
        start = Date.now();
        virtual = table(rows, options);
        const virtualMs = Date.now() - start;
        // The benchmark output is recorded for the change report.
        // eslint-disable-next-line no-console
        console.log(
          `SortedTable ${count} rows: full ${fullMs}ms, virtualized ${virtualMs}ms`,
        );
        expect(virtual.find(TableRow).length).toBeLessThan(
          full.find(TableRow).length,
        );
      } finally {
        if (full) full.unmount();
        if (virtual) virtual.unmount();
      }
    },
    60000,
  );
});
