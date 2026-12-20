// OrbiPin example: watch a GitHub Actions release workflow and project progress
// to widgets and the Dynamic Island. Configure via manual run: { config: { repo, workflow } }.

const RELEASE_CARD = { cardKey: "release", cardTitle: "版本发布", cardSymbol: "arrow.triangle.branch" };

const DEFAULT_CONFIG = {
  repo: "",
  workflow: "release.yml",
  apiBaseUrl: "https://api.github.com",
  tokenSecret: "GITHUB_TOKEN",
  projectName: "",
};

function pad(n) {
  return String(n).padStart(2, "0");
}

function hhmm(ms) {
  const d = new Date(ms);
  return pad(d.getHours()) + ":" + pad(d.getMinutes());
}

function loadConfig(ctx) {
  const payload = ctx.event.type === "manual" ? ctx.event.payload || {} : {};
  if (payload.config && typeof payload.config === "object" && !Array.isArray(payload.config)) {
    const merged = Object.assign({}, DEFAULT_CONFIG, payload.config);
    orbipin.state.set("config", merged);
    orbipin.log("config updated", { repo: merged.repo, workflow: merged.workflow });
    return merged;
  }
  if (payload.repo) {
    const saved = orbipin.state.get("config") || {};
    const merged = Object.assign({}, DEFAULT_CONFIG, saved, { repo: payload.repo, workflow: payload.workflow || saved.workflow || DEFAULT_CONFIG.workflow });
    orbipin.state.set("config", merged);
    return merged;
  }
  const saved = orbipin.state.get("config");
  return Object.assign({}, DEFAULT_CONFIG, saved || {});
}

function makeGitHub(config) {
  let token = null;
  const api = config.apiBaseUrl.replace(/\/+$/, "");
  // Never forward a stored GitHub credential to a configurable test endpoint.
  if (config.tokenSecret && api === DEFAULT_CONFIG.apiBaseUrl) {
    try {
      token = orbipin.secret(config.tokenSecret);
    } catch (err) {
      token = null;
    }
  }
  function call(path, opts) {
    const options = opts || {};
    const headers = {
      Accept: "application/vnd.github+json",
      "X-GitHub-Api-Version": "2022-11-28",
      "User-Agent": "orbipin",
    };
    if (options.headers) Object.assign(headers, options.headers);
    if (token) headers.Authorization = "Bearer " + token;
    const res = orbipin.fetch(api + path, {
      method: options.method || "GET",
      headers,
      body: options.body,
    });
    let json = null;
    try {
      json = JSON.parse(res.body);
    } catch (err) {
      json = null;
    }
    if (res.status < 200 || res.status >= 300) {
      const msg = json && json.message ? json.message : res.body.slice(0, 200);
      throw new Error("GitHub API " + res.status + ": " + msg);
    }
    return json || {};
  }
  return { call, canRetry: Boolean(token) || (!config.tokenSecret && api !== DEFAULT_CONFIG.apiBaseUrl) };
}

function projectTitle(config) {
  return config.projectName || (config.repo.split("/")[1] || config.repo || "Release");
}

function releaseView(info) {
  const { title, workflow, badge, stage, done, total, runId, url, canRetry, clockCaption } = info;
  const icon = { type: "symbol", name: RELEASE_CARD.cardSymbol, size: "small", color: "brand" };
  const project = { type: "text", text: title, style: "headline", weight: "bold", maxLines: 1 };
  const header = { type: "hstack", gap: 8, align: "center", children: [
    icon, project, { type: "spacer" }, badge,
  ] };
  const step = { type: "text", text: stage, style: "body", weight: "medium", maxLines: 2 };
  const jobs = typeof total === "number" && total > 0 ? "Jobs " + done + "/" + total : "";
  const track = jobs ? [{ type: "progress", value: done / total, color: "brand" }] : [];
  const controls = [];
  if (canRetry) {
    controls.push({
      type: "button", label: "重试失败任务", actionId: "retry-failed", params: { runId: String(runId) },
      style: "primary", symbol: "arrow.clockwise",
    });
  }
  if (url) controls.push({ type: "link", label: "查看日志", url });
  const details = [
    step,
    ...(jobs ? [{ type: "hstack", gap: 8, align: "center", children: [
      ...track, { type: "text", text: jobs, style: "caption", color: "muted" },
    ] }] : []),
    ...(clockCaption ? [{ type: "text", text: clockCaption, style: "caption", color: "muted" }] : []),
    ...(controls.length ? [{ type: "hstack", gap: 8, align: "center", children: controls }] : []),
  ];
  const medium = { type: "vstack", gap: 8, children: [header, ...details] };
  return {
    version: 2,
    root: { type: "vstack", gap: 4, children: [header, step] },
    variants: {
      widgetSmall: { type: "vstack", gap: 4, children: [badge, project, step, ...track] },
      widgetMedium: medium,
      widgetLarge: { type: "vstack", gap: 12, children: [
        header, { type: "text", text: workflow, style: "caption", color: "muted", maxLines: 1 }, ...details,
      ] },
      lockScreen: medium,
      islandMinimal: icon,
      islandCompactLeading: icon,
      islandCompactTrailing: { type: "text", text: jobs ? done + "/" + total : badge.text, style: "caption", weight: "semibold", maxLines: 1 },
      islandExpandedLeading: project,
      islandExpandedTrailing: badge,
      islandExpandedBottom: { type: "vstack", gap: 8, children: details },
    },
  };
}

