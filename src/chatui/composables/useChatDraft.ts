import { onBeforeUnmount, onMounted, ref, watch, type Ref } from "vue";
import { readChatDraft, writeChatDraft } from "@/utils/chatDraftStorage";

const DRAFT_SAVE_DELAY_MS = 300;

export function useChatDraft(currentSessionId: Ref<string>) {
  const draft = ref(readChatDraft(currentSessionId.value));
  let activeDraftSessionId = currentSessionId.value;
  let draftSaveTimer: number | null = null;

  function cancelPendingSave(): void {
    if (draftSaveTimer !== null) {
      window.clearTimeout(draftSaveTimer);
      draftSaveTimer = null;
    }
  }

  function flushDraft(): void {
    cancelPendingSave();
    writeChatDraft(activeDraftSessionId, draft.value);
  }

  function clearDraft(draftSessionId: string): void {
    cancelPendingSave();
    writeChatDraft(draftSessionId, "");
    writeChatDraft(activeDraftSessionId, "");
    draft.value = "";
  }

  watch(draft, (value) => {
    cancelPendingSave();
    const sessionId = activeDraftSessionId;
    draftSaveTimer = window.setTimeout(() => {
      writeChatDraft(sessionId, value);
      draftSaveTimer = null;
    }, DRAFT_SAVE_DELAY_MS);
  });

  watch(currentSessionId, (sessionId) => {
    flushDraft();
    activeDraftSessionId = sessionId;
    draft.value = readChatDraft(sessionId);
  });

  onMounted(() => {
    window.addEventListener("beforeunload", flushDraft);
  });

  onBeforeUnmount(() => {
    flushDraft();
    window.removeEventListener("beforeunload", flushDraft);
  });

  return {
    draft,
    getActiveDraftSessionId: () => activeDraftSessionId,
    clearDraft,
  };
}
