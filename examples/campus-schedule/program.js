// OrbiPin example: campus schedule widget + Live Activity.
// Deploy with examples/deploy.mjs; send config via manual run: { config: { courses: [...] } }.

const COURSE_CARD = { cardKey: "schedule", cardTitle: "我的课表", cardSymbol: "graduationcap.fill" };

const DEFAULT_CONFIG = {
  courses: [],
  icsUrl: "",
  earlyMinutes: 10,
  firstClassEarlyMinutes: 20,
  firstClassBeforeHour: 8,
  utcOffsetMinutes: 480,
  demoClockOffsetMs: 0,
};

function pad(n) {
  return String(n).padStart(2, "0");
}

function parseTime(value) {
  if (typeof value === "number") return value;
  const ms = Date.parse(String(value));
  return Number.isNaN(ms) ? 0 : ms;
}

function normalizeCourses(list) {
  const out = [];
  for (let i = 0; i < list.length; i++) {
    const c = list[i] || {};
    const startMs = c.startMs ? Number(c.startMs) : parseTime(c.start);
    const endMs = c.endMs ? Number(c.endMs) : parseTime(c.end);
    if (!c.title || !startMs || !endMs || endMs <= startMs) continue;
    out.push({
      id: String(c.id || c.title || "course-" + i),
      title: String(c.title),
      shortTitle: String(c.shortTitle || c.title),
      location: String(c.location || ""),
      startMs,
      endMs,
    });
  }
  return out;
}

function unescapeICS(v) {
  return String(v)
    .replace(/\\n/gi, " ")
    .replace(/\\,/g, ",")
    .replace(/\\;/g, ";")
    .replace(/\\\\/g, "\\");
}

function parseICSDate(paramStr, value, offsetMinutes) {
  const v = String(value).trim();
  const m = /^(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2})(Z?)$/.exec(v);
  if (m) {
    const base = Date.UTC(+m[1], +m[2] - 1, +m[3], +m[4], +m[5], +m[6]);
    return m[7] === "Z" ? base : base - offsetMinutes * 60000;
  }
  const d = /^(\d{4})(\d{2})(\d{2})$/.exec(v);
  if (d) return Date.UTC(+d[1], +d[2] - 1, +d[3]) - offsetMinutes * 60000;
  return 0;
}

// Minimal ICS reader: supports UTC, floating and date values. TZID values use utcOffsetMinutes.
function parseICS(text, offsetMinutes) {
  const unfolded = String(text)
    .replace(/\r\n/g, "\n")
    .replace(/\r/g, "\n")
    .replace(/\n[ \t]/g, "");
  const lines = unfolded.split("\n");
  const events = [];
  let cur = null;
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i].trim();
    if (line === "BEGIN:VEVENT") {
      cur = {};
      continue;
    }
    if (line === "END:VEVENT") {
      if (cur && cur.summary && cur.startMs && cur.endMs && cur.endMs > cur.startMs) {
        events.push({
          id: cur.uid || "ics-" + events.length,
          title: cur.summary,
          shortTitle: cur.summary,
          location: cur.location || "",
          startMs: cur.startMs,
          endMs: cur.endMs,
        });
      }
      cur = null;
      continue;
    }
    if (!cur) continue;
    const idx = line.indexOf(":");
    if (idx < 0) continue;
    const left = line.slice(0, idx);
    const value = line.slice(idx + 1);
    const name = left.split(";")[0].toUpperCase();
    if (name === "UID") cur.uid = value;
    else if (name === "SUMMARY") cur.summary = unescapeICS(value);
    else if (name === "LOCATION") cur.location = unescapeICS(value);
    else if (name === "DTSTART") cur.startMs = parseICSDate(left, value, offsetMinutes);
    else if (name === "DTEND") cur.endMs = parseICSDate(left, value, offsetMinutes);
  }
  return events;
}

function mergeCourses(base, overrides) {
  const map = {};
  const order = [];
  const all = base.concat(overrides || []);
  for (let i = 0; i < all.length; i++) {
    const c = all[i];
    if (!map[c.id]) order.push(c.id);
    map[c.id] = c;
  }
  return order.map((id) => map[id]).sort((a, b) => a.startMs - b.startMs);
}

function loadConfig(ctx) {
  const payload = (ctx.event && ctx.event.payload) || {};
  if (ctx.event.type === "manual" && payload.config && typeof payload.config === "object" && !Array.isArray(payload.config)) {
    const merged = Object.assign({}, DEFAULT_CONFIG, payload.config);
    merged.courses = normalizeCourses(Array.isArray(merged.courses) ? merged.courses : []);
    orbipin.state.set("config", merged);
    orbipin.log("config updated", { courses: merged.courses.length, hasICS: Boolean(merged.icsUrl) });
    return merged;
  }
  const saved = orbipin.state.get("config");
  const cfg = Object.assign({}, DEFAULT_CONFIG, saved || {});
  cfg.courses = normalizeCourses(cfg.courses || []);
  return cfg;
}

