// Copyright 2026 The Cockroach Authors.
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

import React, { useRef } from "react";
import { act, cleanup, render } from "@testing-library/react";
import { observeElementSize, useElementSize } from "./elementSize";

type Rect = { width: number; height: number };

// Manual animation-frame queue, so tests decide exactly when a frame runs.
let frames: Map<number, FrameRequestCallback>;
let nextFrameId: number;

const flushFrames = (): void => {
  const pending = [...frames.values()];
  frames.clear();
  act(() => {
    pending.forEach(callback => callback(0));
  });
};

class FakeResizeObserver {
  static instances: FakeResizeObserver[] = [];

  observed: Element[] = [];
  disconnected = false;

  constructor(private readonly callback: ResizeObserverCallback) {
    FakeResizeObserver.instances.push(this);
  }

  observe(element: Element): void {
    this.observed.push(element);
  }

  unobserve(): void {
    // Not exercised: the helper only observes and disconnects.
  }

  disconnect(): void {
    this.disconnected = true;
  }

  notify(): void {
    this.callback([], this as unknown as ResizeObserver);
  }
}

const originalRequestAnimationFrame = window.requestAnimationFrame;
const originalCancelAnimationFrame = window.cancelAnimationFrame;
const originalResizeObserver = window.ResizeObserver;

let rect: Rect;
let measuredElement: HTMLDivElement;

const setRect = (width: number, height: number): void => {
  rect = { width, height };
};

const latestObserver = (): FakeResizeObserver => {
  const observer = FakeResizeObserver.instances[
    FakeResizeObserver.instances.length - 1
  ];
  if (observer === undefined) {
    throw new Error("no ResizeObserver was created");
  }
  return observer;
};

beforeEach(() => {
  frames = new Map();
  nextFrameId = 0;
  FakeResizeObserver.instances = [];
  setRect(0, 0);

  window.requestAnimationFrame = (callback: FrameRequestCallback): number => {
    nextFrameId += 1;
    frames.set(nextFrameId, callback);
    return nextFrameId;
  };
  window.cancelAnimationFrame = (id: number): void => {
    frames.delete(id);
  };
  window.ResizeObserver =
    FakeResizeObserver as unknown as typeof ResizeObserver;

  measuredElement = document.createElement("div");
  jest
    .spyOn(measuredElement, "getBoundingClientRect")
    .mockImplementation(() => rect as DOMRect);
});

afterEach(() => {
  cleanup();
  jest.restoreAllMocks();
  window.requestAnimationFrame = originalRequestAnimationFrame;
  window.cancelAnimationFrame = originalCancelAnimationFrame;
  window.ResizeObserver = originalResizeObserver;
});

