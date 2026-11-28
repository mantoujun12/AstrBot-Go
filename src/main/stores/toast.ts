import { ref } from "vue";
import { parseBackendError } from "../services/errors";

export type ToastType = "success" | "error" | "info" | "warning";

const message = ref("");
const detail = ref<string | null>(null);
const type = ref<ToastType>("success");
const visible = ref(false);
const sequence = ref(0);

export function showToast(
  text: string,
  toastType: ToastType = "success",
  toastDetail: string | null = null,
): void {
  message.value = text;
  type.value = toastType;
  detail.value =
    toastDetail !== null && toastDetail.trim() !== "" ? toastDetail : null;
  sequence.value += 1;
  visible.value = true;
}

export function showErrorToast(error: unknown): void {
  const parsed = parseBackendError(error);
  showToast(parsed.message, "error", parsed.logTail);
}

export function useToastStore() {
  return {
    message,
    detail,
    type,
    visible,
    sequence,
    showToast,
    showErrorToast,
  };
}