function loadCourses(cfg, now) {
  const cached = orbipin.state.get("coursesCache") || { list: [], syncedAt: 0, error: "" };
  if (!cfg.icsUrl) {
    const merged = mergeCourses(cfg.courses, []);
    orbipin.state.set("coursesCache", { list: merged, syncedAt: now, error: "" });
    return { list: merged, syncedAt: now, error: "" };
  }
  try {
    const res = orbipin.fetch(cfg.icsUrl, { headers: { Accept: "text/calendar" } });
    if (res.status < 200 || res.status >= 300) {
      const list = cfg.courses.length ? mergeCourses(cached.list || [], cfg.courses) : cached.list || [];
      return { list, syncedAt: cached.syncedAt || 0, error: "HTTP " + res.status };
    }
    const parsed = parseICS(res.body, cfg.utcOffsetMinutes || 0);
    const list = mergeCourses(parsed, cfg.courses);
    orbipin.state.set("coursesCache", { list, syncedAt: now, error: "" });
    return { list, syncedAt: now, error: "" };
  } catch (err) {
    const list = cfg.courses.length ? mergeCourses(cached.list || [], cfg.courses) : cached.list || [];
    return { list, syncedAt: cached.syncedAt || 0, error: String(err.message || err) };
  }
}

function localParts(ms, offsetMin) {
  const d = new Date(ms + offsetMin * 60000);
  return {
    y: d.getUTCFullYear(),
    m: d.getUTCMonth() + 1,
    d: d.getUTCDate(),
    hh: d.getUTCHours(),
    mm: d.getUTCMinutes(),
  };
}

function dateKey(ms, offsetMin) {
  const p = localParts(ms, offsetMin);
  return p.y + "-" + pad(p.m) + "-" + pad(p.d);
}

function hhmm(ms, offsetMin) {
  const p = localParts(ms, offsetMin);
  return pad(p.hh) + ":" + pad(p.mm);
}

function iso(ms) {
  return new Date(ms).toISOString();
}

function leadMinutes(cfg, course) {
  const p = localParts(course.startMs, cfg.utcOffsetMinutes || 0);
  return p.hh <= (cfg.firstClassBeforeHour ?? 8) ? cfg.firstClassEarlyMinutes ?? 20 : cfg.earlyMinutes ?? 10;
}

function serverNow(ctx) {
  const parsed = Date.parse(ctx && ctx.now ? ctx.now : "");
  return Number.isNaN(parsed) ? Date.now() : parsed;
}

function buildStatus(ctx) {
  const cfg = loadConfig(ctx);
  const now = serverNow(ctx) + (cfg.demoClockOffsetMs || 0);
  const offset = cfg.utcOffsetMinutes || 0;
  const data = loadCourses(cfg, now);
  const today = dateKey(now, offset);
  const sorted = data.list.slice().sort((a, b) => a.startMs - b.startMs);
  const todays = sorted.filter((c) => dateKey(c.startMs, offset) === today);

  let active = null;
  let next = null;
  for (let i = 0; i < todays.length; i++) {
    const c = todays[i];
    if (now >= c.startMs && now < c.endMs) active = c;
    if (now < c.startMs && !next) next = c;
  }
  const upcoming = active ? null : next;
  const later = sorted.find((c) => c.startMs > now && dateKey(c.startMs, offset) !== today) || null;
  const arrived = orbipin.state.get("arrived") || {};
  return { cfg, now, offset, data, today, active, next: upcoming, later, arrived, sorted };
}

function syncClockBadge(cfg) {
  return cfg.demoClockOffsetMs ? [{ type: "badge", text: "测试时钟", tone: "warning" }] : [];
}

function syncErrorNodes(st) {
  const out = [];
  if (st.data.error) {
    out.push({ type: "badge", text: "同步中断", tone: "warning" });
    if (st.data.syncedAt) {
      out.push({
        type: "text",
        text: "上次同步 " + hhmm(st.data.syncedAt, st.offset),
        style: "caption",
        color: "muted",
      });
    }
  }
  return out;
}

function courseTiming(st, course) {
  const inClass = st.now >= course.startMs;
  const target = inClass ? course.endMs : course.startMs;
  const label = inClass ? "距下课" : "距上课";
  const progress = inClass ? Math.min(1, (st.now - course.startMs) / (course.endMs - course.startMs)) : 0;
  const inLead = st.now >= course.startMs - leadMinutes(st.cfg, course) * 60000;
  const arrived = Boolean(st.arrived[course.id]);
  const action = arrived
    ? { type: "badge", text: "已到", tone: "success" }
    : { type: "button", label: "我到了", symbol: "checkmark", actionId: "mark-arrived", params: { courseId: course.id }, style: "primary" };
  return { inClass, target, label, progress, action: inLead ? [action] : [] };
}

