// Ported from AstrBot dashboard (MIT, CodedThemes); see src/chatui/LICENSE.
import { computed, onScopeDispose, ref, shallowRef, watch, type Ref } from "vue";
import { useModuleI18n } from "@/i18n/composables";
import {
  uploadChatFile,
  type ChatUploadedFile,
} from "../../main/services/chat";
import { toUserMessage } from "../../main/services/errors";

const MAX_UPLOAD_BYTES = 32 * 1024 * 1024;

export interface FailedUploadView {
  name: string;
  error: string;
}

export interface ActiveUploadView {
  name: string;
}

export interface StagedFileInfo {
  attachment_id: string;
  filename: string;
  original_name: string;
  url: string;
  type: string;
  signature?: string;
}

interface ActiveUploadEntry {
  file: File;
  signature: string;
}

interface FailedUploadEntry extends ActiveUploadEntry {
  error: string;
}

function fileSignature(file: File): string {
  return `${file.name}:${file.size}:${file.type}:${file.lastModified}`;
}

async function fileToBase64(file: File): Promise<string> {
  const bytes = new Uint8Array(await file.arrayBuffer());
  let binary = "";
  for (let offset = 0; offset < bytes.length; offset += 0x8000) {
    binary += String.fromCharCode(...bytes.subarray(offset, offset + 0x8000));
  }
  return btoa(binary);
}

export function useMediaHandling(instance: Ref<string | null> | undefined) {
  const { tm } = useModuleI18n("features/chat");
  // The host mounts a fresh Chat for each target. Pending work belongs to this mount.
  const instanceId = instance?.value;
  let disposed = false;
  const stagedFiles = ref<StagedFileInfo[]>([]);
  const failedUploads = shallowRef<FailedUploadEntry[]>([]);
  const activeUploads = shallowRef<ActiveUploadEntry[]>([]);

  const failedUploadViews = computed<FailedUploadView[]>(() =>
    failedUploads.value.map((entry) => ({
      name: entry.file.name,
      error: entry.error,
    })),
  );
  const activeUploadViews = computed<ActiveUploadView[]>(() =>
    activeUploads.value.map((entry) => ({ name: entry.file.name })),
  );

  function isDuplicate(signature: string): boolean {
    return (
      activeUploads.value.some((entry) => entry.signature === signature) ||
      failedUploads.value.some((entry) => entry.signature === signature) ||
      stagedFiles.value.some((file) => file.signature === signature)
    );
  }

  function stageUploaded(
    file: File,
    uploaded: ChatUploadedFile,
    signature: string,
  ): StagedFileInfo {
    const staged = {
      attachment_id: uploaded.attachment_id,
      filename: uploaded.filename,
      original_name: file.name,
      url: URL.createObjectURL(file),
      type: uploaded.type,
      signature,
    };
    stagedFiles.value.push(staged);
    return staged;
  }

  async function uploadStagedFile(
    file: File,
  ): Promise<StagedFileInfo | undefined> {
    if (!instanceId || disposed) return undefined;
    const signature = fileSignature(file);
    if (isDuplicate(signature)) return undefined;
    if (file.size > MAX_UPLOAD_BYTES) {
      failedUploads.value = [
        ...failedUploads.value,
        { file, signature, error: tm("input.uploadTooLarge") },
      ];
      return undefined;
    }

    const entry: ActiveUploadEntry = { file, signature };
    activeUploads.value = [...activeUploads.value, entry];
    try {
      const base64 = await fileToBase64(file);
      if (disposed) return undefined;
      const uploaded = await uploadChatFile(instanceId, {
        filename: file.name,
        contentType: file.type || "application/octet-stream",
        base64,
      });
      if (disposed) return undefined;
      return stageUploaded(file, uploaded, signature);
    } catch (error) {
      if (disposed) return undefined;
      failedUploads.value = [
        ...failedUploads.value,
        { file, signature, error: toUserMessage(error) },
      ];
      return undefined;
    } finally {
      if (!disposed) {
        activeUploads.value = activeUploads.value.filter((item) => item !== entry);
      }
    }
  }

  async function handleFilesSelected(files: FileList | File[]): Promise<void> {
    for (const file of Array.from(files)) {
      if (disposed) break;
      await uploadStagedFile(file);
    }
  }

  function handlePaste(event: ClipboardEvent): Promise<void> | undefined {
    const items = event.clipboardData?.items;
    if (!items || !instanceId || disposed) return;
    const files: File[] = [];
    for (const item of items) {
      if (!item.type.startsWith("image/")) continue;
      const file = item.getAsFile();
      if (file) files.push(file);
    }
    return handleFilesSelected(files);
  }

  function revokePreview(file: StagedFileInfo): void {
    if (file.url.startsWith("blob:")) URL.revokeObjectURL(file.url);
  }

  function removeImage(index: number): void {
    let imageIndex = 0;
    const target = stagedFiles.value.findIndex((file) => {
      if (file.type !== "image") return false;
      return imageIndex++ === index;
    });
    if (target < 0) return;
    revokePreview(stagedFiles.value[target]);
    stagedFiles.value.splice(target, 1);
  }

  function removeAudio(): void {
    for (let index = stagedFiles.value.length - 1; index >= 0; index -= 1) {
      if (stagedFiles.value[index].type !== "record") continue;
      revokePreview(stagedFiles.value[index]);
      stagedFiles.value.splice(index, 1);
    }
  }

  function removeFile(index: number): void {
    let fileIndex = 0;
    const target = stagedFiles.value.findIndex((file) => {
      if (file.type === "image" || file.type === "record") return false;
      return fileIndex++ === index;
    });
    if (target < 0) return;
    revokePreview(stagedFiles.value[target]);
    stagedFiles.value.splice(target, 1);
  }

  async function retryFailedUpload(
    index: number,
  ): Promise<StagedFileInfo | undefined> {
    const entry = failedUploads.value[index];
    if (!entry) return undefined;
    failedUploads.value = failedUploads.value.filter((item) => item !== entry);
    return uploadStagedFile(entry.file);
  }

  function discardFailedUpload(index: number): void {
    const entry = failedUploads.value[index];
    if (!entry) return;
    failedUploads.value = failedUploads.value.filter((item) => item !== entry);
  }

  function clearStaged(options: { revokeUrls?: boolean } = {}): void {
    if (options.revokeUrls !== false) {
      stagedFiles.value.forEach(revokePreview);
    }
    stagedFiles.value = [];
  }

  function cleanupMediaCache(): void {
    disposed = true;
    activeUploads.value = [];
    failedUploads.value = [];
    clearStaged();
  }

  if (instance) watch(instance, cleanupMediaCache, { flush: "sync" });
  onScopeDispose(cleanupMediaCache);

  const stagedImagesUrl = computed(() =>
    stagedFiles.value
      .filter((file) => file.type === "image")
      .map((file) => file.url),
  );
  const stagedAudioUrl = computed(
    () => stagedFiles.value.find((file) => file.type === "record")?.url || "",
  );
  const stagedNonImageFiles = computed(() =>
    stagedFiles.value.filter(
      (file) => file.type !== "image" && file.type !== "record",
    ),
  );

  return {
    stagedFiles,
    stagedImagesUrl,
    stagedAudioUrl,
    stagedNonImageFiles,
    failedUploadViews,
    activeUploadViews,
    handleFilesSelected,
    handlePaste,
    removeImage,
    removeAudio,
    removeFile,
    retryFailedUpload,
    discardFailedUpload,
    clearStaged,
  };
}
