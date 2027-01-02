import { beforeEach, describe, expect, it, vi } from "vitest";

const { updateSession, toast } = vi.hoisted(() => ({
    updateSession: vi.fn(),
    toast: { error: vi.fn(), success: vi.fn(), info: vi.fn(), warning: vi.fn(), toast: vi.fn() },
}));

vi.mock("@/api/v1", () => ({
    chatApi: {
        updateSession,
        deleteSession: vi.fn(),
        listSessions: vi.fn(),
    },
}));
vi.mock("@/utils/toast", () => ({ useToast: () => toast }));
vi.mock("@/i18n/composables", () => ({
    useModuleI18n: () => ({ tm: (key: string) => key }),
}));
vi.mock("../../main/services/errors", () => ({
    toUserMessage: (error: unknown) => (error instanceof Error ? error.message : String(error)),
}));

import { useSessions } from "./useSessions";

function sessionsWithTitle() {
    const sessions = useSessions();
    sessions.sessions.value = [
        { session_id: "s1", display_name: "Old", updated_at: "", platform_id: "", creator: "", is_group: 0, created_at: "" },
    ];
    sessions.showEditTitleDialog("s1", "Old");
    sessions.editingTitle.value = "New";
    return sessions;
}

beforeEach(() => {
    updateSession.mockReset();
    toast.error.mockReset();
});

describe("useSessions saveTitle", () => {
    it("keeps the local title and dialog open when the dashboard returns an error envelope", async () => {
        const sessions = sessionsWithTitle();
        updateSession.mockResolvedValue({
            data: { status: "error", message: "session not found", data: null },
        });

        await sessions.saveTitle();

        expect(updateSession).toHaveBeenCalledWith("s1", { display_name: "New" });
        expect(sessions.sessions.value[0].display_name).toBe("Old");
        expect(sessions.editTitleDialog.value).toBe(true);
        expect(toast.error).toHaveBeenCalledWith("conversation.displayNameUpdateFailed");
    });

    it("updates the local title and closes the dialog on success", async () => {
        const sessions = sessionsWithTitle();
        updateSession.mockResolvedValue({ data: { status: "ok", message: null, data: null } });

        await sessions.saveTitle();

        expect(sessions.sessions.value[0].display_name).toBe("New");
        expect(sessions.editTitleDialog.value).toBe(false);
        expect(toast.error).not.toHaveBeenCalled();
    });
});
