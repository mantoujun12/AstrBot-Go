import { effectScope, ref } from "vue";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ChatUploadFile } from "../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/chatservice.js";
import { useMediaHandling } from "./useMediaHandling";

vi.mock("../../bindings/github.com/mantoujun12/AstrBot-Go/internal/launcher/service/chatservice.js", { spy: true });
vi.mock("@/i18n/composables", () => ({
  useModuleI18n: () => ({ tm: (key: string) => key }),
}));

const ipc = vi.mocked(ChatUploadFile);
const uploaded = { attachment_id: "attachment", filename: "stored", type: "image" };
let scope: ReturnType<typeof effectScope>;

beforeEach(() => {
  scope = effectScope();
  ipc.mockReset();
  vi.stubGlobal("URL", class extends URL {
    static createObjectURL = vi.fn(() => "blob:preview");
    static revokeObjectURL = vi.fn();
  });
});

afterEach(() => {
  scope.stop();
  vi.unstubAllGlobals();
});

it("discards an entire selection if the target changes during conversion", async () => {
  const target = ref("original");
  const media = scope.run(() => useMediaHandling(target))!;
  const bytes = Promise.withResolvers<ArrayBuffer>();
  const first = new File(["first"], "paste.txt", { type: "text/plain" });
  vi.spyOn(first, "arrayBuffer").mockReturnValue(bytes.promise);
  const second = new File(["second"], "selected.txt");
  const readSecond = vi.spyOn(second, "arrayBuffer");

  const pending = media.handleFilesSelected([first, second]);
  target.value = "replacement";
  target.value = "original";
  bytes.resolve(new ArrayBuffer(0));
  await pending;

  expect(ipc).not.toHaveBeenCalled();
  expect(readSecond).not.toHaveBeenCalled();
  expect(media.activeUploadViews.value).toEqual([]);
});

it("keeps the original IPC recipient and discards stale clipboard results and queued images", async () => {
  const target = ref("original");
  const media = scope.run(() => useMediaHandling(target))!;
  const response = Promise.withResolvers<typeof uploaded>();
  ipc.mockReturnValueOnce(response.promise);
  const pasted = ["first.png", "second.png"].map(
    (name) => new File(["image"], name, { type: "image/png" }),
  );
  const readSecond = vi.spyOn(pasted[1], "arrayBuffer");
  const pending = media.handlePaste({
    clipboardData: {
      items: pasted.map((file) => ({ type: file.type, getAsFile: () => file })),
    },
  } as unknown as ClipboardEvent);

  await vi.waitFor(() => {
    expect(ipc).toHaveBeenCalledWith(
      "original",
      "first.png",
      "image/png",
      expect.any(String),
    );
  });
  target.value = "replacement";
  response.resolve(uploaded);
  await pending;

  expect(ipc).toHaveBeenCalledTimes(1);
  expect(readSecond).not.toHaveBeenCalled();
  expect(media.stagedFiles.value).toEqual([]);
  expect(URL.createObjectURL).not.toHaveBeenCalled();
});

it("discards a retry that is still converting when the chat unmounts", async () => {
  const media = scope.run(() => useMediaHandling(ref("original")))!;
  ipc.mockRejectedValueOnce(new Error("Upload failed"));
  const file = new File(["content"], "selected.txt");
  await media.handleFilesSelected([file]);
  expect(media.failedUploadViews.value).toHaveLength(1);

  const bytes = Promise.withResolvers<ArrayBuffer>();
  vi.spyOn(file, "arrayBuffer").mockReturnValue(bytes.promise);
  const retry = media.retryFailedUpload(0);
  scope.stop();
  bytes.resolve(new ArrayBuffer(0));
  await retry;

  expect(ipc).toHaveBeenCalledTimes(1);
  expect(media.failedUploadViews.value).toEqual([]);
});
