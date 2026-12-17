# OrbiPin examples

Both examples are ordinary Programs deployed through the public API — nothing about them is built into the server, web dashboard or Apple client.

## Deploy

```sh
export ORBIPIN_URL=http://127.0.0.1:8787
export ORBIPIN_TOKEN="$(cat data/bootstrap-token)"

# Create an agent token for your agent (optional; admin token also works)
node examples/deploy.mjs campus-schedule --config "$(cat examples/campus-schedule/schedule.json)"
node examples/deploy.mjs github-release --config '{"repo":"oines/astral","workflow":"release.yml"}'
```

`--config` sends a manual run with `{ payload: { config } }`; the program stores it in its own state.

## campus-schedule

A widget (`key: widget`) always shows the next or current class. A Live Activity (`key: live`, presentation `live_activity`) starts when the lead window opens, updates the classroom on change, switches to an end-of-class countdown when the class begins, and ends when the class ends. `我到了` is an interactive widget/Live Activity button backed by an `action` trigger.

Config fields:

```json
{
  "courses": [
    {
      "id": "ai-basics",
      "title": "人工智能技术基础",
      "shortTitle": "人工智能",
      "location": "A302",
      "start": "2026-12-17T14:00:00+08:00",
      "end": "2026-12-17T14:45:00+08:00"
    }
  ],
  "icsUrl": "",
  "earlyMinutes": 10,
  "firstClassEarlyMinutes": 20,
  "firstClassBeforeHour": 8,
  "utcOffsetMinutes": 480,
  "demoClockOffsetMs": 0
}
```

- `courses` are explicit overrides and demo data; `icsUrl` fetches and merges an ICS calendar (add its host to `permissions.http`). ICS parsing supports UTC (`Z`), floating and date values; `TZID` values use `utcOffsetMinutes` — review before pointing at production calendars.
- `demoClockOffsetMs` shifts the program clock for compressed demos; cards show a `测试时钟` badge whenever it is non-zero.
- Changing `location` for the same course id updates the card and Live Activity; the previous room is kept in `原教室 …`.
- If the ICS source fails, the card keeps the last cached data and shows `同步中断` with the last sync time.

## github-release

Polls a GitHub Actions workflow run. While it runs, the card and Live Activity show the project, current stage/step and completed jobs (`Jobs 3/8`). A failed run shows the failing job and step plus `重试失败` (calls `rerun-failed-jobs`) and `查看日志`. A successful run ends the card.

Config fields:

```json
{
  "repo": "oines/astral",
  "workflow": "release.yml",
  "apiBaseUrl": "https://api.github.com",
  "tokenSecret": "GITHUB_TOKEN",
  "projectName": "astral"
}
```

- Add `GITHUB_TOKEN` in Dashboard → Settings → Data source credentials for private repositories or to re-run jobs. Without a permitted token the program still works for public repositories (except retry).
- For local testing, point `apiBaseUrl` at a stub server and add its host (e.g. `127.0.0.1`) to `permissions.http`.
