# Telegram Workspace screenshots

Screenshots of the `telegram_dashboard` MCP App (`internal/mcpui/workspace.html`),
for the connector directory carousel and for review. All data is synthetic
(personas Alice, Bob, Carol, Dana).

Regenerate them from the fixture host:

```bash
cd internal/mcpui && python3 -m http.server 8772 --bind 127.0.0.1
```

Then open `http://127.0.0.1:8772/testdata/workspace_host.html` with query
parameters `theme=light|dark`, `locale=<BCP 47>`, `mode=inline|fullscreen`,
`tab=overview|inbox|search|security`, `open=<peer id>`, `query=<search>`,
`width=<px>` (fixed app width), `styles=0` (no host style variables) or
`delay=-1` (keep the loading skeleton). Headless Chrome:

```bash
"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" --headless=new \
  --hide-scrollbars --force-device-scale-factor=2 --window-size=1100,640 \
  --virtual-time-budget=4000 --screenshot=overview-light-wide.png \
  "http://127.0.0.1:8772/testdata/workspace_host.html?theme=light"
```

Headless Chrome has a minimum window width of about 500px; for narrow shots
use `--window-size=500,...` with `width=390` and crop to the app width.
