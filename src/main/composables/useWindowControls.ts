// Shared window-control cluster logic for the custom (non-macOS) title bar
// buttons. Both windows — the launcher's AppTitleBar and the chat island's
// teleported cluster — consume this composable on top of the
// services/windowControls.ts invoke layer.
//
// macOS keeps its native traffic lights, so the custom cluster is hidden
// there and no maximize state or resize listener is set up.

import { onBeforeUnmount, onMounted, ref } from "vue";
import { toUserMessage } from "../services/errors";
import {
  closeWindow,
  isWindowMaximized,
  minimizeWindow,
  onWindowResize,
  showSnapOverlay,
  toggleMaximizeWindow,
} from "../services/windowControls";

export function useWindowControls() {
  const isMac = navigator.userAgent.includes("Mac");

  const isMaximized = ref(false);
  let snapOverlayTimer: ReturnType<typeof setTimeout> | undefined;
  let unlistenResize: (() => void) | undefined;
  let isMounted = true;

  async function updateMaximizedState() {
    try {
      isMaximized.value = await isWindowMaximized();
    } catch (error: unknown) {
      console.error("读取窗口状态失败", toUserMessage(error));
    }
  }

  async function runWindowAction(action: () => Promise<void>) {
    try {
      await action();
    } catch (error: unknown) {
      console.error("窗口操作失败", toUserMessage(error));
    }
  }

  function minimize() {
    cancelSnapOverlay();
    void runWindowAction(minimizeWindow);
  }

  function toggleMaximize() {
    cancelSnapOverlay();
    void runWindowAction(async () => {
      await toggleMaximizeWindow();
      await updateMaximizedState();
    });
  }

  function close() {
    cancelSnapOverlay();
    void runWindowAction(closeWindow);
  }

  function cancelSnapOverlay() {
    if (snapOverlayTimer !== undefined) {
      clearTimeout(snapOverlayTimer);
      snapOverlayTimer = undefined;
    }
  }

  function scheduleSnapOverlay() {
    cancelSnapOverlay();
    snapOverlayTimer = setTimeout(() => {
      snapOverlayTimer = undefined;
      void runWindowAction(showSnapOverlay);
    }, 620);
  }

  onMounted(async () => {
    if (isMac) {
      return;
    }
    await updateMaximizedState();

    try {
      const unlisten = await onWindowResize(() => {
        void updateMaximizedState();
      });

      if (isMounted) {
        unlistenResize = unlisten;
      } else {
        unlisten();
      }
    } catch (error: unknown) {
      console.error("监听窗口状态失败", toUserMessage(error));
    }
  });

  onBeforeUnmount(() => {
    isMounted = false;
    cancelSnapOverlay();
    unlistenResize?.();
  });

  return {
    isMac,
    isMaximized,
    minimize,
    toggleMaximize,
    close,
    cancelSnapOverlay,
    scheduleSnapOverlay,
    runWindowAction,
  };
}
