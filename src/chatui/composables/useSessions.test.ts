import { effectScope } from "vue";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { chatApi } from "@/api/v1";
import { useSessions } from "./useSessions";

const toastError = vi.hoisted(() => vi.fn());

vi.mock("@/api/v1", () => ({
  chatApi: {
    listSessions: vi.fn(),
    deleteSession: vi.fn(),
    updateSession: vi.fn(),
  },
}));
vi.mock("@/utils/toast", () => ({
  useToast: () => ({ error: toastError }),
}));
vi.mock("../i18n/composables", () => ({
  useModuleI18n: () => ({ tm: (key: string) => key }),
}));
vi.mock("../../main/services/errors", () => ({
  toUserMessage: (error: unknown) => String(error),
}));

const listSessions = vi.mocked(chatApi.listSessions);
const deleteSession = vi.mocked(chatApi.deleteSession);
const updateSession = vi.mocked(chatApi.updateSession);
const envelope = (status: string, data: unknown) =>
  ({ data: { status, data } }) as Awaited<ReturnType<typeof chatApi.listSessions>>;
let scope: ReturnType<typeof effectScope>;

beforeEach(() => {
  scope = effectScope();
  vi.spyOn(console, "error").mockImplementation(() => {});
  listSessions.mockResolvedValue(
    envelope("ok", { sessions: [], page_size: 30, total: 0 }),
  );
  deleteSession.mockResolvedValue(envelope("ok", null));
  updateSession.mockResolvedValue(envelope("ok", null));
});

afterEach(() => {
  scope.stop();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

it("keeps the active conversation when deleting another one", async () => {
  const sessions = scope.run(() => useSessions())!;
  sessions.currSessionId.value = "current";
  sessions.selectedSessions.value = ["deleted", "current"];

  await sessions.deleteSession("deleted");

  expect(sessions.currSessionId.value).toBe("current");
  expect(sessions.selectedSessions.value).toEqual(["current"]);
});

it("clears the active conversation when deleting it", async () => {
  const sessions = scope.run(() => useSessions())!;
  sessions.currSessionId.value = "current";
  sessions.selectedSessions.value = ["current"];

  await sessions.deleteSession("current");

  expect(sessions.currSessionId.value).toBe("");
  expect(sessions.selectedSessions.value).toEqual([]);
});

it("keeps local selection when the delete returns an error envelope", async () => {
  deleteSession.mockResolvedValue(
    envelope("error", null),
  );
  const sessions = scope.run(() => useSessions())!;
  sessions.currSessionId.value = "current";
  sessions.selectedSessions.value = ["deleted", "current"];

  await sessions.deleteSession("deleted");

  expect(sessions.currSessionId.value).toBe("current");
  expect(sessions.selectedSessions.value).toEqual(["deleted", "current"]);
  expect(listSessions).not.toHaveBeenCalled();
});

it("updates the local title and closes the dialog when rename succeeds", async () => {
  const sessions = scope.run(() => useSessions())!;
  sessions.sessions.value = [
    {
      session_id: "s1",
      display_name: "Old title",
      updated_at: "",
      platform_id: "",
      creator: "",
      is_group: 0,
      created_at: "",
    },
  ];
  sessions.showEditTitleDialog("s1", "Old title");
  sessions.editingTitle.value = "  New title  ";

  await sessions.saveTitle();

  expect(updateSession).toHaveBeenCalledWith("s1", { display_name: "New title" });
  expect(sessions.sessions.value[0].display_name).toBe("New title");
  expect(sessions.editTitleDialog.value).toBe(false);
  expect(toastError).not.toHaveBeenCalled();
});

it("keeps the local title and dialog when rename returns an error envelope", async () => {
  updateSession.mockResolvedValue({
    data: { status: "error", message: "rename denied", data: null },
  } as Awaited<ReturnType<typeof chatApi.updateSession>>);
  const sessions = scope.run(() => useSessions())!;
  sessions.sessions.value = [
    {
      session_id: "s1",
      display_name: "Old title",
      updated_at: "",
      platform_id: "",
      creator: "",
      is_group: 0,
      created_at: "",
    },
  ];
  sessions.showEditTitleDialog("s1", "Old title");
  sessions.editingTitle.value = "New title";

  await sessions.saveTitle();

  expect(sessions.sessions.value[0].display_name).toBe("Old title");
  expect(sessions.editTitleDialog.value).toBe(true);
  expect(toastError).toHaveBeenCalledWith("conversation.displayNameUpdateFailed");
});
