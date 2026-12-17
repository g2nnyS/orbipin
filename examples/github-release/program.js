// OrbiPin example: watch a GitHub Actions release workflow and project progress
// to widgets and the Dynamic Island. Configure via manual run: { config: { repo, workflow } }.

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
  const payload = (ctx.event && ctx.event.payload) || {};
  if (payload.config && typeof payload.config === "object") {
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
  if (config.tokenSecret) {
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
    const res = orbipin.fetch(config.apiBaseUrl.replace(/\/+$/, "") + path, {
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
  return { call };
}

function projectTitle(config) {
  return config.projectName || (config.repo.split("/")[1] || config.repo || "Release");
}

function headerNode(title, statusBadge) {
  return {
    type: "hstack", gap: 8,
    align: "center",
    children: [
      { type: "symbol", name: "paperplane.fill", size: "small", color: "brand" },
      { type: "text", text: title, style: "caption", color: "muted", maxLines: 1 },
      { type: "spacer" },
      statusBadge,
    ],
  };
}

function progressView(opts) {
  const { title, workflow, badge, stage, done, total, progress, links, buttons, small, clockCaption } = opts;
  const headline = {
    type: "hstack", gap: 8,
    align: "center",
    children: [{ type: "text", text: title, style: "title" }],
  };
  const stageBlock = {
    type: "vstack", gap: 4,
    children: [
      { type: "text", text: stage, style: "body", weight: "medium", maxLines: 2 },
      { type: "text", text: workflow, style: "caption", color: "muted", maxLines: 1 },
    ],
  };
  const jobsRow = {
    type: "hstack", gap: 8,
    align: "center",
    children: [
      ...(typeof total === "number"
        ? [
            { type: "progress", value: total > 0 ? done / total : 0, color: "brand" },
            { type: "text", text: "Jobs " + done + "/" + total, style: "caption", color: "muted" },
          ]
        : []),
      ...(clockCaption ? [{ type: "text", text: clockCaption, style: "caption", color: "muted" }] : []),
    ],
  };
  const root = {
    type: "vstack", gap: 8,
    children: [
      headerNode(title, badge),
      headline,
      stageBlock,
      ...(typeof total === "number" ? [jobsRow] : []),
      ...(links && links.length ? [{ type: "hstack", gap: 8, align: "center", children: links }] : []),
      ...(buttons && buttons.length ? [{ type: "hstack", gap: 8, align: "center", children: buttons }] : []),
    ],
  };
  const smallNode = {
    type: "vstack", gap: 4,
    children: [
      { type: "text", text: title, style: "caption", color: "muted", maxLines: 1 },
      badge,
      { type: "text", text: small || stage, style: "body", weight: "semibold", maxLines: 2 },
      ...(typeof total === "number" ? [{ type: "progress", value: total > 0 ? done / total : 0, color: "brand" }] : []),
    ],
  };
  return { version: 2, root, variants: { widgetSmall: smallNode, widgetMedium: root, widgetLarge: root } };
}

function liveView(opts) {
  const { title, badge, stage, done, total, buttons, links, clockCaption } = opts;
  const lock = {
    type: "vstack", gap: 8,
    children: [
      headerNode(title, badge),
      { type: "text", text: stage, style: "body", weight: "medium", maxLines: 2 },
      ...(typeof total === "number"
        ? [
            { type: "progress", value: total > 0 ? done / total : 0, color: "brand" },
            { type: "text", text: "Jobs " + done + "/" + total + (clockCaption ? " · " + clockCaption : ""), style: "caption", color: "muted" },
          ]
        : clockCaption
          ? [{ type: "text", text: clockCaption, style: "caption", color: "muted" }]
          : []),
      ...(buttons && buttons.length ? [{ type: "hstack", gap: 8, align: "center", children: buttons.slice(0, 1) }] : []),
      ...(links && links.length ? [{ type: "hstack", gap: 8, align: "center", children: links }] : []),
    ],
  };
  const compactLeading = {
    type: "symbol",
    name: "paperplane.fill",
    size: "small",
    color: "brand",
  };
  const compactTrailing = {
    type: "text",
    text: typeof total === "number" ? done + "/" + total : title,
    style: "caption",
    weight: "semibold",
    maxLines: 1,
  };
  const expandedLeading = {
    type: "hstack", gap: 4,
    align: "center",
    children: [
      { type: "symbol", name: "paperplane.fill", size: "small", color: "brand" },
      { type: "text", text: title, style: "caption", color: "muted", maxLines: 1 },
    ],
  };
  const expandedTrailing = badge;
  const expandedBottom = {
    type: "vstack", gap: 8,
    children: [
      { type: "text", text: stage, style: "body", weight: "medium", maxLines: 2 },
      ...(typeof total === "number"
        ? [
            { type: "progress", value: total > 0 ? done / total : 0, color: "brand" },
            { type: "text", text: "Jobs " + done + "/" + total, style: "caption", color: "muted" },
          ]
        : []),
      ...(buttons && buttons.length ? [{ type: "hstack", gap: 8, align: "center", children: buttons.slice(0, 2) }] : []),
      ...(links && links.length ? [{ type: "hstack", gap: 8, align: "center", children: links }] : []),
    ],
  };
  const minimal = {
    type: "symbol",
    name: "paperplane.fill",
    size: "small",
    color: "brand",
  };
  return {
    version: 2,
    root: lock,
    variants: {
      lockScreen: lock,
      islandMinimal: minimal,
      islandCompactLeading: compactLeading,
      islandCompactTrailing: compactTrailing,
      islandExpandedLeading: expandedLeading,
      islandExpandedTrailing: expandedTrailing,
      islandExpandedBottom: expandedBottom,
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

function publishSurface(config, title, widgetView, liveViewDoc, signature) {
  const state = orbipin.state.get("publishState") || {};
  if (state.surfaceId && state.signature === signature && hasActiveSurface(state.surfaceId)) {
    return state.surfaceId;
  }
  const merged = {
    version: 2,
    root: widgetView.root,
    variants: Object.assign({}, widgetView.variants || {}, liveViewDoc ? liveViewDoc.variants || {} : {}),
  };
  const sf = orbipin.surface.publish({
    key: "release",
    title,
    presentations: ["widget", "live_activity"],
    view: merged,
  });
  orbipin.state.set("publishState", { surfaceId: sf.id, signature, title, syncedAt: Date.now() });
  return sf.id;
}

function hasActiveSurface(surfaceId) {
  const sf = orbipin.surface.get(surfaceId);
  return Boolean(sf && sf.status === "active");
}

function endActiveSurface() {
  const state = orbipin.state.get("publishState") || {};
  if (state.surfaceId) {
    const existing = orbipin.surface.get(state.surfaceId);
    if (existing && existing.status === "active") {
      orbipin.surface.end(state.surfaceId);
    }
  }
  orbipin.state.delete("publishState");
}

function handleAction(ctx, config) {
  const payload = (ctx.event && ctx.event.payload) || {};
  const actionId = payload.actionId;
  const activeRunId = orbipin.state.get("activeRunId");
  if (actionId === "retry-failed" && activeRunId) {
    const gh = makeGitHub(config);
    gh.call("/repos/" + config.repo + "/actions/runs/" + activeRunId + "/rerun-failed-jobs", { method: "POST" });
    orbipin.log("rerun requested", { runId: activeRunId });
    orbipin.state.set("lastAction", { actionId, at: Date.now() });
  }
}

function publishSyncError(config, message) {
  const state = orbipin.state.get("publishState") || {};
  const prev = orbipin.state.get("lastView") || {};
  const title = projectTitle(config);
  const stage = prev.stage || "—";
  const clockCaption = "上次同步 " + hhmm(state.syncedAt || Date.now());
  const badge = { type: "badge", text: "同步中断", tone: "warning" };
  const view = progressView({
    title,
    workflow: config.workflow,
    badge,
    stage,
    done: prev.done,
    total: prev.total,
    clockCaption,
    small: stage,
  });
  const live = liveView({
    title,
    badge,
    stage,
    done: prev.done,
    total: prev.total,
    clockCaption,
  });
  publishSurface(config, title, view, live, "error:" + stage + ":" + clockCaption);
  orbipin.log("sync error", { message: String(message || "") });
}

export function run(ctx) {
  const config = loadConfig(ctx);
  if (!config.repo) {
    orbipin.log("repo not configured");
    return;
  }
  const isAction = ctx.trigger && ctx.trigger.kind === "action";
  if (isAction) {
    handleAction(ctx, config);
  }
  const gh = makeGitHub(config);
  const title = projectTitle(config);

  let latest;
  try {
    const data = gh.call("/repos/" + config.repo + "/actions/workflows/" + encodeURIComponent(config.workflow) + "/runs?per_page=1");
    const runs = data.workflow_runs || [];
    latest = runs.length ? runs[0] : null;
  } catch (err) {
    publishSyncError(config, err.message || err);
    return;
  }

  if (!latest) {
    endActiveSurface();
    orbipin.state.delete("activeRunId");
    return;
  }

  const runId = latest.id;
  const status = latest.status;
  const conclusion = latest.conclusion || "";
  const workflowLabel = config.workflow;

  if (status !== "completed") {
    let jobs = [];
    try {
      const jd = gh.call("/repos/" + config.repo + "/actions/runs/" + runId + "/jobs?per_page=100", { headers: { Accept: "application/vnd.github+json" } });
      jobs = jd.jobs || [];
    } catch (err) {
      jobs = [];
    }
    const total = jobs.length;
    const done = jobs.filter((j) => j.status === "completed").length;
    const stage = status === "queued" ? "排队中" : currentStage(jobs);
    const badge = { type: "badge", text: status === "queued" ? "排队" : "进行中", tone: "brand" };
    const widget = progressView({
      title,
      workflow: workflowLabel,
      badge,
      stage,
      done,
      total,
      small: typeof total === "number" && total > 0 ? done + "/" + total : stage,
      links: [{ type: "link", label: "日志", url: latest.html_url || "" }],
    });
    const live = liveView({
      title,
      badge,
      stage,
      done,
      total,
      links: [{ type: "link", label: "日志", url: latest.html_url || "" }],
    });
    const signature = "run:" + runId + ":" + status + ":" + stage + ":" + done + "/" + total + ":" + (latest.updated_at || "");
    const surfaceId = publishSurface(config, title, widget, live, signature);
    const ps = orbipin.state.get("publishState") || {};
    ps.syncedAt = Date.now();
    orbipin.state.set("publishState", ps);
    orbipin.state.set("lastView", { title, stage, done, total, badgeText: badge.text });
    orbipin.state.set("activeRunId", runId);
    orbipin.log("release in progress", { runId, stage, done, total, surfaceId });
    return;
  }

  // Completed
  if (conclusion === "success") {
    endActiveSurface();
    orbipin.state.delete("activeRunId");
    orbipin.log("release succeeded", { runId });
    return;
  }

  if (conclusion === "failure" || conclusion === "timed_out" || conclusion === "cancelled") {
    let jobs = [];
    try {
      const jd = gh.call("/repos/" + config.repo + "/actions/runs/" + runId + "/jobs?per_page=100", { headers: { Accept: "application/vnd.github+json" } });
      jobs = jd.jobs || [];
    } catch (err) {
      jobs = [];
    }
    const failed = findFailedStep(jobs);
    let stage = "流水线失败";
    if (failed.job) {
      stage = failed.job.name + (failed.step ? " · " + failed.step : "");
    } else if (conclusion === "timed_out") {
      stage = "超时";
    } else if (conclusion === "cancelled") {
      stage = "已取消";
    }
    const total = jobs.length;
    const done = jobs.filter((j) => j.status === "completed").length;
    const badge = { type: "badge", text: "失败", tone: "danger" };
    const buttons = [
      { type: "button", label: "重试失败", actionId: "retry-failed", style: "primary", symbol: "arrow.clockwise" },
    ];
    const links = latest.html_url ? [{ type: "link", label: "查看日志", url: latest.html_url }] : [];
    const widget = progressView({
      title,
      workflow: workflowLabel,
      badge,
      stage,
      done,
      total,
      small: failed.step || (failed.job ? failed.job.name : "失败"),
      buttons,
      links,
    });
    const live = liveView({
      title,
      badge,
      stage,
      done,
      total,
      buttons,
      links,
    });
    const signature = "failed:" + runId + ":" + stage;
    publishSurface(config, title, widget, live, signature);
    const ps = orbipin.state.get("publishState") || {};
    ps.syncedAt = Date.now();
    orbipin.state.set("publishState", ps);
    orbipin.state.set("activeRunId", runId);
    orbipin.state.set("lastView", { title, stage, done, total });
    orbipin.log("release failed", { runId, stage });
    return;
  }

  endActiveSurface();
  orbipin.state.delete("activeRunId");
}
