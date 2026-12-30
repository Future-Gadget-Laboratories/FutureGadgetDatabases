// Copyright 2021 The Cockroach Authors.
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

import React from "react";
import _ from "lodash";
import * as Long from "long";
import { History } from "history";
import { Moment } from "moment-timezone";
import { createSelector } from "reselect";

import times from "lodash/times";
import { EmptyPanel, EmptyPanelProps } from "../empty";
import styles from "./sortedtable.module.scss";
import classNames from "classnames/bind";
import { TableSpinner } from "./tableSpinner";
import { TableHead } from "./tableHead";
import { TableRow } from "./tableRow";
import { Tooltip } from "@cockroachlabs/ui-components";

export interface ISortedTablePagination {
  current: number;
  pageSize: number;
}

/**
 * ColumnDescriptor is used to describe metadata about an individual column
 * in a SortedTable.
 */
export interface ColumnDescriptor<T> {
  // Title string that should appear in the header column.
  title: React.ReactNode;
  // Hides the dashed title underline, which represents that a tooltip exists.
  // Defaults to false and shows the underline if not defined.
  hideTitleUnderline?: boolean;
  // Function which generates the contents of an individual cell in this table.
  cell: (obj: T) => React.ReactNode;
  // Function which returns a value that can be used to sort the collection of
  // objects. This will be used to sort the table according to the data in
  // this column.
  // TODO(vilterp): using an "Ordered" typeclass here would be nice;
  // not sure how to do that in TypeScript.
  sort?: (obj: T) => string | number | Long | Moment;
  // Function that generates a "rollup" value for this column from all objects
  // in a collection. This is used to display an appropriate "total" value for
  // each column.
  rollup?: (objs: T[]) => React.ReactNode;
  // className to be applied to the td elements in this column.
  className?: string;
  titleAlign?: "left" | "right" | "center";
  // uniq column identifier
  name: string;
  // show or hide column by default; It can be overridden by users settings. True if not defined.
  showByDefault?: boolean;
  // If true, the user can't overwrite the setting for this column. False if not defined.
  alwaysShow?: boolean;
  // If true, hide this column for tenant clusters. False if not defined.
  hideIfTenant?: boolean;
}

/**
 * SortedTableProps describes the properties expected by a SortedTable
 * component.
 */
interface SortedTableProps<T> {
  // The data which should be displayed in the table. This data may be sorted
  // by this component before display.
  data: T[];
  // Description of columns to display.
  columns: ColumnDescriptor<T>[];
  // sortSetting specifies how data should be sorted in this table, by
  // specifying a column id and a direction.
  sortSetting: SortSetting;
  // Callback that should be invoked when the user want to change the sort
  // setting.
  onChangeSortSetting?: { (ss: SortSetting): void };
  // className to be applied to the table element.
  className?: string;
  // tableWrapperClassName is a class name applied to table wrapper.
  tableWrapperClassName?: string;
  // A function that returns the class to apply to a given row.
  rowClass?: (obj: T) => string;

  // expandableConfig, if provided, makes each row in the table "expandable",
  // i.e. each row has an expand/collapse arrow on its left, and renders
  // a full-width area below it when expanded.
  expandableConfig?: {
    // expandedContent returns the content for a row's full-width expanded
    // section, given the object that row represents.
    expandedContent: (obj: T) => React.ReactNode;
    // expansionKey returns a key used to uniquely identify a row for the
    // purposes of tracking whether it's expanded or not.
    expansionKey: (obj: T) => string;
  };
  firstCellBordered?: boolean;
  renderNoResult?: React.ReactNode;
  pagination?: ISortedTablePagination;
  loading?: boolean;
  loadingLabel?: string;
  disableSortSizeLimit?: number;
  // Fixed-height windowing is opt-in. Rows must actually have the specified
  // height (70px by default); expandable tables render every row. The viewport
  // includes the header, and sorting or changing pages resets its scroll.
  virtualized?: boolean;
  virtualizedHeight?: number;
  virtualizedRowHeight?: number;
  virtualizedOverscan?: number;
  // Opt-in on top of virtualized. Row heights are estimated with
  // virtualizedRowHeight, then replaced by heights measured from the rendered
  // rows. Ignored when the table is expandable. Off by default, which keeps the
  // fixed-height windowing above.
  virtualizedVariableHeight?: boolean;
  // empty state for table
  empty?: boolean;
  emptyProps?: EmptyPanelProps;
}

