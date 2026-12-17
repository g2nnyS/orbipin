/* Demo fixture data copied from protocol/examples/sample-surface.json. */
import type { ViewDocument } from "./view";

export const CAMPUS_SAMPLE = {
  "key": "ai-class-next",
  "title": "人工智能技术基础",
  "presentations": [
    "widget",
    "live_activity"
  ],
  "view": {
    "version": 2,
    "data": {
      "title": "人工智能技术基础",
      "shortTitle": "人工智能",
      "location": "A302",
      "locationNote": "原教室 B205",
      "target": "2026-12-17T14:00:00+08:00",
      "progress": 0.35,
      "arrived": false,
      "showLocationChange": false,
      "trend": [
        0.1,
        0.2,
        0.18,
        0.32,
        0.35,
        0.31,
        0.38
      ]
    },
    "root": {
      "type": "vstack",
      "gap": 8,
      "children": [
        {
          "type": "hstack",
          "gap": 8,
          "align": "center",
          "children": [
            {
              "type": "symbol",
              "name": "graduationcap.fill",
              "size": "small",
              "color": "brand"
            },
            {
              "type": "text",
              "text": {
                "$ref": "title"
              },
              "style": "caption",
              "color": "muted",
              "maxLines": 1
            },
            {
              "type": "spacer"
            },
            {
              "type": "badge",
              "text": {
                "$ref": "location"
              },
              "tone": "brand"
            }
          ]
        },
        {
          "type": "hstack",
          "gap": 8,
          "align": "center",
          "children": [
            {
              "type": "text",
              "text": "距上课",
              "style": "body"
            },
            {
              "type": "timer",
              "target": {
                "$ref": "target"
              },
              "direction": "down",
              "style": "title",
              "weight": "semibold",
              "design": "rounded",
              "color": "text"
            },
            {
              "type": "spacer"
            },
            {
              "type": "date",
              "date": {
                "$ref": "target"
              },
              "format": "time",
              "style": "subheadline",
              "color": "muted"
            }
          ]
        },
        {
          "type": "progress",
          "value": {
            "$ref": "progress"
          },
          "color": "brand"
        },
        {
          "type": "sparkline",
          "values": {
            "$ref": "trend"
          },
          "style": "line",
          "color": "brand",
          "frame": {
            "width": "fill",
            "height": 28
          }
        },
        {
          "type": "text",
          "text": {
            "$ref": "locationNote"
          },
          "style": "footnote",
          "color": "warning",
          "when": {
            "ref": "showLocationChange",
            "op": "eq",
            "value": true
          }
        },
        {
          "type": "hstack",
          "gap": 8,
          "align": "center",
          "children": [
            {
              "type": "button",
              "label": "我到了",
              "actionId": "mark-arrived",
              "style": "primary",
              "symbol": "checkmark",
              "when": {
                "ref": "arrived",
                "op": "eq",
                "value": false
              }
            },
            {
              "type": "badge",
              "text": "已到",
              "tone": "success",
              "when": {
                "ref": "arrived",
                "op": "eq",
                "value": true
              }
            },
            {
              "type": "spacer"
            },
            {
              "type": "link",
              "label": "详情",
              "url": "orbipin://surface/ai-class-next",
              "symbol": "arrow.up.right"
            }
          ]
        }
      ]
    },
    "variants": {
      "widgetSmall": {
        "type": "vstack",
        "gap": 4,
        "children": [
          {
            "type": "text",
            "text": {
              "$ref": "shortTitle"
            },
            "style": "caption",
            "color": "muted",
            "maxLines": 1
          },
          {
            "type": "badge",
            "text": {
              "$ref": "location"
            },
            "tone": "brand"
          },
          {
            "type": "hstack",
            "gap": 4,
            "align": "center",
            "children": [
              {
                "type": "shape",
                "kind": "circle",
                "color": "success",
                "frame": {
                  "width": 8,
                  "height": 8
                }
              },
              {
                "type": "timer",
                "target": {
                  "$ref": "target"
                },
                "direction": "down",
                "style": "title"
              }
            ]
          }
        ]
      },
      "widgetMedium": {
        "type": "hstack",
        "gap": 12,
        "children": [
          {
            "type": "vstack",
            "gap": 8,
            "children": [
              {
                "type": "hstack",
                "gap": 8,
                "align": "center",
                "children": [
                  {
                    "type": "symbol",
                    "name": "graduationcap.fill",
                    "size": "small",
                    "color": "brand"
                  },
                  {
                    "type": "text",
                    "text": {
                      "$ref": "title"
                    },
                    "style": "headline",
                    "maxLines": 1
                  },
                  {
                    "type": "spacer"
                  },
                  {
                    "type": "badge",
                    "text": {
                      "$ref": "location"
                    },
                    "tone": "brand"
                  }
                ]
              },
              {
                "type": "hstack",
                "gap": 8,
                "align": "center",
                "children": [
                  {
                    "type": "text",
                    "text": "距上课",
                    "style": "body"
                  },
                  {
                    "type": "timer",
                    "target": {
                      "$ref": "target"
                    },
                    "direction": "down",
                    "style": "title",
                    "weight": "semibold"
                  },
                  {
                    "type": "spacer"
                  },
                  {
                    "type": "date",
                    "date": {
                      "$ref": "target"
                    },
                    "format": "time",
                    "style": "caption",
                    "color": "muted"
                  }
                ]
              },
              {
                "type": "progress",
                "value": {
                  "$ref": "progress"
                },
                "color": "brand"
              },
              {
                "type": "sparkline",
                "values": {
                  "$ref": "trend"
                },
                "style": "line",
                "color": "brand",
                "frame": {
                  "width": "fill",
                  "height": 28
                }
              }
            ]
          }
        ]
      },
      "widgetLarge": {
        "type": "vstack",
        "gap": 12,
        "children": [
          {
            "type": "zstack",
            "align": "center",
            "frame": {
              "width": "fill",
              "height": 56
            },
            "children": [
              {
                "type": "shape",
                "kind": "roundedRectangle",
                "color": "brand",
                "opacity": 0.1,
                "cornerRadius": "medium",
                "frame": {
                  "width": "fill",
                  "height": "fill"
                }
              },
              {
                "type": "hstack",
                "gap": 8,
                "align": "center",
                "padding": 12,
                "frame": {
                  "width": "fill",
                  "height": "fill"
                },
                "children": [
                  {
                    "type": "image",
                    "source": {
                      "kind": "asset",
                      "name": "orbipin-mark"
                    },
                    "fit": "fit",
                    "cornerRadius": "medium",
                    "alt": "OrbiPin",
                    "frame": {
                      "width": 32,
                      "height": 32
                    }
                  },
                  {
                    "type": "vstack",
                    "gap": 0,
                    "children": [
                      {
                        "type": "text",
                        "text": {
                          "$ref": "title"
                        },
                        "style": "headline",
                        "maxLines": 1
                      },
                      {
                        "type": "date",
                        "date": {
                          "$ref": "target"
                        },
                        "format": "time",
                        "style": "caption",
                        "color": "muted"
                      }
                    ]
                  },
                  {
                    "type": "spacer"
                  },
                  {
                    "type": "badge",
                    "text": {
                      "$ref": "location"
                    },
                    "tone": "brand"
                  }
                ]
              }
            ]
          },
          {
            "type": "grid",
            "columns": 2,
            "gap": 8,
            "children": [
              {
                "type": "hstack",
                "gap": 8,
                "align": "center",
                "children": [
                  {
                    "type": "gauge",
                    "value": {
                      "$ref": "progress"
                    },
                    "style": "circular",
                    "color": "brand",
                    "frame": {
                      "width": 44,
                      "height": 44
                    }
                  },
                  {
                    "type": "text",
                    "text": "课程进度",
                    "style": "callout",
                    "color": "muted"
                  }
                ]
              },
              {
                "type": "hstack",
                "gap": 8,
                "align": "center",
                "children": [
                  {
                    "type": "timer",
                    "target": {
                      "$ref": "target"
                    },
                    "direction": "down",
                    "style": "title",
                    "weight": "semibold"
                  },
                  {
                    "type": "text",
                    "text": "后上课",
                    "style": "footnote",
                    "color": "muted"
                  }
                ]
              },
              {
                "type": "sparkline",
                "values": {
                  "$ref": "trend"
                },
                "style": "bar",
                "color": "accent",
                "frame": {
                  "width": "fill",
                  "height": 36
                }
              },
              {
                "type": "vstack",
                "gap": 4,
                "children": [
                  {
                    "type": "text",
                    "text": {
                      "$ref": "locationNote"
                    },
                    "style": "footnote",
                    "color": "warning",
                    "when": {
                      "ref": "showLocationChange",
                      "op": "eq",
                      "value": true
                    }
                  },
                  {
                    "type": "text",
                    "text": "地点",
                    "style": "caption",
                    "color": "muted"
                  },
                  {
                    "type": "text",
                    "text": {
                      "$ref": "location"
                    },
                    "style": "body",
                    "weight": "medium"
                  }
                ]
              }
            ]
          },
          {
            "type": "divider"
          },
          {
            "type": "hstack",
            "gap": 8,
            "align": "center",
            "children": [
              {
                "type": "button",
                "label": "我到了",
                "actionId": "mark-arrived",
                "style": "primary",
                "symbol": "checkmark",
                "when": {
                  "ref": "arrived",
                  "op": "eq",
                  "value": false
                }
              },
              {
                "type": "badge",
                "text": "已到",
                "tone": "success",
                "when": {
                  "ref": "arrived",
                  "op": "eq",
                  "value": true
                }
              },
              {
                "type": "spacer"
              },
              {
                "type": "link",
                "label": "详情",
                "url": "orbipin://surface/ai-class-next"
              }
            ]
          }
        ]
      },
      "lockScreen": {
        "type": "vstack",
        "gap": 8,
        "children": [
          {
            "type": "hstack",
            "gap": 8,
            "align": "center",
            "children": [
              {
                "type": "symbol",
                "name": "graduationcap.fill",
                "size": "small",
                "color": "brand"
              },
              {
                "type": "text",
                "text": {
                  "$ref": "title"
                },
                "style": "caption",
                "color": "muted",
                "maxLines": 1
              },
              {
                "type": "spacer"
              },
              {
                "type": "badge",
                "text": {
                  "$ref": "location"
                },
                "tone": "brand"
              }
            ]
          },
          {
            "type": "hstack",
            "gap": 8,
            "align": "center",
            "children": [
              {
                "type": "text",
                "text": "距上课",
                "style": "body"
              },
              {
                "type": "timer",
                "target": {
                  "$ref": "target"
                },
                "direction": "down",
                "style": "title",
                "weight": "semibold"
              },
              {
                "type": "spacer"
              },
              {
                "type": "button",
                "label": "我到了",
                "actionId": "mark-arrived",
                "style": "primary",
                "when": {
                  "ref": "arrived",
                  "op": "eq",
                  "value": false
                }
              },
              {
                "type": "badge",
                "text": "已到",
                "tone": "success",
                "when": {
                  "ref": "arrived",
                  "op": "eq",
                  "value": true
                }
              }
            ]
          },
          {
            "type": "progress",
            "value": {
              "$ref": "progress"
            },
            "color": "brand"
          }
        ]
      },
      "lockScreenCircular": {
        "type": "gauge",
        "value": {
          "$ref": "progress"
        },
        "style": "circular",
        "color": "brand",
        "frame": {
          "width": 56,
          "height": 56
        }
      },
      "lockScreenRectangular": {
        "type": "vstack",
        "gap": 4,
        "children": [
          {
            "type": "hstack",
            "gap": 4,
            "align": "center",
            "children": [
              {
                "type": "symbol",
                "name": "graduationcap.fill",
                "size": "small",
                "color": "brand"
              },
              {
                "type": "text",
                "text": {
                  "$ref": "shortTitle"
                },
                "style": "caption",
                "weight": "semibold",
                "maxLines": 1
              }
            ]
          },
          {
            "type": "hstack",
            "gap": 4,
            "align": "center",
            "children": [
              {
                "type": "timer",
                "target": {
                  "$ref": "target"
                },
                "direction": "down",
                "style": "body",
                "weight": "semibold"
              },
              {
                "type": "text",
                "text": {
                  "$ref": "location"
                },
                "style": "caption",
                "color": "muted"
              }
            ]
          }
        ]
      },
      "lockScreenInline": {
        "type": "hstack",
        "gap": 4,
        "align": "center",
        "children": [
          {
            "type": "symbol",
            "name": "graduationcap.fill",
            "size": "small",
            "color": "brand"
          },
          {
            "type": "text",
            "text": {
              "$ref": "shortTitle"
            },
            "style": "caption",
            "weight": "semibold"
          }
        ]
      },
      "islandMinimal": {
        "type": "symbol",
        "name": "graduationcap.fill",
        "size": "small",
        "color": "brand"
      },
      "islandCompactLeading": {
        "type": "symbol",
        "name": "graduationcap.fill",
        "size": "small",
        "color": "brand"
      },
      "islandCompactTrailing": {
        "type": "timer",
        "target": {
          "$ref": "target"
        },
        "direction": "down",
        "style": "caption",
        "weight": "semibold",
        "color": "text"
      },
      "islandExpandedLeading": {
        "type": "hstack",
        "gap": 4,
        "align": "center",
        "children": [
          {
            "type": "symbol",
            "name": "graduationcap.fill",
            "size": "small",
            "color": "brand"
          },
          {
            "type": "badge",
            "text": {
              "$ref": "location"
            },
            "tone": "brand"
          }
        ]
      },
      "islandExpandedTrailing": {
        "type": "date",
        "date": {
          "$ref": "target"
        },
        "format": "time",
        "style": "caption",
        "color": "muted"
      },
      "islandExpandedBottom": {
        "type": "hstack",
        "gap": 8,
        "align": "center",
        "children": [
          {
            "type": "text",
            "text": "距上课",
            "style": "body"
          },
          {
            "type": "timer",
            "target": {
              "$ref": "target"
            },
            "direction": "down",
            "style": "title",
            "weight": "semibold"
          },
          {
            "type": "spacer"
          },
          {
            "type": "button",
            "label": "我到了",
            "actionId": "mark-arrived",
            "style": "primary",
            "when": {
              "ref": "arrived",
              "op": "eq",
              "value": false
            }
          },
          {
            "type": "badge",
            "text": "已到",
            "tone": "success",
            "when": {
              "ref": "arrived",
              "op": "eq",
              "value": true
            }
          }
        ]
      },
      "menuBar": {
        "type": "hstack",
        "gap": 4,
        "align": "center",
        "children": [
          {
            "type": "symbol",
            "name": "graduationcap.fill",
            "size": "small",
            "color": "brand"
          },
          {
            "type": "text",
            "text": {
              "$ref": "location"
            },
            "style": "caption",
            "weight": "medium"
          }
        ]
      }
    }
  }
};

export const CAMPUS_SAMPLE_VIEW = CAMPUS_SAMPLE.view as unknown as ViewDocument;