function courseTimeRange(course, offset) {
  return hhmm(course.startMs, offset) + "–" + hhmm(course.endMs, offset);
}

function buildWidgetView(st) {
  const course = st.active || st.next || st.later;
  const errors = syncErrorNodes(st);
  if (!course) {
    return {
      version: 2,
      root: { type: "vstack", gap: 8, children: [
        { type: "symbol", name: "graduationcap", size: "medium", color: "muted" },
        { type: "text", text: st.sorted.length ? "今日无课" : "暂无课程", style: "headline" },
        ...errors,
      ] },
    };
  }
  const { inClass, target, label, progress, action } = courseTiming(st, course);
  const date = localParts(course.startMs, st.offset);
  const status = inClass ? "上课中" : st.next ? "下一节" : date.m + "月" + date.d + "日";
  const previous = st.locationsPrev;
  const room = { type: "text", text: course.location || "教室待定", style: "headline", weight: "bold", color: previous ? "warning" : "brand", maxLines: 1 };
  const timer = { type: "timer", target: iso(target), direction: "down", style: "title", weight: "semibold", design: "rounded" };
  const header = {
    type: "hstack", gap: 8, align: "center", children: [
      { type: "text", text: status, style: "caption", weight: "semibold", color: "brand" },
      ...syncClockBadge(st.cfg),
      ...errors.slice(0, 1),
      { type: "spacer" },
      { type: "text", text: courseTimeRange(course, st.offset), style: "caption", color: "muted" },
    ],
  };
  const heading = {
    type: "hstack", gap: 8, align: "center", children: [
      { type: "text", text: course.title, style: "title", weight: "bold", maxLines: 1 },
      { type: "spacer" }, room,
    ],
  };
  const countdown = {
    type: "hstack", gap: 8, align: "center", children: [
      { type: "text", text: label, style: "callout", color: "muted" },
      timer, { type: "spacer" }, ...action,
    ],
  };
  const details = previous ? [{ type: "text", text: "原教室 " + previous, style: "caption", color: "muted", maxLines: 1 }] : [];
  const track = inClass ? [{ type: "progress", value: progress, color: "brand" }] : [];
  const medium = { type: "vstack", gap: 8, children: [
    header, heading, ...details, ...track, countdown,
  ] };
  const small = { type: "vstack", gap: 4, children: [
    { type: "text", text: course.shortTitle, style: "headline", weight: "semibold", maxLines: 1 },
    room,
    { type: "hstack", gap: 4, align: "center", children: [
      { type: "text", text: label, style: "caption", color: "muted" },
      { ...timer, style: "body" },
    ] },
    ...(errors.length ? [errors[0]] : action),
  ] };
  const later = st.sorted.filter((c) => c.startMs >= course.endMs && dateKey(c.startMs, st.offset) === dateKey(course.startMs, st.offset));
  const agenda = later.slice(0, 3).map((c) => ({
    type: "hstack", gap: 8, align: "center", children: [
      { type: "text", text: hhmm(c.startMs, st.offset), style: "caption", color: "muted" },
      { type: "text", text: c.title, style: "body", maxLines: 1 },
      { type: "spacer" },
      { type: "text", text: c.location || "教室待定", style: "callout", weight: "medium" },
    ],
  }));
  return {
    version: 2,
    root: medium,
    variants: {
      widgetSmall: small,
      widgetMedium: medium,
      widgetLarge: { type: "vstack", gap: 12, children: [
        ...medium.children, ...errors.slice(1),
        ...(agenda.length ? [{ type: "text", text: "稍后课程", style: "caption", color: "muted" }] : []),
        ...agenda,
      ] },
      ...lockScreenWidgetVariants(course, target, progress, label),
    },
  };
}

