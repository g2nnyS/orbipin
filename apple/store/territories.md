# 首发地区与年龄分级核对

核对日期为 2026 年 12 月 20 日。这是给账户持有人的发布草稿。首版按免费、无广告、无内购、个人开发者准备。中国大陆暂不发行，欧盟仍待决定。其余市场逐项选定，不预设全部开放。以下建议不代替实际账户声明、当地法律判断或 Apple 审核结论。

## 先确定开放哪些商店

在 App Store Connect 的「价格与销售范围」中[设置初始价格](https://developer.apple.com/cn/help/app-store-connect/manage-app-pricing/set-a-price/)，选择免费。进入「App 供应情况」后选择「特定国家或地区」，只勾选已核实的商店。建议关闭自动加入新商店的选项。用户可访问的商店由 Apple 账户的国家或地区决定，英语与简体中文可同时保留。参见 [Apple 销售范围说明](https://developer.apple.com/cn/help/app-store-connect/manage-your-apps-availability/manage-availability-for-your-app-on-the-app-store/)。

| 地区或身份 | 建议与核对项 |
| --- | --- |
| 中国大陆 | 本次不勾选。无需为了本次首发在中国大陆合规页填写未经核实的结论。将来考虑上架时，分别核实 App 备案、是否提供 AI 生成合成服务、是否具有需做安全评估的功能。两项合规声明须按实际功能填写并通过验证。[Apple 中国大陆合规说明](https://developer.apple.com/cn/help/app-store-connect/manage-compliance-information/view-china-mainland-compliance-information/) |
| 开发者主体所在地 | 由本人确认注册身份和实际经营地。如属于中国大陆内容提供商，还应检查「商务」中的主体资料和[国务院令第 810 号相关提示](https://developer.apple.com/cn/help/app-store-connect/manage-compliance-information/manage-information-for-state-council-decree-no-810)。排除某个商店不自动取消主体或实际经营活动产生的义务。 |
| 欧盟 27 国 | 待账户持有人完成下方 DSA 自评、明确公开联系方式及数据处理安排后，再决定是否勾选。英国、瑞士和非欧盟的欧洲经济区商店需分别核对。 |
| 美国 | 初选时核对州级年龄保证、监护人同意及重大变更要求。参阅 [Apple 德州更新](https://developer.apple.com/news/?id=sg176nne)和[其他地区年龄要求](https://developer.apple.com/cn/news/?id=f5zj08ey)。不能按州分别勾选美国商店。 |
| 澳大利亚、新加坡、巴西 | 先看系统算出的当地分级。Apple 对这些商店的 18+ App 有额外下载年龄要求。巴西另有本地分级规则。是否需在 App 内执行年龄保证，按当地实际适用范围另判。 |
| 其他拟开放市场 | 如加拿大、英国、中国香港、中国台湾或日本等，逐个确认语言、用户支持、隐私与跨境处理、儿童保护及当地经营要求。检查后台该地区的状态和补充问题后再开放。 |

### 欧盟交易商身份

- **账户层面需要作答。** 在「商务」中检查 DSA 状态。即便本次不选欧盟，也要核对账户下其他 App 在欧盟的分发及交易商身份。如账户没有任何 App 在欧盟分发，按 Apple 的“不在欧盟分发”选项处理。
- **决定在欧盟发布时重新自评。** 考虑经营身份、盈利计划、销售与推广活动。个人注册或本版免费都不能单独决定身份。若其他 App 已构成交易商活动，核对账户级声明，再核对 OrbiPin 的单独设置。
- **属于交易商时**，个人开发者需提供可验证的地址或邮政信箱、电话和邮箱，供欧盟商品页公开。核实付款账户、证明文件和合规承诺。请本人在 Apple 后台提交，证件、地址和电话不入库。非交易商也应如实声明并查看消费者提示。详见 [Apple DSA 交易商指南](https://developer.apple.com/cn/help/app-store-connect/manage-compliance-information/manage-european-union-digital-services-act-trader-requirements)。
- **数据保护需另行检查。** 在向欧盟用户提供服务前，结合实际处理主体、Akamai 洛杉矶主机、Cloudflare、外部 API 和自选 Agent，确认适用的隐私义务和跨境处理安排。若涉及受 GDPR 第五章约束的传输，核实适用的充分性决定或其他传输机制。参见[欧盟委员会国际数据传输指南](https://commission.europa.eu/law/law-topic/data-protection/international-dimension-data-protection/rules-international-data-transfers_en)。

## 年龄分级问卷

建议按「效率」或「工具」类别核对，无儿童专区定位。依据当前自带示例、原生展示能力和私人工作区逐项判断。正式填写前还要复核可接入的数据源、链接、远程图片和可预见内容。以 Apple 返回的各地区、各系统版本分级为准。

| 问卷项 | 当前建议 | 核对依据 |
| --- | --- | --- |
| 家长控制、年龄保证 | 否 | 未见这两项功能。通过 Apple 登录和系统通知授权均不能验证年龄。 |
| 不受限的网页访问 | 倾向否 | 卡片中的链接交给系统打开，未见内嵌任意网页浏览器。若正式版允许在 App 内任意浏览，须改答。 |
| 用户生成内容、社交媒体 | 倾向否 | Apple 此处关注用户内容的广泛分发。卡片在本人工作区使用，未见公开作品库、社区动态或互相分享机制。隐私问卷仍包括用户内容。 |
| 禁止未满 13 周岁使用社交媒体 | 不适用 | 未提供社交媒体服务，也没有实现年龄检查。若界面显示此项，不声明已实施该限制。 |
| 信息和聊天、共享位置、广告 | 否 | 无用户间消息、现实位置共享或付费推广。复制到外部 Agent 的私密指令和自己的自动化提醒不构成内置聊天。 |
| 约会与人际关系、粗俗语言、恐怖主题、烟酒或毒品 | 否或无 | 官方提供的功能和示例均无这类内容。 |
| 医疗或治疗信息、健康或保健主题 | 否或无 | 通用计时、计数和出门清单未提供医疗、运动或生活方式建议。 |
| 成人主题、色情或裸体、各类暴力、武器 | 无 | 逐项核对实际内容和出现频率。 |
| 赌博、模拟赌博、竞赛、抽奖箱 | 否或无 | 无下注、付费随机奖励或用户排名竞赛。 |

Apple 从 2026 年 11 月 16 日起新增位置共享和约会类描述项，所有 App 须在 2027 年 1 月 12 日前完成相应声明。首发即按当前问卷填写。参考 [Apple 最新描述项](https://developer.apple.com/cn/news/?id=yxkh08us)及[年龄分级定义](https://developer.apple.com/cn/help/app-store-connect/reference/app-information/age-ratings-values-and-definitions/)。

**还需核对运行时年龄要求。** 当前工程未见 Declared Age Range 或 PermissionKit 接入。若某个目标地区要求开发者核验年龄、限制未成年人访问或处理监护人同意，先按 [Apple 年龄保证问答](https://developer.apple.com/support/age-assurance/)实现并在沙盒验证，再开放相应市场。商店年龄分级本身不能完成这些操作。

## 其他提交项

- [ ] 核对发行人、版权、第三方素材及数据源的使用权。用户可以指定外部 API 和图片，需单独核实内容版权声明。不要仅根据自带示例无外部依赖就认定整个产品没有第三方内容。
- [ ] 当前主 App 配置 `ITSAppUsesNonExemptEncryption = NO`。核实正式归档与依赖仅使用系统加密或符合其他豁免条件，尤其复查法国要求。后端的密钥处理与随 App 分发的代码分别核对。参见 [Apple 加密出口合规](https://developer.apple.com/cn/help/app-store-connect/reference/app-information/export-compliance-documentation-for-encryption/)。
- [ ] 目前没有医疗用途。如改变类别或在问卷中频繁涉及医疗信息，复查[受监管医疗设备声明](https://developer.apple.com/cn/help/app-store-connect/manage-app-information/declare-regulated-medical-device-status)。若要填写[辅助功能信息标签](https://developer.apple.com/cn/help/app-store-connect/manage-app-accessibility/overview-of-accessibility-nutrition-labels/)，先用正式构建验证完整常用流程。
- [ ] 复核[隐私问卷](privacy.md)和[首发资料](README.md)。使用可正式提交的构建，保留手动发布。上线前由账户持有人确认最终国家或地区清单、声明和实际联系方式。