describe("observeElementSize", () => {
  it("reports the initial size synchronously, before any frame runs", () => {
    setRect(300, 200);
    const onChange = jest.fn();

    observeElementSize(measuredElement, onChange);

    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange).toHaveBeenCalledWith({ width: 300, height: 200 });
    expect(frames.size).toBe(0);
  });

  it("observes the element with ResizeObserver", () => {
    observeElementSize(measuredElement, jest.fn());

    expect(latestObserver().observed).toEqual([measuredElement]);
  });

  it("debounces a burst of resize notifications into one frame", () => {
    setRect(300, 200);
    const onChange = jest.fn();
    observeElementSize(measuredElement, onChange);

    setRect(400, 250);
    latestObserver().notify();
    setRect(410, 260);
    latestObserver().notify();
    setRect(420, 270);
    latestObserver().notify();

    // Only the most recent frame is still pending.
    expect(frames.size).toBe(1);
    expect(onChange).toHaveBeenCalledTimes(1);

    flushFrames();

    // The frame measures the layout at the time it runs, so intermediate
    // sizes are never reported.
    expect(onChange).toHaveBeenCalledTimes(2);
    expect(onChange).toHaveBeenLastCalledWith({ width: 420, height: 270 });
  });

  it("suppresses updates when the dimensions are unchanged", () => {
    setRect(300, 200);
    const onChange = jest.fn();
    observeElementSize(measuredElement, onChange);

    latestObserver().notify();
    flushFrames();

    expect(onChange).toHaveBeenCalledTimes(1);
  });

  it("reports a change when only one dimension changes", () => {
    setRect(300, 200);
    const onChange = jest.fn();
    observeElementSize(measuredElement, onChange);

    setRect(300, 240);
    latestObserver().notify();
    flushFrames();

    expect(onChange).toHaveBeenCalledTimes(2);
    expect(onChange).toHaveBeenLastCalledWith({ width: 300, height: 240 });
  });

  it("ignores zero-size measurements", () => {
    const onChange = jest.fn();
    observeElementSize(measuredElement, onChange);

    // Zero on the initial measurement.
    expect(onChange).not.toHaveBeenCalled();

    setRect(0, 200);
    latestObserver().notify();
    flushFrames();
    setRect(300, 0);
    latestObserver().notify();
    flushFrames();
    expect(onChange).not.toHaveBeenCalled();

    setRect(300, 200);
    latestObserver().notify();
    flushFrames();
    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange).toHaveBeenCalledWith({ width: 300, height: 200 });
  });

  it("keeps the last non-zero size when the element collapses to zero", () => {
    setRect(300, 200);
    const onChange = jest.fn();
    observeElementSize(measuredElement, onChange);

    setRect(0, 0);
    latestObserver().notify();
    flushFrames();

    // Returning to the previously reported size is not a new change.
    setRect(300, 200);
    latestObserver().notify();
    flushFrames();

    expect(onChange).toHaveBeenCalledTimes(1);
  });

  it("disconnects and cancels the pending frame on cleanup", () => {
    setRect(300, 200);
    const onChange = jest.fn();
    const stop = observeElementSize(measuredElement, onChange);

    setRect(400, 250);
    latestObserver().notify();
    expect(frames.size).toBe(1);

    stop();

    expect(latestObserver().disconnected).toBe(true);
    expect(frames.size).toBe(0);
    flushFrames();
    expect(onChange).toHaveBeenCalledTimes(1);
  });

  it("falls back to window resize events when ResizeObserver is unavailable", () => {
    window.ResizeObserver = undefined as unknown as typeof ResizeObserver;
    setRect(300, 200);
    const onChange = jest.fn();
    const stop = observeElementSize(measuredElement, onChange);

    expect(onChange).toHaveBeenCalledWith({ width: 300, height: 200 });
    expect(FakeResizeObserver.instances).toHaveLength(0);

    setRect(500, 300);
    window.dispatchEvent(new Event("resize"));
    flushFrames();
    expect(onChange).toHaveBeenLastCalledWith({ width: 500, height: 300 });

    stop();
    setRect(600, 400);
    window.dispatchEvent(new Event("resize"));
    flushFrames();
    expect(onChange).toHaveBeenCalledTimes(2);
  });
});

describe("useElementSize", () => {
  const SizeProbe = (): React.ReactElement => {
    const ref = useRef<HTMLDivElement>(null);
    const size = useElementSize(ref);
    return (
      <div ref={ref} data-testid="probe">
        {size === null ? "unmeasured" : `${size.width}x${size.height}`}
      </div>
    );
  };

  it("renders the measured size and updates it on resize", () => {
    jest
      .spyOn(HTMLElement.prototype, "getBoundingClientRect")
      .mockImplementation(() => rect as DOMRect);
    setRect(300, 200);

    const { getByTestId } = render(<SizeProbe />);
    expect(getByTestId("probe").textContent).toBe("300x200");

    setRect(640, 480);
    act(() => {
      latestObserver().notify();
    });
    flushFrames();
    expect(getByTestId("probe").textContent).toBe("640x480");
  });

  it("stays unmeasured while the element has zero size", () => {
    jest
      .spyOn(HTMLElement.prototype, "getBoundingClientRect")
      .mockImplementation(() => rect as DOMRect);

    const { getByTestId } = render(<SizeProbe />);

    expect(getByTestId("probe").textContent).toBe("unmeasured");
  });

  it("disconnects the observer on unmount", () => {
    jest
      .spyOn(HTMLElement.prototype, "getBoundingClientRect")
      .mockImplementation(() => rect as DOMRect);
    setRect(300, 200);

    const { unmount } = render(<SizeProbe />);
    const observer = latestObserver();
    unmount();

    expect(observer.disconnected).toBe(true);
  });
});
