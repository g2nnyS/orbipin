export function run(ctx) {
  const title = zh ? "出门清单" : "Before you go";
  const items = [
    { id: "keys", label: zh ? "钥匙" : "Keys", icon: "key.fill" },
    { id: "wallet", label: zh ? "钱包" : "Wallet", icon: "wallet.pass.fill" },
    { id: "phone", label: zh ? "手机" : "Phone", icon: "iphone" }
  ];
  const checked = orbipin.state.get("packed") ?? {};
  if (ctx.event.type === "action") {
    const { actionId, params } = ctx.event.payload;
    if (actionId === "toggle" && items.some(item => item.id === params.item)) {
      checked[params.item] = !checked[params.item];
      orbipin.state.set("packed", checked);
    }
  }
  const done = items.filter(item => checked[item.id]).length;
  const ratio = done / items.length;
  const status = done === items.length ? (zh ? "齐了" : "All set") : done + " / " + items.length;
  const switches = items.map(item => ({
    type: "toggle", actionId: "toggle", params: { item: item.id }, label: item.label,
    isOn: Boolean(checked[item.id])
  }));

  const icon = { type: "symbol", name: "checklist", color: "brand" };
  const space = { type: "spacer" };
  const heading = { type: "text", text: title, style: "headline" };
  const count = { type: "text", text: status, style: "title", weight: "semibold", design: "rounded" };
  const gauge = { type: "gauge", value: ratio, color: "brand" };
  const progress = { type: "progress", value: ratio };
  const smallHeader = { type: "hstack", children: [icon, { ...count, style: "footnote" }, progress] };
  const rows = { type: "vstack", align: "trailing", gap: 8, children: switches };
  const medium = { type: "vstack", gap: 4, children: [
    heading, { type: "hstack", gap: 16, children: [
      { type: "vstack", gap: 12, children: [{ ...count, style: "largeTitle" }, progress], frame: { width: 108 } },
      space, rows
    ] }
  ] };
  const large = { type: "vstack", gap: 16, children: [
    { type: "hstack", children: [icon, heading, space, count] },
    progress, space,
    ...items.map((item, i) => ({ ...switches[i], symbol: item.icon })),
    space
  ] };
  const inline = { type: "hstack", gap: 4, children: [icon, { ...count, style: "subheadline" }] };

  orbipin.surface.publish({
    key: "checklist", cardKey: "checklist", title, cardTitle: title, cardSymbol: "checklist",
    presentations: ["widget"], view: {
      version: 2, root: medium, variants: {
        widgetSmall: { type: "vstack", gap: 4, children: [smallHeader, space, ...switches] },
        widgetMedium: medium, widgetLarge: large, widgetExtraLarge: large,
        lockScreenCircular: gauge,
        lockScreenRectangular: { type: "hstack", children: [
          gauge, { type: "vstack", gap: 4, children: [{ ...heading, style: "caption" }, { ...count, style: "headline" }] }
        ] },
        lockScreenInline: inline, menuBar: inline
      }
    }
  });
}
