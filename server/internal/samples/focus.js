export function run(ctx) {
  if (ctx.event.type === "action") {
    const { actionId, surfaceId, params } = ctx.event.payload;
    const current = orbipin.surface.get(surfaceId);
    // A queued tap from an earlier timer must not stop a new session.
    if (actionId === "stop" && current && current.status === "active" &&
        Date.parse(current.expiresAt) === Date.parse(params.until)) {
      orbipin.surface.end(surfaceId);
    }
    return;
  }

  const end = new Date(Date.parse(ctx.now) + 25 * 60000).toISOString();
  const title = zh ? "专注计时" : "Focus timer";
  const icon = { type: "symbol", name: "timer", color: "brand" };
  const space = { type: "spacer" };
  const heading = { type: "text", text: title, style: "headline" };
  const time = { type: "timer", target: end, style: "largeTitle", design: "rounded", weight: "bold" };
  const stop = { type: "button", label: zh ? "结束" : "End", symbol: "stop.fill",
                 actionId: "stop", params: { until: end } };
  const date = { type: "date", date: end, format: "time", color: "muted", style: "subheadline" };
  const label = { type: "text", text: zh ? "结束" : "Ends at", color: "muted", style: "subheadline" };
  const finish = { type: "hstack", gap: 4, children: zh ? [date, label] : [label, date] };
  const header = { type: "hstack", gap: 4, children: [icon, heading] };
  const short = { ...time, style: "subheadline" };
  const row = { type: "hstack", children: [time, space, stop] };
  const medium = { type: "vstack", children: [
    heading, space, { type: "hstack", children: [{ type: "vstack", gap: 4, children: [time, finish] }, space, stop] }, space
  ] };
  const large = { type: "hstack", children: [space, {
    type: "vstack", align: "center", gap: 16,
    children: [space, { ...icon, size: "large" }, heading, time, finish, stop, space]
  }, space] };

  orbipin.surface.publish({
    key: "focus", cardKey: "focus", title, cardTitle: title, cardSymbol: "timer",
    presentations: ["widget", "live_activity"], expiresAt: end,
    view: {
      version: 2, root: row, variants: {
        widgetSmall: { type: "vstack", gap: 4, children: [header, space, time, finish, space, stop] },
        widgetMedium: medium, widgetLarge: large, widgetExtraLarge: large,
        lockScreenCircular: { ...icon, size: "large" },
        lockScreenInline: short,
        lockScreenRectangular: { type: "vstack", gap: 4, children: [header, { ...time, style: "title" }] },
        lockScreen: { type: "vstack", children: [header, row, finish] },
        islandMinimal: icon, islandCompactLeading: icon,
        islandCompactTrailing: short,
        islandExpandedBottom: { type: "vstack", children: [heading, row, finish] },
        menuBar: { type: "hstack", gap: 4, children: [icon, short] }
      }
    }
  });
}