function buildLiveView(st, course) {
  const { inClass, target, label, progress, action } = courseTiming(st, course);
  const icon = { type: "symbol", name: "graduationcap.fill", size: "small", color: "brand" };
  const title = { type: "text", text: course.title, style: "headline", weight: "semibold", maxLines: 1 };
  const room = { type: "badge", text: course.location || "教室待定", tone: st.locationsPrev ? "warning" : "brand" };
  const timer = { type: "timer", target: iso(target), direction: "down", style: "title" };
  const notices = [
    ...(st.locationsPrev ? [{ type: "text", text: "原教室 " + st.locationsPrev, style: "caption", color: "muted" }] : []),
    ...syncClockBadge(st.cfg),
    ...syncErrorNodes(st),
  ];
  const details = [
    { type: "hstack", gap: 8, align: "center", children: [
      { type: "text", text: label, style: "body" }, timer, { type: "spacer" }, ...action,
    ] },
    ...(inClass ? [{ type: "progress", value: progress, color: "brand" }] : []),
    ...(notices.length ? [{ type: "hstack", gap: 8, align: "center", children: notices }] : []),
  ];
  const lock = {
    type: "vstack", gap: 8, children: [
      { type: "hstack", gap: 8, align: "center", children: [icon, title, { type: "spacer" }, room] },
      ...details,
    ],
  };
  return {
    version: 2,
    root: lock,
    variants: {
      lockScreen: lock,
      islandMinimal: icon,
      islandCompactLeading: { type: "text", text: course.location || course.shortTitle, style: "body", weight: "semibold", maxLines: 1 },
      islandCompactTrailing: { ...timer, style: "caption", weight: "semibold" },
      islandExpandedLeading: { ...title, text: course.shortTitle },
      islandExpandedTrailing: room,
      islandExpandedBottom: { type: "vstack", gap: 8, children: details },
    },
  };
}

function lockScreenWidgetVariants(course, targetMs, progress, label) {
  return {
    lockScreenCircular: {
      type: "gauge",
      value: progress,
      style: "circular",
      color: "brand",
      frame: { width: 56, height: 56 },
    },
    lockScreenRectangular: {
      type: "vstack", gap: 4,
      children: [
        { type: "hstack", gap: 4, align: "center", children: [
          { type: "symbol", name: "graduationcap.fill", size: "small", color: "brand" },
          { type: "text", text: course.shortTitle || course.title, style: "caption", weight: "semibold", maxLines: 1 },
        ] },
        { type: "hstack", gap: 4, align: "center", children: [
          { type: "timer", target: iso(targetMs), direction: "down", style: "body", weight: "semibold" },
          { type: "text", text: course.location || "教室", style: "caption", color: "muted", maxLines: 1 },
        ] },
      ],
    },
    lockScreenInline: {
      type: "hstack", gap: 4, align: "center",
      children: [
        { type: "symbol", name: "graduationcap.fill", size: "small", color: "brand" },
        { type: "text", text: label + " · " + (course.shortTitle || course.title), style: "caption", weight: "semibold" },
      ],
    },
  };
}

function handleArrived(ctx, st) {
  const payload = (ctx.event && ctx.event.payload) || {};
  const actionId = payload.actionId;
  if (actionId !== "mark-arrived") return;
  const courseId = (payload.params && payload.params.courseId) || (st.active ? st.active.id : st.next ? st.next.id : "");
  if (!courseId) return;
  st.arrived[courseId] = st.now;
  orbipin.state.set("arrived", st.arrived);
  orbipin.log("marked arrived", { courseId });
}

export function run(ctx) {
  const isAction = ctx.trigger && ctx.trigger.kind === "action";
  const st = buildStatus(ctx);
  if (isAction) handleArrived(ctx, st);

  // Track classroom changes for live views on the current target course.
  const liveCourse = st.active || (st.next && st.now >= st.next.startMs - leadMinutes(st.cfg, st.next) * 60000 ? st.next : null);
  if (liveCourse) {
    const locations = orbipin.state.get("locations") || {};
    const prev = locations[liveCourse.id];
    if (prev && prev !== liveCourse.location) {
      locations[liveCourse.id + ":prev"] = prev;
    } else if (!prev) {
      delete locations[liveCourse.id + ":prev"];
    }
    locations[liveCourse.id] = liveCourse.location;
    orbipin.state.set("locations", locations);
    st.locationsPrev = locations[liveCourse.id + ":prev"] || "";
  }

  const widgetView = buildWidgetView(st);
  orbipin.surface.publish({
    ...COURSE_CARD,
    key: "widget",
    title: st.active ? st.active.title : st.next ? "下一节 · " + st.next.title : st.later ? "下一节 · " + st.later.title : "课程表",
    presentations: ["widget"],
    view: widgetView,
  });

  const liveId = orbipin.state.get("liveSurfaceId") || "";
  if (liveCourse) {
    const liveView = buildLiveView(st, liveCourse);
    const live = orbipin.surface.publish({
      ...COURSE_CARD,
      key: "live",
      title: liveCourse.title,
      presentations: ["live_activity"],
      view: liveView,
    });
    orbipin.state.set("liveSurfaceId", live.id);
  } else if (liveId) {
    const existing = orbipin.surface.get(liveId);
    if (existing && existing.status === "active") {
      orbipin.surface.end(liveId);
    }
    orbipin.state.delete("liveSurfaceId");
  }
}
