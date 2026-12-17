// OrbiPin example: campus schedule widget + Live Activity.
// Deploy with examples/deploy.mjs; send config via manual run: { config: { courses: [...] } }.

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
  if (payload.config && typeof payload.config === "object") {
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
      const list = cfg.courses.length ? mergeCourses(cfg.courses, cached.list || []) : cached.list || [];
      return { list, syncedAt: cached.syncedAt || 0, error: "HTTP " + res.status };
    }
    const parsed = parseICS(res.body, cfg.utcOffsetMinutes || 0);
    const list = mergeCourses(parsed, cfg.courses);
    orbipin.state.set("coursesCache", { list, syncedAt: now, error: "" });
    return { list, syncedAt: now, error: "" };
  } catch (err) {
    const list = cfg.courses.length ? mergeCourses(cfg.courses, cached.list || []) : cached.list || [];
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

function locationState(course, now) {
  const locations = orbipin.state.get("locations") || {};
  const prev = locations[course.id];
  const changed = Boolean(prev && prev !== course.location);
  locations[course.id] = course.location;
  orbipin.state.set("locations", locations);
  return { changed, previous: changed ? prev : "" };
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

function buildWidgetView(st) {
  const cfg = st.cfg;
  const offset = st.offset;
  const clockBadges = syncClockBadge(cfg);
  const errorNodes = syncErrorNodes(st);

  if (st.active) {
    const c = st.active;
    const arrived = Boolean(st.arrived[c.id]);
    const loc = orbipin.state.get("locations") || {};
    const changed = Boolean(loc[c.id + ":changed"]);
    const progress = Math.max(0, Math.min(1, (st.now - c.startMs) / (c.endMs - c.startMs)));
    const header = {
      type: "hstack", gap: 8,
      align: "center",
      children: [
        { type: "symbol", name: "graduationcap.fill", size: "small", color: "brand" },
        { type: "text", text: c.title, style: "caption", color: "muted", maxLines: 1 },
        { type: "spacer" },
        { type: "badge", text: c.location || "教室", tone: changed ? "warning" : "brand" },
      ],
    };
    const timerRow = {
      type: "hstack", gap: 8,
      align: "center",
      children: [
        { type: "text", text: "距下课", style: "body" },
        { type: "timer", target: iso(c.endMs), direction: "down", style: "title", color: "text" },
      ],
    };
    const footer = {
      type: "hstack", gap: 8,
      align: "center",
      children: [
        ...(arrived ? [{ type: "badge", text: "已到", tone: "success" }] : []),
        ...clockBadges,
        ...errorNodes,
        { type: "spacer" },
        { type: "text", text: hhmm(c.startMs, offset) + "–" + hhmm(c.endMs, offset), style: "caption", color: "muted" },
      ],
    };
    const actions = arrived
      ? []
      : [
          {
            type: "hstack", gap: 8,
            align: "center",
            children: [
              { type: "button", label: "我到了", actionId: "mark-arrived", params: { courseId: c.id }, style: "primary", symbol: "checkmark" },
            ],
          },
        ];
    const root = {
      type: "vstack", gap: 8,
      children: [header, timerRow, { type: "progress", value: progress, color: "brand" }, footer, ...actions],
    };
    const small = {
      type: "vstack", gap: 4,
      children: [
        { type: "text", text: c.shortTitle, style: "caption", color: "muted", maxLines: 1 },
        { type: "badge", text: c.location || "教室", tone: changed ? "warning" : "brand" },
        { type: "hstack", gap: 4, align: "center", children: [
          { type: "text", text: "下课", style: "caption" },
          { type: "timer", target: iso(c.endMs), direction: "down", style: "body", weight: "semibold" },
        ] },
        ...(arrived ? [] : [{ type: "button", label: "我到了", actionId: "mark-arrived", params: { courseId: c.id }, style: "primary" }]),
      ],
    };
    const medium = { type: "vstack", gap: 8, children: [header, timerRow, { type: "progress", value: progress, color: "brand" }, footer] };
    return {
      version: 2,
      root,
      variants: {
        widgetSmall: small,
        widgetMedium: { ...medium, children: [...medium.children, ...actions] },
        ...lockScreenWidgetVariants(c, c.endMs, progress, "距下课"),
        widgetLarge: {
          type: "vstack", gap: 12,
          children: [
            header,
            { type: "text", text: c.title, style: "title" },
            { type: "hstack", gap: 8, align: "center", children: [
              { type: "symbol", name: "mappin.and.ellipse", size: "small", color: "text" },
              { type: "text", text: c.location || "教室", style: "body", weight: "medium" },
              ...(changed ? [{ type: "text", text: "原 " + (st.locationsPrev || ""), style: "caption", color: "muted" }] : []),
            ] },
            timerRow,
            { type: "progress", value: progress, color: "brand" },
            footer,
            ...actions,
          ],
        },
      },
    };
  }

  const target = st.next || st.later;
  if (!target) {
    const emptyRoot = {
      type: "vstack", gap: 4,
      children: [
        { type: "symbol", name: "graduationcap", size: "medium", color: "muted" },
        { type: "text", text: st.sorted.length === 0 ? "暂无课程" : "今日无课", style: "body" },
        ...errorNodes,
      ],
    };
    return { version: 2, root: emptyRoot };
  }
  const arrived = Boolean(st.arrived[target.id]);
  const isToday = dateKey(target.startMs, offset) === st.today;
  const lead = leadMinutes(cfg, target) * 60000;
  const inLead = st.now >= target.startMs - lead;
  const header = {
    type: "hstack", gap: 8,
    align: "center",
    children: [
      { type: "symbol", name: "graduationcap.fill", size: "small", color: "brand" },
      { type: "text", text: target.title, style: "caption", color: "muted", maxLines: 1 },
      { type: "spacer" },
      { type: "badge", text: target.location || "教室", tone: "brand" },
    ],
  };
  const timeLabel = (isToday ? "" : "下一节 ") + hhmm(target.startMs, offset) + "–" + hhmm(target.endMs, offset);
  const countdownRow = {
    type: "hstack", gap: 8,
    align: "center",
    children: [
      { type: "text", text: "距上课", style: "body" },
      { type: "timer", target: iso(target.startMs), direction: "down", style: "title", color: "text" },
    ],
  };
  const footer = {
    type: "hstack", gap: 8,
    align: "center",
    children: [
      { type: "text", text: timeLabel, style: "caption", color: "muted" },
      ...(arrived ? [{ type: "badge", text: "已到", tone: "success" }] : []),
      ...clockBadges,
      ...errorNodes,
    ],
  };
  const actions =
    inLead && !arrived
      ? [
          {
            type: "hstack", gap: 8,
            align: "center",
            children: [
              { type: "button", label: "我到了", actionId: "mark-arrived", params: { courseId: target.id }, style: "primary", symbol: "checkmark" },
            ],
          },
        ]
      : [];
  const root = {
    type: "vstack", gap: 8,
    children: [header, countdownRow, footer, ...actions],
  };
  const small = {
    type: "vstack", gap: 4,
    children: [
      { type: "text", text: target.shortTitle, style: "caption", color: "muted", maxLines: 1 },
      { type: "badge", text: target.location || "教室", tone: "brand" },
      { type: "timer", target: iso(target.startMs), direction: "down", style: "title" },
    ],
  };
  return {
    version: 2,
    root,
    variants: {
      widgetSmall: small,
      widgetMedium: root,
      ...lockScreenWidgetVariants(target, target.startMs, 0, "距上课"),
      widgetLarge: {
        type: "vstack", gap: 12,
        children: [
          header,
          { type: "text", text: target.title, style: "title" },
          { type: "hstack", gap: 8, align: "center", children: [
            { type: "symbol", name: "mappin.and.ellipse", size: "small", color: "text" },
            { type: "text", text: target.location || "教室", style: "body", weight: "medium" },
          ] },
          countdownRow,
          footer,
          ...actions,
        ],
      },
    },
  };
}

function buildLiveView(st, course) {
  const cfg = st.cfg;
  const offset = st.offset;
  const arrived = Boolean(st.arrived[course.id]);
  const inClass = st.now >= course.startMs;
  const targetMs = inClass ? course.endMs : course.startMs;
  const label = inClass ? "距下课" : "距上课";
  const progress = inClass ? Math.max(0, Math.min(1, (st.now - course.startMs) / (course.endMs - course.startMs))) : 0;
  const locs = orbipin.state.get("locations") || {};
  const prevLoc = locs[course.id + ":prev"] || "";
  const clockBadges = syncClockBadge(cfg);
  const errorNodes = syncErrorNodes(st);

  const lock = {
    type: "vstack", gap: 8,
    children: [
      { type: "hstack", gap: 8, align: "center", children: [
        { type: "symbol", name: "graduationcap.fill", size: "small", color: "brand" },
        { type: "text", text: course.title, style: "caption", color: "muted", maxLines: 1 },
        { type: "spacer" },
        { type: "badge", text: course.location || "教室", tone: "brand" },
      ] },
      { type: "hstack", gap: 8, align: "center", children: [
        { type: "text", text: label, style: "body" },
        { type: "timer", target: iso(targetMs), direction: "down", style: "title" },
        ...(arrived ? [{ type: "badge", text: "已到", tone: "success" }] : []),
        ...clockBadges,
      ] },
      ...(inClass ? [{ type: "progress", value: progress, color: "brand" }] : []),
      ...(prevLoc ? [{ type: "text", text: "原教室 " + prevLoc, style: "caption", color: "muted" }] : []),
      ...errorNodes,
      ...(arrived ? [] : [{ type: "hstack", gap: 8, align: "center", children: [
        { type: "button", label: "我到了", actionId: "mark-arrived", params: { courseId: course.id }, style: "primary", symbol: "checkmark" },
      ] }]),
    ],
  };

  const compactLeading = {
    type: "hstack", gap: 4,
    align: "center",
    children: [
      { type: "symbol", name: "graduationcap.fill", size: "small", color: "brand" },
      { type: "text", text: course.location || course.shortTitle, style: "body", weight: "semibold", maxLines: 1 },
    ],
  };

  const compactTrailing = {
    type: "timer",
    target: iso(targetMs),
    direction: "down",
    style: "caption",
    weight: "semibold",
    color: "text",
  };

  const expandedLeading = {
    type: "hstack", gap: 4,
    align: "center",
    children: [
      { type: "symbol", name: "graduationcap.fill", size: "small", color: "brand" },
      { type: "text", text: course.title, style: "caption", color: "muted", maxLines: 1 },
    ],
  };

  const expandedTrailing = {
    type: "badge",
    text: course.location || "教室",
    tone: "brand",
  };

  const expandedBottom = {
    type: "vstack", gap: 8,
    children: [
      { type: "hstack", gap: 8, align: "center", children: [
        { type: "text", text: label, style: "body" },
        { type: "timer", target: iso(targetMs), direction: "down", style: "title" },
        { type: "spacer" },
        ...(arrived ? [{ type: "badge", text: "已到", tone: "success" }] : [
          { type: "button", label: "我到了", actionId: "mark-arrived", params: { courseId: course.id }, style: "primary" },
        ]),
      ] },
      ...(inClass ? [{ type: "progress", value: progress, color: "brand" }] : []),
      ...(prevLoc ? [{ type: "text", text: "原教室 " + prevLoc, style: "caption", color: "muted" }] : []),
      ...(clockBadges.length || errorNodes.length ? [{ type: "hstack", gap: 8, align: "center", children: [...clockBadges, ...errorNodes] }] : []),
    ],
  };

  const minimal = {
    type: "symbol",
    name: "graduationcap.fill",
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
  const arrived = orbipin.state.get("arrived") || {};
  arrived[courseId] = st.now;
  orbipin.state.set("arrived", arrived);
  orbipin.log("marked arrived", { courseId });
}

export function run(ctx) {
  const isAction = ctx.trigger && ctx.trigger.kind === "action";
  let st = buildStatus(ctx);
  if (isAction) {
    handleArrived(ctx, st);
    st = buildStatus(ctx);
  }

  // Track classroom changes for live views on the current target course.
  const liveCourse = st.active || (st.next && st.now >= st.next.startMs - leadMinutes(st.cfg, st.next) * 60000 ? st.next : null);
  if (liveCourse) {
    const locations = orbipin.state.get("locations") || {};
    const prev = locations[liveCourse.id];
    if (prev && prev !== liveCourse.location) {
      locations[liveCourse.id + ":changed"] = true;
      locations[liveCourse.id + ":prev"] = prev;
    } else if (!prev) {
      delete locations[liveCourse.id + ":changed"];
      delete locations[liveCourse.id + ":prev"];
    }
    locations[liveCourse.id] = liveCourse.location;
    orbipin.state.set("locations", locations);
    st.locationsPrev = locations[liveCourse.id + ":prev"] || "";
  }

  const widgetView = buildWidgetView(st);
  orbipin.surface.publish({
    key: "widget",
    title: st.active ? st.active.title : st.next ? "下一节 · " + st.next.title : st.later ? "下一节 · " + st.later.title : "课程表",
    presentations: ["widget"],
    view: widgetView,
  });

  const liveId = orbipin.state.get("liveSurfaceId") || "";
  if (liveCourse) {
    const liveView = buildLiveView(st, liveCourse);
    const live = orbipin.surface.publish({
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
