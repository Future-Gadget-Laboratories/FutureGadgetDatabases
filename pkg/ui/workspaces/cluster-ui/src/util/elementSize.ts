// Copyright 2026 The Cockroach Authors.
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

import { RefObject, useEffect, useState } from "react";

export type ElementSize = {
  width: number;
  height: number;
};

const measure = (element: Element): ElementSize => {
  const { width, height } = element.getBoundingClientRect();
  return { width, height };
};

/**
 * observeElementSize reports the size of an element to `onChange`, first
 * synchronously and then after every resize.
 *
 * Resize notifications are coalesced: each one cancels any pending
 * measurement and schedules a single one for the next animation frame, so
 * a burst of ResizeObserver callbacks yields at most one update per frame.
 * Zero-size measurements and measurements equal to the last reported size
 * are dropped. When ResizeObserver is unavailable, the window `resize` event
 * drives the same measurement instead.
 *
 * @param element the element to measure
 * @param onChange called with each new non-zero size
 * @returns a function that stops observing and cancels any pending frame
 */
export const observeElementSize = (
  element: Element,
  onChange: (size: ElementSize) => void,
): (() => void) => {
  let lastReported: ElementSize | null = null;
  let pendingFrame: number | null = null;

  const report = (size: ElementSize): void => {
    if (size.width <= 0 || size.height <= 0) {
      return;
    }
    if (
      lastReported !== null &&
      lastReported.width === size.width &&
      lastReported.height === size.height
    ) {
      return;
    }
    lastReported = size;
    onChange(size);
  };

  const cancelPendingFrame = (): void => {
    if (pendingFrame !== null) {
      cancelAnimationFrame(pendingFrame);
      pendingFrame = null;
    }
  };

  const scheduleMeasure = (): void => {
    cancelPendingFrame();
    pendingFrame = requestAnimationFrame(() => {
      pendingFrame = null;
      report(measure(element));
    });
  };

  report(measure(element));

  if (typeof ResizeObserver === "undefined") {
    window.addEventListener("resize", scheduleMeasure);
    return () => {
      window.removeEventListener("resize", scheduleMeasure);
      cancelPendingFrame();
    };
  }

  const observer = new ResizeObserver(scheduleMeasure);
  observer.observe(element);
  return () => {
    observer.disconnect();
    cancelPendingFrame();
  };
};

/**
 * useElementSize returns the current size of the element held by `ref`, or
 * null until the first non-zero measurement. The element must be mounted when
 * the component's effects run, so the ref should be attached in the same
 * render.
 *
 * @param ref ref attached to the element to measure
 * @returns the latest non-zero size, or null if none has been measured yet
 */
export const useElementSize = (
  ref: RefObject<Element>,
): ElementSize | null => {
  const [size, setSize] = useState<ElementSize | null>(null);

  useEffect(() => {
    const element = ref.current;
    if (element === null) {
      return undefined;
    }
    return observeElementSize(element, setSize);
  }, [ref]);

  return size;
};