interface SortedTableState {
  expandedRows: Set<string>;
  scrollTop: number;
  // Measured body row heights for variable-height virtualization, indexed by
  // row index. They only apply while rowHeightsKey matches the current data,
  // sort and pagination (see rowHeightsKey()).
  rowHeights: number[];
  rowHeightsKey: string;
}

interface VariableWindow {
  start: number;
  end: number;
  // Heights of the spacer rows above and below the rendered window.
  before: number;
  after: number;
}

// Measured heights within this many pixels of the cached value are treated as
// unchanged, so sub-pixel layout noise cannot trigger another render.
const ROW_HEIGHT_TOLERANCE = 0.5;
const NO_MEASURED_ROW_HEIGHTS: number[] = [];

// Rendered height of an element. Falls back to offsetHeight when the bounding
// rect reports nothing.
function measureRowHeight(element: HTMLElement): number {
  const rect = element.getBoundingClientRect();
  const height = rect ? rect.height : 0;
  return height > 0 ? height : element.offsetHeight;
}

// Cheap content signature for rowHeightsKey: the sort values of the first,
// middle and last rows, so it costs three accessor calls whatever the row
// count. It is a sample, not a comparison of every row. Two datasets that agree
// on length, sort, page and these three values share a cache.
function sampleSignature<T>(
  data: T[],
  sort: ColumnDescriptor<T>["sort"] | undefined,
): string {
  if (!data || data.length === 0 || !sort) {
    return "";
  }
  const last = data.length - 1;
  return [0, last >>> 1, last]
    .map(index => String(sort(data[index])))
    .join("\u001f");
}

// Returns the first index in [0, length) where the predicate holds, or length if
// it never does. The predicate must be monotonic over the range.
function firstIndexWhere(
  length: number,
  predicate: (index: number) => boolean,
): number {
  let low = 0;
  let high = length;
  while (low < high) {
    const mid = (low + high) >>> 1;
    if (predicate(mid)) {
      high = mid;
    } else {
      low = mid + 1;
    }
  }
  return low;
}

/**
 * SortedTable displays data rows in a table which can be sorted by the values
 * in a single column. Unsorted row data is passed to SortedTable along with
 * a SortSetting; SortedTable uses a selector to sort the data for display.
 *
 * SortedTable also computes optional "rollup" values for each column; a rollup
 * is a total value that is computed for a column based on all available rows.
 *
 * SortedTable should be preferred over the lower-level SortableTable when
 * all data rows to be displayed are available locally on the client side.
 */

const cx = classNames.bind(styles);

/**
 * SortableColumn describes the contents a single column of a
 * sortable table.
 */
export interface SortableColumn {
  // Text that will appear in the title header of the table.
  title: React.ReactNode;
  // Hides the dashed title underline, which represents that a tooltip exists.
  // Defaults to false and shows the underline if not defined.
  hideTitleUnderline?: boolean;
  // Function which provides the contents for this column for a given row index
  // in the dataset.
  cell: (rowIndex: number) => React.ReactNode;
  // Contents that will appear in the "rollup" header of this column.
  rollup?: React.ReactNode;
  // Unique key that identifies this column from others, for the purpose of
  // indicating sort order. If not provided, the column is not considered
  // sortable.
  columnTitle?: any;
  // className is a classname to apply to the td elements
  className?: string;
  titleAlign?: "left" | "right" | "center";
  // uniq column identifier
  name: string;
}

