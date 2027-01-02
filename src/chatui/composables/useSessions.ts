// Ported from AstrBot dashboard (MIT, CodedThemes); see src/chatui/LICENSE.
import { ref, computed, reactive } from 'vue';
import { isAxiosError } from 'axios';
import { chatApi } from '@/api/v1';
import { useToast } from '@/utils/toast';
import { useModuleI18n } from '../i18n/composables';
import { toUserMessage } from '../../main/services/errors';

export interface Session {
    session_id: string;
    display_name: string | null;
    updated_at: string;
    platform_id: string;
    creator: string;
    is_group: number;
    created_at: string;
}

export function useSessions(chatboxMode: boolean = false) {
    void chatboxMode;
    const sessions = ref<Session[]>([]);
    const sessionsPagination = reactive({
        page: 0,
        hasMore: false,
        loading: false,
        error: false,
        append: false,
    });
    let sessionsRequestId = 0;
    const selectedSessions = ref<string[]>([]);
    const currSessionId = ref('');
    const pendingSessionId = ref<string | null>(null);
    // 编辑标题相关
    const editTitleDialog = ref(false);
    const editingTitle = ref('');
    const editingSessionId = ref('');

    const toast = useToast();
    const { tm } = useModuleI18n('features/chat');

    // The instance API reports failures as `{ status, message }`; surface the
    // server's own reason when present and fall back to a locale message.
    function failureMessage(error: unknown, fallbackKey: string): string {
        if (isAxiosError(error)) {
            const message = error.response?.data?.message;
            if (typeof message === 'string' && message.trim() !== '') {
                return message;
            }
        }
        return tm(fallbackKey);
    }

    const getCurrentSession = computed(() => {
        if (!currSessionId.value) return null;
        return sessions.value.find(s => s.session_id === currSessionId.value);
    });

    async function getSessions(append = false) {
        if (append && (sessionsPagination.loading || !sessionsPagination.hasMore)) return;
        const requestId = ++sessionsRequestId;
        const lastPage = append ? sessionsPagination.page + 1 : Math.max(1, sessionsPagination.page);
        const loaded = append ? [...sessions.value] : [];
        sessionsPagination.loading = true;
        sessionsPagination.error = false;
        sessionsPagination.append = append;
        try {
            // Refresh the loaded range after mutations so older visible sessions stay accessible.
            for (let page = append ? lastPage : 1; page <= lastPage; page++) {
                const response = await chatApi.listSessions({ page, page_size: 30 });
                if (requestId !== sessionsRequestId) return;
                if (response.data.status !== 'ok') {
                    throw new Error(response.data.message || 'Failed to load sessions');
                }
                const payload = response.data.data as {
                    sessions: Session[];
                    page_size: number;
                    total: number;
                };
                loaded.push(...payload.sessions);
                const hasMore = page * payload.page_size < payload.total;
                if (page === lastPage || !hasMore) {
                    sessions.value = [...new Map(loaded.map(session => [session.session_id, session])).values()];
                    sessionsPagination.page = page;
                    sessionsPagination.hasMore = hasMore;
                    break;
                }
            }
        } catch (error: unknown) {
            if (requestId !== sessionsRequestId) return;
            sessionsPagination.error = true;
            console.error('加载会话列表失败', toUserMessage(error));
        } finally {
            if (requestId === sessionsRequestId) sessionsPagination.loading = false;
        }
    }

    async function deleteSession(sessionId: string) {
        try {
            const response = await chatApi.deleteSession(sessionId);
            if (response.data.status !== 'ok') {
                throw new Error(response.data.message || 'Failed to delete session');
            }
            await getSessions();
            if (currSessionId.value === sessionId) {
                currSessionId.value = '';
                selectedSessions.value = [];
            } else {
                selectedSessions.value = selectedSessions.value.filter(id => id !== sessionId);
            }
        } catch (error: unknown) {
            console.error('删除会话失败', toUserMessage(error));
            toast.error(failureMessage(error, 'conversation.deleteFailed'));
        }
    }

    function showEditTitleDialog(sessionId: string, title: string) {
        editingSessionId.value = sessionId;
        editingTitle.value = title || '';
        editTitleDialog.value = true;
    }

    async function saveTitle() {
        if (!editingSessionId.value) return;

        const trimmedTitle = editingTitle.value.trim();
        try {
            const response = await chatApi.updateSession(editingSessionId.value, {
                display_name: trimmedTitle,
            });
            if (response.data.status !== 'ok') {
                throw new Error(response.data.message || 'Failed to update session');
            }

            // 更新本地会话标题
            const session = sessions.value.find(s => s.session_id === editingSessionId.value);
            if (session) {
                session.display_name = trimmedTitle;
            }
            editTitleDialog.value = false;
        } catch (error: unknown) {
            console.error('重命名会话失败', toUserMessage(error));
            toast.error(failureMessage(error, 'conversation.displayNameUpdateFailed'));
        }
    }

    function updateSessionTitle(sessionId: string, title: string) {
        const session = sessions.value.find(s => s.session_id === sessionId);
        if (session) {
            session.display_name = title;
        }
    }

    function newChat(closeMobileSidebar?: () => void) {
        currSessionId.value = '';
        selectedSessions.value = [];

        if (closeMobileSidebar) {
            closeMobileSidebar();
        }
    }

    return {
        sessions,
        sessionsPagination,
        selectedSessions,
        currSessionId,
        pendingSessionId,
        editTitleDialog,
        editingTitle,
        editingSessionId,
        getCurrentSession,
        getSessions,
        deleteSession,
        showEditTitleDialog,
        saveTitle,
        updateSessionTitle,
        newChat
    };
}