function findFailedStep(jobs) {
  let failedJob = null;
  let failedStepName = "";
  for (let i = 0; i < jobs.length; i++) {
    const job = jobs[i];
    if (job.conclusion !== "failure" && job.conclusion !== "timed_out" && job.conclusion !== "cancelled") continue;
    failedJob = job;
    const steps = job.steps || [];
    for (let j = steps.length - 1; j >= 0; j--) {
      if (steps[j].conclusion === "failure" || steps[j].conclusion === "cancelled") {
        failedStepName = steps[j].name || "";
        break;
      }
    }
    break;
  }
  return { job: failedJob, step: failedStepName };
}

function currentStage(jobs) {
  for (let i = 0; i < jobs.length; i++) {
    const job = jobs[i];
    if (job.status !== "in_progress") continue;
    const steps = job.steps || [];
    for (let j = 0; j < steps.length; j++) {
      if (steps[j].status === "in_progress") {
        return steps[j].name ? job.name + " · " + steps[j].name : job.name;
      }
    }
    return job.name || "进行中";
  }
  return "准备中";
}

function publishRelease(info) {
  const state = orbipin.state.get("publishState") || {};
  const signature = JSON.stringify(info);
  const previous = state.surfaceId && orbipin.surface.get(state.surfaceId);
  if (!previous || previous.status !== "active" || signature !== state.signature) {
    const sf = orbipin.surface.publish({
      ...RELEASE_CARD,
      key: "release",
      title: info.title,
      presentations: ["widget", "live_activity"],
      view: releaseView(info),
    });
    state.surfaceId = sf.id;
    state.signature = signature;
  }
  if (!info.clockCaption) {
    state.syncedAt = Date.now();
    orbipin.state.set("lastView", { title: info.title, stage: info.stage, done: info.done, total: info.total });
  }
  orbipin.state.set("publishState", state);
}

function endActiveSurface() {
  const state = orbipin.state.get("publishState") || {};
  if (state.surfaceId) {
    const existing = orbipin.surface.get(state.surfaceId);
    if (existing && existing.status === "active") orbipin.surface.end(state.surfaceId);
  }
  orbipin.state.delete("publishState");
  orbipin.state.delete("lastView");
  orbipin.state.delete("activeRunId");
}

function handleAction(payload, config, gh) {
  if (!gh.canRetry || payload.actionId !== "retry-failed") return;
  const active = orbipin.state.get("activeRunId");
  const requested = payload.params && payload.params.runId;
  // A delayed tap on an old card must never restart a different release.
  if (!active || (requested && String(active) !== requested)) return;
  gh.call("/repos/" + config.repo + "/actions/runs/" + active + "/rerun-failed-jobs", { method: "POST" });
  orbipin.log("rerun requested", { runId: active });
}

function publishSyncError(config, message) {
  const state = orbipin.state.get("publishState") || {};
  const prev = orbipin.state.get("lastView") || {};
  publishRelease({
    title: projectTitle(config),
    workflow: config.workflow,
    badge: { type: "badge", text: "同步中断", tone: "warning" },
    stage: prev.stage || "暂时无法读取发布状态",
    done: prev.done,
    total: prev.total,
    clockCaption: state.syncedAt ? "上次同步 " + hhmm(state.syncedAt) : "等待首次同步",
  });
  orbipin.log("sync error", { message: String(message || "") });
}

function describeRun(run, jobs) {
  if (run.status !== "completed") {
    const queued = run.status === "queued";
    return {
      stage: queued ? "排队中" : currentStage(jobs),
      badge: { type: "badge", text: queued ? "排队" : "进行中", tone: "brand" },
    };
  }
  const failed = findFailedStep(jobs);
  const reason = run.conclusion === "timed_out" ? "超时" : run.conclusion === "cancelled" ? "已取消" : "流水线失败";
  return {
    stage: failed.job ? failed.job.name + (failed.step ? " · " + failed.step : "") : reason,
    badge: { type: "badge", text: "失败", tone: "danger" },
  };
}

export function run(ctx) {
  const config = loadConfig(ctx);
  if (!config.repo) return;
  const gh = makeGitHub(config);
  if (ctx.event.type === "action") handleAction(ctx.event.payload, config, gh);

  const base = "/repos/" + config.repo + "/actions/";
  let latest;
  let jobs;
  try {
    const data = gh.call(base + "workflows/" + encodeURIComponent(config.workflow) + "/runs?per_page=1");
    latest = (data.workflow_runs || [])[0];
    if (!latest || (latest.status === "completed" && !["failure", "timed_out", "cancelled"].includes(latest.conclusion))) {
      endActiveSurface();
      return;
    }
    const result = gh.call(base + "runs/" + latest.id + "/jobs?per_page=100");
    jobs = result.jobs || [];
  } catch (err) {
    publishSyncError(config, err.message || err);
    return;
  }

  const failed = latest.status === "completed";
  if (failed) orbipin.state.set("activeRunId", latest.id);
  else orbipin.state.delete("activeRunId");
  publishRelease({
    ...describeRun(latest, jobs),
    title: projectTitle(config),
    workflow: config.workflow,
    runId: latest.id,
    done: jobs.filter((job) => job.status === "completed").length,
    total: jobs.length,
    url: latest.html_url || "",
    canRetry: failed && gh.canRetry,
  });
}
