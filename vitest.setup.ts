import { afterAll } from "vitest";

// Importing @wailsio/runtime in a jsdom test file starts a short-lived
// window.setInterval poll for drag-handler setup (see drag.js). If the test
// file finishes before that first tick, jsdom tears the environment down and
// the callback throws "ReferenceError: window is not defined" after the tests
// have passed. Track and clear window intervals before teardown.
if (typeof window !== "undefined") {
  const activeIntervals = new Set<number>();
  const setIntervalImpl = window.setInterval.bind(window);
  const clearIntervalImpl = window.clearInterval.bind(window);

  window.setInterval = ((
    handler: TimerHandler,
    timeout?: number,
    ...args: unknown[]
  ) => {
    const id = setIntervalImpl(handler, timeout, ...args);
    activeIntervals.add(id);
    return id;
  }) as typeof window.setInterval;

  window.clearInterval = ((id?: number) => {
    if (id !== undefined) {
      activeIntervals.delete(id);
    }
    clearIntervalImpl(id);
  }) as typeof window.clearInterval;

  afterAll(() => {
    for (const id of activeIntervals) {
      clearIntervalImpl(id);
    }
    activeIntervals.clear();
  });
}
