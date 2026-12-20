# OrbiPin examples

These programs use the same API available to any connected agent. Run the commands from the repository root with Node.js 18 or later. In OrbiPin, use **Programs → + → Connect an Agent** for the examples and set `ORBIPIN_TOKEN` to the bearer token in its private Skill. You can revoke this agent independently.

```sh
export ORBIPIN_URL=https://orbipin.oines.dev
```

The deployment script creates or updates the named program. It queues one manual run if the program is enabled. A disabled program stays disabled. Passing `--config` replaces its saved configuration on a successful run. Omitting the flag keeps the previous configuration. Scheduled runs and button taps also keep that configuration.

Each [manifest](campus-schedule/manifest.json) defines the program name, icon, behavior, button actions, permissions and triggers. To test with sample data first, use the [offline preview tool](../server/cmd/orbipin-check/README.md).

## 我的课表 · campus-schedule

To see a class that starts in five minutes and ends 45 minutes later, run the following command.

```sh
node examples/deploy.mjs campus-schedule --config "$(node -e '
  const now = Date.now()
  const after = minutes => new Date(now + minutes * 60000).toISOString()
  console.log(JSON.stringify({
    courses: [{
      id: "ai-basics", title: "人工智能技术基础", shortTitle: "人工智能",
      location: "A302", start: after(5), end: after(50)
    }]
  }))
')"
```

The widget and Live Activity share one card called 我的课表. The widget stays available all day. The Live Activity appears before class and counts down to the start, then to the end. Tapping 我到了 sends the `mark-arrived` action to this program. Both displays switch to 已到.

For a full schedule, edit the dates and classes in [schedule.json](campus-schedule/schedule.json), then deploy it.

```sh
node examples/deploy.mjs campus-schedule --config "$(cat examples/campus-schedule/schedule.json)"
```

- Give each meeting a distinct `id`. Changing its `location` while the Live Activity is running updates the classroom and shows the earlier room.
- The schedule uses UTC+8 by default. Set `utcOffsetMinutes` for your time zone. Adjust `earlyMinutes`, `firstClassEarlyMinutes` and `firstClassBeforeHour` for the reminder window.
- Set `icsUrl` to merge a calendar feed and add its host to `permissions.http` in [manifest.json](campus-schedule/manifest.json). Explicit courses override matching IDs. On sync failure, the card shows cached courses and 同步中断. The parser supports UTC, floating and date values. It uses the configured offset for `TZID` values and does not expand recurrence rules.
- Use `demoClockOffsetMs` only to simulate a different time. A 测试时钟 badge marks this mode.

## 版本发布 · github-release

Substitute your GitHub repository and release workflow file.

```sh
node examples/deploy.mjs github-release --config '{"repo":"oines/astral","workflow":"release.yml"}'
```

The program checks the latest workflow run every five minutes. It shows the active step and completed job count on the widget and Live Activity. A failed run shows the failing step and a link to the logs. A successful release ends the card.

Public workflows can be read without a credential. For private workflows or to retry failed jobs, save `GITHUB_TOKEN` under **Settings → External credentials**. Open the program, review its permissions and approve **Credential access**. A source or permission change requires approval again.

The retry button requests `rerun-failed-jobs` for the failed run. If the result of the write is uncertain, check GitHub before tapping again. OrbiPin does not automatically replay this write.

For local testing, set `apiBaseUrl` to a stub server, set `tokenSecret` to an empty string and add the stub host to `permissions.http` in [manifest.json](github-release/manifest.json). The example only sends the saved GitHub credential to `https://api.github.com`.