/**
 * SortSetting is the structure that SortableTable uses to indicate its current
 * sort preference to higher-level components. It contains a columnTitle (taken from
 * one of the currently displayed columns) and a boolean indicating that the
 * sort should be ascending, rather than descending.
 */
export interface SortSetting {
  ascending: boolean;
  columnTitle?: string;
}

export interface ExpandableConfig {
  // Called when the expand toggle is clicked. If this prop is not supplied,
  // the table is not expandable and the expansion control is not shown.
  onChangeExpansion: (rowIndex: number, expanded: boolean) => void;
  // Given a row index, return whether that row is expanded.
  rowIsExpanded: (rowIndex: number) => boolean;
  // If a row is expanded, this function is called to get the content for the
  // full-width expanded section.
  expandedContent: (rowIndex: number) => React.ReactNode;
}

/**
 * SortableTable is designed to display tabular data where the data set can be
 * sorted by one or more columns.
 *
 * SortableTable is not responsible for sorting data; however, it does allow the
 * user to indicate how data should be sorted by clicking on column headers.
 * SortableTable can indicate this to higher-level components through the
 * 'onChangeSortSetting' callback property.
 */

export class SortedTable<T> extends React.Component<
  SortedTableProps<T>,
  SortedTableState
> {
  static defaultProps: Partial<SortedTableProps<any>> = {
    rowClass: (_obj: any) => "",
    columns: [],
    sortSetting: {
      ascending: false,
      columnTitle: null,
    },
    onChangeSortSetting: _ss => {},
  };

  rollups = createSelector(
    (props: SortedTableProps<T>) => props.data,
    (props: SortedTableProps<T>) => props.columns,
    (data: T[], columns: ColumnDescriptor<T>[]) => {
      return columns.map((c): React.ReactNode => {
        if (c.rollup) {
          return c.rollup(data);
        }
        return undefined;
      });
    },
  );

  sortedAndPaginated = createSelector(
    (props: SortedTableProps<T>) => props.data,
    (props: SortedTableProps<T>) => props.sortSetting,
    (props: SortedTableProps<T>) => props.columns,
    (props: SortedTableProps<T>) => props.pagination,
    (
      data: T[],
      sortSetting: SortSetting,
      columns: ColumnDescriptor<T>[],
      _pagination?: ISortedTablePagination,
    ): T[] => {
      if (!sortSetting) {
        return this.paginatedData();
      }

      if (
        this.props.disableSortSizeLimit &&
        data.length > this.props.disableSortSizeLimit
      ) {
        return this.paginatedData();
      }

      const sortColumn = columns.find(c => c.name === sortSetting.columnTitle);
      if (!sortColumn || !sortColumn.sort) {
        return this.paginatedData();
      }
      return this.paginatedData(
        _.orderBy(
          data,
          sortColumn.sort,
          sortSetting.ascending ? "asc" : "desc",
        ),
      );
    },
  );

  /**
   * columns is a selector which computes the input columns to the underlying
   * sortableTable.
   */

  columns = createSelector(
    this.sortedAndPaginated,
    this.rollups,
    (props: SortedTableProps<T>) => props.columns,
    (
      sorted: T[],
      rollups: React.ReactNode[],
      columns: ColumnDescriptor<T>[],
    ) => {
      const sort =
        !this.props.disableSortSizeLimit ||
        this.props.data.length <= this.props.disableSortSizeLimit;

      return columns.map((cd, ii): SortableColumn => {
        return {
          name: cd.name,
          title: cd.title,
          hideTitleUnderline: cd.hideTitleUnderline,
          cell: index => cd.cell(sorted[index]),
          columnTitle: sort && cd.sort ? cd.name : undefined,
          rollup: rollups[ii],
          className: cd.className,
          titleAlign: cd.titleAlign,
        };
      });
    },
  );

  rowClass = createSelector(
    this.sortedAndPaginated,
    (props: SortedTableProps<T>) => props.rowClass,
    (sorted: T[], rowClass: (obj: T) => string) => {
      return (index: number) => rowClass(sorted[index]);
    },
  );

  // TODO(vilterp): use a LocalSetting instead so the expansion state
  // will persist if the user navigates to a different page and back.
  state: SortedTableState = {
    expandedRows: new Set<string>(),
    scrollTop: 0,
    rowHeights: NO_MEASURED_ROW_HEIGHTS,
    rowHeightsKey: "",
  };

  private viewport = React.createRef<HTMLDivElement>();

  // Width watcher for variable-height mode. It is attached only while that mode
  // is active: a ResizeObserver on the viewport when available, otherwise a
  // window resize listener.
  private resizeTarget: HTMLDivElement | null = null;
  private resizeObserver: ResizeObserver | undefined;
  private observedWidth = 0;

  // Memoised row offsets for variable-height windowing. Recomputed only when
  // the height cache, row count or estimate changes.
  private offsetMemo:
    | {
        heights: number[];
        count: number;
        rowHeight: number;
        offsets: number[];
      }
    | undefined;

  componentDidMount(): void {
    this.attachResizeWatcher();
    this.measureRows();
  }

  componentWillUnmount(): void {
    this.detachResizeWatcher();
  }

  componentDidUpdate(prevProps: SortedTableProps<T>): void {
    const virtualized =
      !!this.props.virtualized && !this.props.expandableConfig;
    const wasVirtualized =
      !!prevProps.virtualized && !prevProps.expandableConfig;
    if (
      virtualized !== wasVirtualized ||
      (virtualized &&
        (prevProps.sortSetting?.columnTitle !==
          this.props.sortSetting?.columnTitle ||
          prevProps.sortSetting?.ascending !==
            this.props.sortSetting?.ascending ||
          prevProps.pagination?.current !== this.props.pagination?.current ||
          prevProps.pagination?.pageSize !== this.props.pagination?.pageSize))
    ) {
      if (this.viewport.current) {
        this.viewport.current.scrollTop = 0;
      }
      if (this.state.scrollTop !== 0) {
        this.setState({ scrollTop: 0 });
      }
    }
    this.attachResizeWatcher();
    this.measureRows();
  }

  // attachResizeWatcher keeps the width watcher on the current viewport while
  // variable-height mode is active, and detaches it otherwise.
  private attachResizeWatcher(): void {
    const viewport = this.variableHeightActive() ? this.viewport.current : null;
    if (viewport === this.resizeTarget) {
      return;
    }
    this.detachResizeWatcher();
    if (!viewport) {
      return;
    }
    this.resizeTarget = viewport;
    this.observedWidth = viewport.clientWidth;
    if (typeof ResizeObserver !== "undefined") {
      this.resizeObserver = new ResizeObserver(this.onViewportResize);
      this.resizeObserver.observe(viewport);
    } else {
      window.addEventListener("resize", this.onViewportResize);
    }
  }

  private detachResizeWatcher(): void {
    if (this.resizeObserver) {
      this.resizeObserver.disconnect();
      this.resizeObserver = undefined;
    }
    window.removeEventListener("resize", this.onViewportResize);
    this.resizeTarget = null;
  }

  // Row heights depend on the width, so a width change re-measures the rendered
  // rows. Height-only changes are ignored: spacer changes alter the height and
  // would otherwise loop.
  private onViewportResize = (): void => {
    const viewport = this.resizeTarget;
    if (!viewport || !this.variableHeightActive()) {
      return;
    }
    const width = viewport.clientWidth;
    if (Math.abs(width - this.observedWidth) < ROW_HEIGHT_TOLERANCE) {
      return;
    }
    this.observedWidth = width;
    this.measureRows();
  };

  private virtualRowHeight(): number {
    const height = this.props.virtualizedRowHeight;
    return Number.isFinite(height) && height > 0 ? height : 70;
  }

  private virtualHeight(): number {
    const height = this.props.virtualizedHeight;
    return Number.isFinite(height) && height > 0 ? height : 600;
  }

  private virtualOverscan(): number {
    const overscan = this.props.virtualizedOverscan;
    return Number.isFinite(overscan) && overscan >= 0
      ? Math.floor(overscan)
      : 5;
  }

  private variableHeightActive(): boolean {
    return (
      !!this.props.virtualized &&
      !this.props.expandableConfig &&
      !!this.props.virtualizedVariableHeight
    );
  }

  // Identifies the rows the height cache belongs to: data length, sort, page,
  // and a sampled content signature (see sampleSignature). Data is never keyed
  // by array reference, because callers may rebuild the array on every render.
  // Limitation: the signature samples three rows, so a same-length dataset that
  // matches them keeps the old cache. Only off-screen estimates can be stale
  // that way, because rendered rows are re-measured after every update. When no
  // column has a sort accessor, the signature is empty and only length, sort
  // and page are compared.
  private rowHeightsKey(): string {
    const { data, columns, sortSetting, pagination } = this.props;
    const sortColumn =
      columns?.find(c => c.name === sortSetting?.columnTitle && !!c.sort) ||
      columns?.find(c => !!c.sort);
    return [
      data ? data.length : 0,
      sortSetting?.columnTitle,
      sortSetting?.ascending,
      pagination?.current,
      pagination?.pageSize,
      sampleSignature(data, sortColumn?.sort),
    ].join("|");
  }

  private measuredRowHeights(): number[] {
    return this.state.rowHeightsKey === this.rowHeightsKey()
      ? this.state.rowHeights
      : NO_MEASURED_ROW_HEIGHTS;
  }

  // rowOffsets returns prefix sums of the row heights: offsets[i] is the top of
  // row i, and offsets[count] is the total height of the rows.
  private rowOffsets(count: number): number[] {
    const heights = this.measuredRowHeights();
    const rowHeight = this.virtualRowHeight();
    const memo = this.offsetMemo;
    if (
      memo &&
      memo.heights === heights &&
      memo.count === count &&
      memo.rowHeight === rowHeight
    ) {
      return memo.offsets;
    }
    const offsets = new Array<number>(count + 1);
    offsets[0] = 0;
    for (let i = 0; i < count; i++) {
      const measured = heights[i];
      offsets[i + 1] =
        offsets[i] + (measured !== undefined ? measured : rowHeight);
    }
    this.offsetMemo = { heights, count, rowHeight, offsets };
    return offsets;
  }

  // variableWindow returns the rows to render for a scroll position and the
  // spacer heights that stand in for the rows outside the window.
  private variableWindow(
    scrollTop: number,
    count: number,
    height: number,
    overscan: number,
  ): VariableWindow {
    if (count <= 0) {
      return { start: 0, end: 0, before: 0, after: 0 };
    }
    const offsets = this.rowOffsets(count);
    const total = offsets[count];
    // Clamp so the last viewport stays full, as the fixed-height path does.
    const top = Math.min(Math.max(0, scrollTop), Math.max(0, total - height));
    const bottom = top + height;
    // The row containing `top` is the last one whose top is at or above it.
    const first = Math.min(
      firstIndexWhere(count + 1, i => offsets[i] > top) - 1,
      count - 1,
    );
    // Rows before `past` start above the bottom of the viewport.
    const past = Math.min(
      count,
      firstIndexWhere(count + 1, i => offsets[i] >= bottom),
    );
    const start = Math.max(0, first - overscan);
    const end = Math.min(count, past + overscan);
    return {
      start,
      end,
      before: offsets[start],
      after: total - offsets[end],
    };
  }

  // measureRows reads the rendered body rows in variable-height mode and
  // replaces cached heights that differ by at least ROW_HEIGHT_TOLERANCE.
  // setState runs only when something changed, so the cycle stops once the
  // measurements settle.
  private measureRows(): void {
    const viewport = this.viewport.current;
    if (!this.variableHeightActive()) {
      // Drop the cache when the mode turns off, so a later re-enable cannot
      // reuse heights from before. The cache is empty in the common case.
      if (this.state.rowHeights.length > 0) {
        this.setState({
          rowHeights: NO_MEASURED_ROW_HEIGHTS,
          rowHeightsKey: "",
        });
      }
      return;
    }
    if (!viewport) {
      return;
    }
    const key = this.rowHeightsKey();
    const keyChanged = this.state.rowHeightsKey !== key;
    const base = keyChanged ? NO_MEASURED_ROW_HEIGHTS : this.state.rowHeights;
    const rowHeight = this.virtualRowHeight();
    const rows = viewport.querySelectorAll<HTMLElement>(
      "tr[data-virtual-index]",
    );
    let next: number[] | undefined;
    for (let i = 0; i < rows.length; i++) {
      const row = rows[i];
      const index = Number(row.getAttribute("data-virtual-index"));
      const measured = measureRowHeight(row);
      // Layout-less environments such as jsdom report 0; keep the estimate.
      // Infinity and NaN are not real heights either.
      if (
        !Number.isInteger(index) ||
        !Number.isFinite(measured) ||
        measured <= 0
      ) {
        continue;
      }
      const cached = base[index] !== undefined ? base[index] : rowHeight;
      if (Math.abs(measured - cached) < ROW_HEIGHT_TOLERANCE) {
        continue;
      }
      next = next || base.slice();
      next[index] = measured;
    }
    // Clear a cache from an old key, so a later return to that key cannot reuse
    // it. This shares the setState that a real measurement would cause, and an
    // empty cache needs no clearing, so the common case adds no extra render.
    if (next || (keyChanged && this.state.rowHeights.length > 0)) {
      this.setState({
        rowHeights: next || NO_MEASURED_ROW_HEIGHTS,
        rowHeightsKey: key,
      });
    }
  }

  private onVirtualScroll = (event: React.UIEvent<HTMLDivElement>): void => {
    // The header shares the scroll container; account for its height when
    // translating the scroll position into a body row index.
    const header = event.currentTarget.querySelector("thead");
    const scrollTop = Math.max(
      0,
      event.currentTarget.scrollTop - (header ? header.offsetHeight : 0),
    );
    if (this.variableHeightActive()) {
      // Re-render only when the rendered window would change.
      const count = this.props.data ? this.paginatedData().length : 0;
      const height = this.virtualHeight();
      const overscan = this.virtualOverscan();
      const next = this.variableWindow(scrollTop, count, height, overscan);
      const current = this.variableWindow(
        this.state.scrollTop,
        count,
        height,
        overscan,
      );
      if (next.start !== current.start || next.end !== current.end) {
        this.setState({ scrollTop });
      }
      return;
    }
    const rowHeight = this.virtualRowHeight();
    if (
      Math.floor(scrollTop / rowHeight) !==
      Math.floor(this.state.scrollTop / rowHeight)
    ) {
      this.setState({ scrollTop });
    }
  };

  getItemAt(rowIndex: number): T {
    const sorted = this.sortedAndPaginated(this.props);
    return sorted[rowIndex];
  }

  getKeyAt(rowIndex: number): string {
    return this.props.expandableConfig.expansionKey(this.getItemAt(rowIndex));
  }

  onChangeExpansion = (rowIndex: number, expanded: boolean): void => {
    const key = this.getKeyAt(rowIndex);
    const expandedRows = this.state.expandedRows;
    if (expanded) {
      expandedRows.add(key);
    } else {
      expandedRows.delete(key);
    }
    this.setState({
      expandedRows: expandedRows,
    });
  };

  rowIsExpanded = (rowIndex: number): boolean => {
    const key = this.getKeyAt(rowIndex);
    return this.state.expandedRows.has(key);
  };

  expandedContent = (rowIndex: number): React.ReactNode => {
    const item = this.getItemAt(rowIndex);
    return this.props.expandableConfig.expandedContent(item);
  };

  paginatedData = (sortData?: T[]): T[] => {
    const { pagination, data } = this.props;
    if (!pagination) {
      return sortData || data;
    }
    const currentDefault = pagination.current - 1;
    const start = currentDefault * pagination.pageSize;
    const end = currentDefault * pagination.pageSize + pagination.pageSize;
    return sortData ? sortData.slice(start, end) : data.slice(start, end);
  };

  render(): React.ReactElement {
    const {
      data,
      loading,
      sortSetting,
      onChangeSortSetting,
      firstCellBordered,
      renderNoResult,
      loadingLabel,
      empty,
      emptyProps,
      className,
      tableWrapperClassName,
    } = this.props;
    let expandableConfig: ExpandableConfig = null;
    if (this.props.expandableConfig) {
      expandableConfig = {
        expandedContent: this.expandedContent,
        rowIsExpanded: this.rowIsExpanded,
        onChangeExpansion: this.onChangeExpansion,
      };
    }

    const count = data ? this.paginatedData().length : 0;
    const columns = this.columns(this.props);
    const rowClass = this.rowClass(this.props);
    const tableWrapperClass = cx("cl-table-wrapper", tableWrapperClassName);
    const tableStyleClass = cx("sort-table", className);
    const noResultsClass = cx("table__no-results");
    const virtualized = this.props.virtualized && !expandableConfig;
    const height = this.virtualHeight();
    const rowHeight = this.virtualRowHeight();
    const overscan = this.virtualOverscan();
    const variable = this.variableHeightActive();
    const visibleStart = Math.min(
      Math.floor(this.state.scrollTop / rowHeight),
      Math.max(0, count - Math.ceil(height / rowHeight)),
    );
    const fixedStart = virtualized ? Math.max(0, visibleStart - overscan) : 0;
    const fixedEnd = virtualized
      ? Math.min(
          count,
          visibleStart + Math.ceil(height / rowHeight) + overscan + 1,
        )
      : count;
    const measuredWindow = variable
      ? this.variableWindow(this.state.scrollTop, count, height, overscan)
      : undefined;
    const start = measuredWindow ? measuredWindow.start : fixedStart;
    const end = measuredWindow ? measuredWindow.end : fixedEnd;
    const beforeHeight = measuredWindow
      ? measuredWindow.before
      : start * rowHeight;
    const afterHeight = measuredWindow
      ? measuredWindow.after
      : (count - end) * rowHeight;
    const spacer = (key: string, pixels: number): React.ReactNode =>
      pixels > 0 && (
        <tr key={key} data-virtual-spacer={key}>
          <td
            colSpan={Math.max(1, columns.length)}
            style={{
              height: pixels,
              padding: 0,
              border: 0,
              lineHeight: 0,
            }}
          />
        </tr>
      );

    if (empty) {
      return <EmptyPanel {...emptyProps} />;
    }

    return (
      <div
        className={tableWrapperClass}
        {...(virtualized
          ? {
              ref: this.viewport,
              onScroll: this.onVirtualScroll,
              tabIndex: 0,
              style: { height, overflowY: "auto" as const },
            }
          : {})}
      >
        <table className={tableStyleClass}>
          <TableHead
            columns={columns}
            sortSetting={sortSetting}
            onChangeSortSetting={onChangeSortSetting}
            expandableConfig={expandableConfig}
            firstCellBordered={firstCellBordered}
          />
          <tbody>
            {!loading && virtualized && spacer("before", beforeHeight)}
            {!loading &&
              times(end - start, (index: number) => {
                const rowIndex = start + index;
                return (
                  <TableRow
                    key={"row" + rowIndex}
                    columns={columns}
                    expandableConfig={expandableConfig}
                    firstCellBordered={firstCellBordered}
                    rowIndex={rowIndex}
                    rowClass={rowClass}
                    virtualIndex={variable ? rowIndex : undefined}
                  />
                );
              })}
            {!loading && virtualized && spacer("after", afterHeight)}
          </tbody>
        </table>
        {loading && <TableSpinner loadingLabel={loadingLabel} />}
        {!loading && count === 0 && (
          <div className={noResultsClass}>{renderNoResult}</div>
        )}
      </div>
    );
  }
}

