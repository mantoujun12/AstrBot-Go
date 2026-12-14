<!-- coderabbit-ai-generated:v1 -->

# UI comparison

Cloud Chromium captured the base revision `0eaa7068533a276f3abd52ab39bdbd13b50f2cc1` and the refactor at matching route, theme, and viewport. The left column shows the base; the right column shows the refactor.

- [Light, 1440 × 900](light-before-after.png)
- [Dark, 960 × 720](dark-before-after.png)

The 20 comparisons cover Overview, Instances, Versions, Backups, Tasks, Logs, Extensions, Settings, Chat, and the tray. Twelve pairs are pixel identical; across all pairs, four pixels differ by more than 5 out of 255 in any color channel. The largest difference is 9 out of 255.

`pnpm build` passed, and `pnpm test` passed all 175 frontend tests. In Chromium, pressing Enter on the Scheduled tab and clicking between Skills and Plugins switched the panels as expected.

Browser preview does not provide the Tauri backend. Native window materials, live instance data, populated plugin cards and chat messages were outside this screenshot run.
