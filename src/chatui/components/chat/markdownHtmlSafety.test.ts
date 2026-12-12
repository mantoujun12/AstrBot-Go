import { MarkdownRender } from "markstream-vue";
import { createApp, h, nextTick } from "vue";
import { describe, expect, it } from "vitest";

describe("chat Markdown HTML", () => {
  it.each([
    {
      surface: "reply",
      customId: "chat-message",
      customHtmlTags: ["ref", "html-genui"],
      content: 'Reply with <span title="retained" /onclick="">inline HTML</span>.',
    },
    {
      surface: "reasoning",
      content: '<div title="retained" /onclick="">Block HTML</div>',
    },
  ])("drops malformed attribute names in $surface", async (testCase) => {
    const host = document.createElement("div");
    const app = createApp({
      render: () =>
        h(MarkdownRender, {
          content: testCase.content,
          customId: testCase.customId,
          customHtmlTags: testCase.customHtmlTags,
          final: true,
          maxLiveNodes: 0,
          nodeVirtual: false,
        }),
    });

    try {
      app.mount(host);
      await nextTick();

      expect(host.querySelector('[title="retained"]')).not.toBeNull();
      expect(host.querySelector("[onclick]")).toBeNull();
    } finally {
      app.unmount();
    }
  });
});