/**
 * Creates an element limited by the max length and
 * with a tooltip with one listed element per line.
 * E.g. `value1, value2, value3` with maxLength 10 will display
 * `value1, va...` on the table and
 * `value1
 * value2
 * value3`  on the tooltip.
 * @param value a string with elements separated by `, `.
 * @param maxLength the max length to which it should display value
 * and hide the remaining.
 */
export function longListWithTooltip(
  value: string,
  maxLength: number,
): React.ReactElement {
  const summary =
    value.length > maxLength ? value.slice(0, maxLength) + "..." : value;
  return (
    <Tooltip
      placement="bottom"
      content={
        <pre className={cx("break-line")}>{value.split(", ").join("\r\n")}</pre>
      }
    >
      <div className="cl-table-link__tooltip-hover-area">{summary}</div>
    </Tooltip>
  );
}

/**
 * Get Sort Setting from Query String and if it's different from current
 * sortSetting calls the onSortChange function.
 * @param page the page where the table was added (used for analytics)
 * @param queryString searchParams
 * @param sortSetting the current sort Setting on the page
 * @param onSortingChange function to be called if the values from the search
 * params are different from the current ones. This function can update
 * the value stored on localStorage for example.
 */
export const handleSortSettingFromQueryString = (
  page: string,
  queryString: string,
  sortSetting: SortSetting,
  onSortingChange: (
    name: string,
    columnTitle: string,
    ascending: boolean,
  ) => void,
): void => {
  const searchParams = new URLSearchParams(queryString);
  const ascending = (searchParams.get("ascending") || undefined) === "true";
  const columnTitle = searchParams.get("columnTitle") || undefined;
  if (
    onSortingChange &&
    columnTitle &&
    (sortSetting.columnTitle !== columnTitle ||
      sortSetting.ascending !== ascending)
  ) {
    onSortingChange(page, columnTitle, ascending);
  }
};

