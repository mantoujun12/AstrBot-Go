import { computed, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import {
  NETWORK_SOURCES,
  defaultNetworkSourceValues,
  isAccelerationApplied,
  recommendedNetworkSourceValues,
  type NetworkSourceKey,
} from "../constants/networkSources";
import {
  saveAllowLocalDnsProbe,
  saveGithubProxy,
  saveNodejsMirror,
  saveNpmRegistry,
  saveProxy,
  savePypiMirror,
  savePythonMirror,
  saveUvMirror,
} from "../services/config";
import { toUserMessage } from "../services/errors";
import {
  testHttpProxy,
  type NetworkProbeResult,
} from "../services/network";
import { useLauncherStore } from "../stores/launcher";
import { showErrorToast, showToast } from "../stores/toast";
import type { AppConfig } from "../types/launcher";

export function useNetworkSettings() {
  const { t, locale } = useI18n();
  const { config, refresh } = useLauncherStore();

  const proxyForm = reactive({ url: "", port: "", username: "", password: "" });
  const proxyDirty = ref(false);
  const clearProxyPassword = ref(false);
  const proxySaving = ref(false);
  const proxyTesting = ref(false);
  const proxyTestResult = ref<NetworkProbeResult | null>(null);
  const proxyTestError = ref("");
  const allowLocalDnsProbe = ref(false);
  const allowLocalDnsProbeSaving = ref(false);

  const networkDrafts = reactive<Record<NetworkSourceKey, string>>({
    github: "",
    pypi: "",
    nodejs: "",
    npm: "",
    python: "",
    uv: "",
  });
  const networkDirty = reactive<Record<NetworkSourceKey, boolean>>({
    github: false,
    pypi: false,
    nodejs: false,
    npm: false,
    python: false,
    uv: false,
  });
  const networkSaving = reactive<Record<NetworkSourceKey, boolean>>({
    github: false,
    pypi: false,
    nodejs: false,
    npm: false,
    python: false,
    uv: false,
  });

  const networkFields: Record<NetworkSourceKey, keyof AppConfig> = {
    github: "github_proxy",
    pypi: "pypi_mirror",
    nodejs: "nodejs_mirror",
    npm: "npm_registry",
    python: "python_mirror",
    uv: "uv_mirror",
  };
  const networkSaveHandlers: Record<
    NetworkSourceKey,
    (value: string) => Promise<void>
  > = {
    github: saveGithubProxy,
    pypi: savePypiMirror,
    nodejs: saveNodejsMirror,
    npm: saveNpmRegistry,
    python: savePythonMirror,
    uv: saveUvMirror,
  };

  const proxyChanged = computed(() => {
    const value = config.value;
    if (!value) return false;
    return (
      proxyForm.url !== value.proxy_url ||
      proxyForm.port !== value.proxy_port ||
      proxyForm.username !== value.proxy_username ||
      proxyForm.password !== "" ||
      clearProxyPassword.value
    );
  });

  function markProxyDirty(): void {
    proxyDirty.value = true;
    proxyTestResult.value = null;
    proxyTestError.value = "";
  }

  function changeProxyPasswordClear(value: unknown): void {
    clearProxyPassword.value = value === true;
    if (clearProxyPassword.value) proxyForm.password = "";
    markProxyDirty();
  }

  function setNetworkDraft(key: NetworkSourceKey, value: string): void {
    networkDrafts[key] = value;
    const current = config.value;
    networkDirty[key] =
      current !== null && value !== current[networkFields[key]];
  }

  async function saveNetworkSource(key: NetworkSourceKey): Promise<void> {
    if (networkSaving[key] || !networkDirty[key]) return;

    networkSaving[key] = true;
    const snapshot = networkDrafts[key];
    try {
      await networkSaveHandlers[key](snapshot);
      await refresh();
      const current = config.value;
      const saved = current?.[networkFields[key]];
      // Only adopt the saved value if the draft was not edited while saving.
      if (networkDrafts[key] === snapshot && typeof saved === "string") {
        networkDrafts[key] = saved;
      }
      networkDirty[key] =
        current !== null && networkDrafts[key] !== current[networkFields[key]];
      showToast(t("settings.saved"));
    } catch (cause) {
      showErrorToast(cause);
    } finally {
      networkSaving[key] = false;
    }
  }

  async function saveProxyForm(): Promise<void> {
    if (proxySaving.value || !proxyChanged.value) return;

    proxySaving.value = true;
    try {
      await saveProxy({
        proxyUrl: proxyForm.url,
        proxyPort: proxyForm.port,
        proxyUsername: proxyForm.username,
        proxyPassword: proxyForm.password,
        clearProxyPassword: clearProxyPassword.value,
      });
      proxyForm.password = "";
      clearProxyPassword.value = false;
      proxyDirty.value = false;
      await refresh();
      showToast(t("settings.saved"));
    } catch (cause) {
      showErrorToast(cause);
    } finally {
      proxySaving.value = false;
    }
  }

  async function runProxyTest(): Promise<void> {
    if (proxyTesting.value || clearProxyPassword.value) return;

    proxyTesting.value = true;
    proxyTestError.value = "";
    try {
      proxyTestResult.value = await testHttpProxy({
        proxyUrl: proxyForm.url,
        proxyPort: proxyForm.port,
        proxyUsername: proxyForm.username,
        proxyPassword: proxyForm.password,
      });
    } catch (cause) {
      proxyTestResult.value = null;
      proxyTestError.value = toUserMessage(cause);
    } finally {
      proxyTesting.value = false;
    }
  }

  async function changeAllowLocalDnsProbe(value: unknown): Promise<void> {
    if (typeof value !== "boolean" || allowLocalDnsProbeSaving.value) return;

    const previous = allowLocalDnsProbe.value;
    allowLocalDnsProbe.value = value;
    allowLocalDnsProbeSaving.value = true;
    try {
      await saveAllowLocalDnsProbe(value);
      await refresh();
    } catch (cause) {
      allowLocalDnsProbe.value = previous;
      showErrorToast(cause);
    } finally {
      allowLocalDnsProbeSaving.value = false;
    }
  }

  function syncNetworkForms(value: AppConfig | null): void {
    if (!value) return;
    if (!allowLocalDnsProbeSaving.value) {
      allowLocalDnsProbe.value = value.allow_local_dns_probe;
    }
    if (!proxyDirty.value) {
      proxyForm.url = value.proxy_url;
      proxyForm.port = value.proxy_port;
      proxyForm.username = value.proxy_username;
      proxyForm.password = "";
      clearProxyPassword.value = false;
    }
    for (const definition of NETWORK_SOURCES) {
      if (!networkDirty[definition.key]) {
        networkDrafts[definition.key] = value[definition.configField];
      }
    }
  }

  const accelerationSaving = ref(false);
  const accelerationEnabled = computed(() => {
    const value = config.value;
    if (!value) return false;
    const values = {} as Record<NetworkSourceKey, string>;
    for (const definition of NETWORK_SOURCES) {
      values[definition.key] = value[definition.configField];
    }
    return isAccelerationApplied(values);
  });

  async function changeAcceleration(value: unknown): Promise<void> {
    if (typeof value !== "boolean" || accelerationSaving.value) return;
    if (value === accelerationEnabled.value) return;

    const targets = value
      ? recommendedNetworkSourceValues()
      : defaultNetworkSourceValues();
    accelerationSaving.value = true;
    const failed: string[] = [];
    try {
      // Sequential saves keep each source's own validation; a failing source
      // must not block the rest and is reported by name afterwards.
      for (const definition of NETWORK_SOURCES) {
        try {
          await networkSaveHandlers[definition.key](targets[definition.key]);
        } catch {
          failed.push(t(definition.titleKey));
        }
      }
      await refresh();
      if (failed.length > 0) {
        const separator =
          locale.value === "zh-CN" || locale.value === "ja-JP" ? "、" : ", ";
        showToast(
          t("settings.network.accelerationFailed", {
            sources: failed.join(separator),
          }),
          "error",
        );
      } else {
        showToast(t("settings.saved"));
      }
    } finally {
      accelerationSaving.value = false;
    }
  }

  return {
    proxyForm,
    clearProxyPassword,
    proxySaving,
    proxyTesting,
    proxyTestResult,
    proxyTestError,
    allowLocalDnsProbe,
    allowLocalDnsProbeSaving,
    networkDrafts,
    networkDirty,
    networkSaving,
    proxyChanged,
    accelerationSaving,
    accelerationEnabled,
    markProxyDirty,
    changeProxyPasswordClear,
    setNetworkDraft,
    saveNetworkSource,
    saveProxyForm,
    runProxyTest,
    changeAllowLocalDnsProbe,
    syncNetworkForms,
    changeAcceleration,
  };
}
