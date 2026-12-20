export function run(ctx) {
  const title = zh ? "计数器" : "Counter";
  let count = orbipin.state.get("count") ?? 0;
  if (ctx.event.type === "action") {
    const { actionId } = ctx.event.payload;
    if (actionId === "increment") count++;
    if (actionId === "reset") count = 0;
    orbipin.state.set("count", count);
  }

  const icon = { type: "symbol", name: "number", color: "brand" };
  const heading = { type: "text", text: title, style: "headline" };
  const number = { type: "text", text: String(count), style: count < 100000 ? "largeTitle" : "title",
                   color: "brand", design: "rounded", weight: "bold", maxLines: 1 };
  const space = { type: "spacer" };
  const add = { type: "button", label: "+1", actionId: "increment", style: "primary" };
  const reset = { type: "button", label: zh ? "归零" : "Reset", actionId: "reset",
                  disabled: count === 0, style: "secondary" };
  const buttons = { type: "hstack", gap: 8, children: [reset, add] };
  const header = { type: "hstack", gap: 4, children: [icon, heading] };
  // One tally for the current group of ten.
  const filled = count === 0 ? 0 : (count - 1) % 10 + 1;
  const marks = { type: "hstack", gap: 4, children:
    Array.from({ length: 10 }, (_, i) => ({
      type: "shape", kind: "capsule", color: "brand", frame: { width: 8, height: 18 },
      opacity: i < filled ? 1 : 0.16
    }))
  };
  const total = { type: "vstack", gap: 12, children: [number, marks] };
  const row = { type: "hstack", children: [total, space, buttons] };
  const tall = { type: "vstack", align: "center", gap: 16,
                 children: [space, { ...icon, size: "large" }, heading, number, marks, buttons, space] };
  const large = { type: "hstack", children: [space, tall, space] };
  const inline = { type: "hstack", gap: 4, children: [icon, { ...number, style: "subheadline" }] };

  orbipin.surface.publish({
    key: "counter", cardKey: "counter", title, cardTitle: title, cardSymbol: "number",
    presentations: ["widget"], view: {
      version: 2, root: row, variants: {
        widgetSmall: { type: "vstack", gap: 4, children: [header, space, number, marks, space, buttons] },
        widgetMedium: { type: "vstack", children: [heading, space, row, space] },
        widgetLarge: large, widgetExtraLarge: large,
        lockScreenCircular: { ...number, style: count < 100 ? "title" : "caption" },
        lockScreenRectangular: { type: "hstack", children: [{ ...number, style: "title" }, space, add] },
        lockScreenInline: inline, menuBar: inline
      }
    }
  });
}