/**
 * Update the query params to the current values of the Sort Setting.
 * When we change tabs inside the SQL Activity page for example,
 * the constructor is called only on the first time.
 * The component update event is called frequently and can be used to
 * update the query params by using this function that only updates
 * the query params if the values did change and we're on the correct tab.
 * @param tab which the query params should update
 * @param sortSetting the current sort settings
 * @param defaultSortSetting the default sort settings
 * @param history
 */
export const updateSortSettingQueryParamsOnTab = (
  tab: string,
  sortSetting: SortSetting,
  defaultSortSetting: SortSetting,
  history: History,
): void => {
  const searchParams = new URLSearchParams(history.location.search);
  const currentTab = searchParams.get("tab") || "";
  const ascending =
    (searchParams.get("ascending") ||
      defaultSortSetting.ascending.toString()) === "true";
  const columnTitle =
    searchParams.get("columnTitle") || defaultSortSetting.columnTitle;
  if (
    currentTab === tab &&
    (sortSetting.columnTitle !== columnTitle ||
      sortSetting.ascending !== ascending)
  ) {
    const params = {
      ascending: sortSetting.ascending.toString(),
      columnTitle: sortSetting.columnTitle,
    };
    const nextSearchParams = new URLSearchParams(history.location.search);
    Object.entries(params).forEach(([key, value]) => {
      if (!value) {
        nextSearchParams.delete(key);
      } else {
        nextSearchParams.set(key, value);
      }
    });
    history.location.search = nextSearchParams.toString();
    history.replace(history.location);
  }
};
