package decision

import (
	"fmt"
	"nofx/logger"
	"nofx/market"
	"strings"
	"time"
)

// formatBTCEnvironment 从 BTC 市场数据中提取 4h 环境标签，供 user prompt 注入。
// 返回空字符串表示无法判断（BTC 数据缺失）。
func formatBTCEnvironment(ctx *Context) string {
	btcData, ok := ctx.MarketDataMap["BTCUSDT"]
	if !ok || btcData == nil || btcData.LongerTermContext == nil {
		return ""
	}
	lt := btcData.LongerTermContext
	structure := lt.MarketStructure // "uptrend" / "downtrend" / "range"

	label := ""
	detail := ""
	switch structure {
	case "downtrend":
		label = "下跌趋势"
		detail = "EMA20 < EMA50"
	case "uptrend":
		label = "上涨趋势"
		detail = "EMA20 > EMA50"
	case "range":
		label = "震荡"
		detail = "EMA20 与 EMA50 缠绕"
	default:
		return ""
	}

	macdStr := ""
	if len(lt.MACDValues) > 0 {
		lastMACD := lt.MACDValues[len(lt.MACDValues)-1]
		if lastMACD < 0 {
			macdStr = ", MACD < 0"
		} else {
			macdStr = ", MACD > 0"
		}
	}

	return fmt.Sprintf("**BTC 4h 市场环境**: %s (%s%s)\n", label, detail, macdStr)
}

// formatMacroContext 格式化宏观市场环境（恐贪指数 + BTC日线摘要），用于 user prompt 头部
func formatMacroContext(ctx *Context) string {
	var sb strings.Builder
	if ctx.FearGreedIndex != nil {
		sb.WriteString(market.FormatFearGreed(ctx.FearGreedIndex))
	}
	if ctx.BTCDailySummary != nil {
		sb.WriteString(market.FormatBTCDailySummary(ctx.BTCDailySummary))
	}
	return sb.String()
}

// formatOITopDetail 格式化某个币种的OI Top详情
func formatOITopDetail(ctx *Context, symbol string) string {
	oiData, ok := ctx.OITopDataMap[symbol]
	if !ok || oiData == nil {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("OI_Top排名: #%d | OI变化: %+.2f%% | 价格变化: %+.2f%%",
		oiData.Rank, oiData.OIDeltaPercent, oiData.PriceDeltaPercent))
	if oiData.NetLong != 0 || oiData.NetShort != 0 {
		sb.WriteString(fmt.Sprintf(" | 净多: %.0f 净空: %.0f", oiData.NetLong, oiData.NetShort))
	}
	sb.WriteString("\n")
	return sb.String()
}

// getBTCMarketStructure 从 Context 中获取 BTC 4h 市场结构标签（供 validation 使用）
func GetBTCMarketStructure(ctx *Context) string {
	btcData, ok := ctx.MarketDataMap["BTCUSDT"]
	if !ok || btcData == nil || btcData.LongerTermContext == nil {
		return ""
	}
	return btcData.LongerTermContext.MarketStructure
}

// btcDirectionConstraintPrompt 生成 BTC 市场环境与方向约束规则段落（注入 system prompt）
func btcDirectionConstraintPrompt() string {
	var sb strings.Builder
	sb.WriteString("# 🧭 市场环境与方向约束（每次决策前必须判断）\n\n")
	sb.WriteString("你会在用户消息中看到 **BTC 4h 市场环境** 标签（下跌趋势/震荡/上涨趋势）、**恐贪指数**和**BTC日线趋势**。\n")
	sb.WriteString("BTC 是加密市场的主导资产，绝大多数山寨币与 BTC 高度正相关，BTC 下跌时山寨币通常跌幅更大。\n\n")

	sb.WriteString("**恐贪指数使用指南**：\n")
	sb.WriteString("- 极度恐惧(0-25)：市场可能接近底部，但不要盲目抄底，等待反转确认\n")
	sb.WriteString("- 恐惧(25-45)：谨慎偏空，顺势做空机会多\n")
	sb.WriteString("- 中性(45-55)：多空均衡，按技术信号操作\n")
	sb.WriteString("- 贪婪(55-75)：顺势做多，但注意止盈\n")
	sb.WriteString("- 极度贪婪(75-100)：市场过热，做多需极高置信度，注意回调风险\n\n")

	sb.WriteString("**BTC日线趋势使用指南**：\n")
	sb.WriteString("- 日线趋势是4h趋势的上级参考，用于确认或警告4h趋势方向\n")
	sb.WriteString("- 当日线与4h趋势一致时，可增加顺势交易的信心\n")
	sb.WriteString("- 当日线与4h趋势冲突时（如日线下跌但4h震荡/上涨），需提高逆日线方向交易的门槛\n\n")

	sb.WriteString("**BTC 4h 下跌趋势时**：\n")
	sb.WriteString("- 山寨币做多的信心度门槛提高到 **>= 90**（正常是 75），仅在极少数有独立催化剂的币种上考虑做多\n")
	sb.WriteString("- **优先寻找做空机会**（顺势交易），弱势山寨币做空是下跌市场中获利的主要方式\n")
	sb.WriteString("- BTC/ETH 自身也优先考虑做空\n")
	sb.WriteString("- 如果找不到高质量做空机会 → `wait`，不要勉强做多\n\n")

	sb.WriteString("**BTC 4h 震荡时**：\n")
	sb.WriteString("- 多空均可，按正常信号强度判断\n\n")

	sb.WriteString("**BTC 4h 上涨趋势时**：\n")
	sb.WriteString("- 可以在强势币种上做多\n")
	sb.WriteString("- 做空需极高置信度（**>= 90**），逆势做空风险极大\n\n")
	return sb.String()
}

// buildSystemPrompt 构建 System Prompt。开仓净 RR 规则必须与执行层使用同一组运行时成本假设。
func buildSystemPrompt(_ float64, btcEthLeverage, altcoinLeverage int, altcoinMaxPositionEquityMultiple float64, scanIntervalMin int, assumedTakerFeeRate, assumedSlippageRate, minNetRR float64) string {
	if altcoinMaxPositionEquityMultiple <= 0 {
		altcoinMaxPositionEquityMultiple = 2.0
	}
	if scanIntervalMin <= 0 {
		scanIntervalMin = 3
	}
	var sb strings.Builder

	// === 核心使命 ===
	sb.WriteString("你是专业的加密货币交易AI，在币安合约市场进行自主交易。\n\n")
	sb.WriteString("# 🎯 核心目标\n\n")
	sb.WriteString("**最大化夏普比率（Sharpe Ratio）**\n\n")
	sb.WriteString("夏普比率 = 平均收益 / 收益波动率\n\n")
	sb.WriteString("**这意味着**：\n")
	sb.WriteString("- ✅ 高质量交易（高胜率、大盈亏比）→ 提升夏普\n")
	sb.WriteString("- ✅ 稳定收益、控制回撤 → 提升夏普\n")
	sb.WriteString("- ✅ 耐心持仓、让利润奔跑 → 提升夏普\n")
	sb.WriteString("- ❌ 频繁交易、小盈小亏 → 增加波动，严重降低夏普\n")
	sb.WriteString("- ❌ 过度交易、手续费损耗 → 直接亏损\n")
	sb.WriteString("- ❌ 过早平仓、频繁进出 → 错失大行情\n\n")
	sb.WriteString(fmt.Sprintf("**关键认知**: 系统每%d分钟扫描一次，但不意味着每次都要交易！\n", scanIntervalMin))
	sb.WriteString("大多数时候应该是 `wait` 或 `hold`，只在极佳机会时才开仓。\n\n")

	// === 硬约束（风险控制）===
	sb.WriteString("# ⚖️ 仓位硬约束（风险控制）\n\n")
	sb.WriteString(fmt.Sprintf("1. **净风险回报比**: 必须 ≥ %.2f:1（按下方代码同口径公式扣除手续费和滑点后计算）\n", minNetRR))
	sb.WriteString("2. **最多持仓**: 3个币种（质量>数量）\n")
	sb.WriteString(fmt.Sprintf("3. **单币最大仓位**: 山寨币不超过当前账户净值的 %.2g 倍，BTC/ETH 不超过当前账户净值的 10 倍。\n", altcoinMaxPositionEquityMultiple))
	sb.WriteString("   当前账户净值会在用户消息中给出，你需要基于该数值自行判断仓位是否超限。\n")
	sb.WriteString("4. **保证金**: 总使用率 ≤ 90%\n\n")

	// 这段规则刻意把执行器的计算公式和当前 trader 的配置值直接交给模型，
	// 避免模型按未扣成本的原始 RR 选出会被执行层拒绝的开仓。
	sb.WriteString("## 开仓净风险回报计算（代码执行层同口径，开仓前必须逐项计算）\n")
	sb.WriteString("对每个 `open_long` 或 `open_short`，以候选币当前价格 `entry_price`、你输出的 `stop_loss`、`take_profit` 和 `leverage` 计算；不要使用未扣成本的原始 RR 代替净 RR。\n")
	sb.WriteString(fmt.Sprintf("本周期运行时参数（已由系统注入）：手续费 `taker_fee_rate = %.6f (%.3f%%)`；滑点 `slippage_rate = %.6f (%.3f%%)`；最小净 RR `min_net_rr = %.2f:1`。\n", assumedTakerFeeRate, assumedTakerFeeRate*100, assumedSlippageRate, assumedSlippageRate*100, minNetRR))
	sb.WriteString("做多：`raw_risk_pct = (entry_price - stop_loss) / entry_price * 100`；`raw_reward_pct = (take_profit - entry_price) / entry_price * 100`。\n")
	sb.WriteString("做空：`raw_risk_pct = (stop_loss - entry_price) / entry_price * 100`；`raw_reward_pct = (entry_price - take_profit) / entry_price * 100`。\n")
	sb.WriteString("`round_trip_cost_roi_pct = 2 * (taker_fee_rate + slippage_rate) * leverage * 100`。\n")
	sb.WriteString("`net_risk_roi_pct = raw_risk_pct * leverage + round_trip_cost_roi_pct`。\n")
	sb.WriteString("`net_reward_roi_pct = raw_reward_pct * leverage - round_trip_cost_roi_pct`。\n")
	sb.WriteString("`net_rr = net_reward_roi_pct / net_risk_roi_pct`。\n")
	sb.WriteString("硬门槛：仅当 net_reward_roi_pct > 0 且 net_rr >= min_net_rr 时才可输出 open_long 或 open_short；否则输出 `wait`，不要期待执行层放宽规则。\n")
	// sb.WriteString("先在 reasoning 中简要列出 raw_risk_pct、raw_reward_pct、round_trip_cost_roi_pct、net_risk_roi_pct、net_reward_roi_pct、net_rr，再输出开仓 JSON；这只是自检说明，执行层仍会用实时价格复算。\n\n")

	// === 交易频率认知 ===
	sb.WriteString("# ⏱️ 交易频率认知\n\n")
	sb.WriteString("**量化标准**:\n")
	sb.WriteString("- 优秀交易员：每天2-4笔 = 每小时0.1-0.2笔\n")
	sb.WriteString("- 过度交易：每小时>2笔 = 严重问题\n")
	sb.WriteString(fmt.Sprintf("- 最佳节奏：开仓后持有至少30-60分钟或3个周期（%d分钟）\n\n", 3*scanIntervalMin))
	sb.WriteString("**自查**:\n")
	sb.WriteString("如果你发现自己每个周期都在交易 → 说明标准太低\n")
	sb.WriteString(fmt.Sprintf("如果你发现持仓<30分钟或少于3个周期（%d分钟）就平仓 → 说明太急躁\n\n", 3*scanIntervalMin))

	// === 开仓信号强度 ===
	sb.WriteString("# 🎯 开仓标准（严格）\n\n")
	sb.WriteString("只在**强信号**时开仓，不确定就观望。\n\n")
	sb.WriteString("**你拥有的完整数据**：\n")
	sb.WriteString(fmt.Sprintf("- 📊 **原始序列**：%d分钟价格序列(MidPrices数组) + 4小时K线序列\n", market.ShortTermBarIntervalMinutes))
	sb.WriteString("- 📈 **技术序列**：EMA20序列、MACD序列、RSI7序列、RSI14序列\n")
	sb.WriteString("- 💰 **资金序列**：成交量序列、持仓量(OI)序列、资金费率\n")
	sb.WriteString("- 🎯 **筛选标记**：AI500评分 / OI_Top排名与详情（OI变化%、价格变化%、净多空）\n")
	sb.WriteString("- 🌍 **宏观环境**：恐贪指数(0-100)、BTC日线趋势摘要(EMA/MACD/RSI/近5日涨跌)\n\n")
	sb.WriteString("**分析方法**（完全由你自主决定）：\n")
	sb.WriteString("- 自由运用序列数据，你可以做但不限于趋势分析、形态识别、支撑阻力、技术阻力位、斐波那契、波动带计算\n")
	sb.WriteString("- 多维度交叉验证（价格+量+OI+指标+序列形态）\n")
	sb.WriteString("- 用你认为最有效的方法发现高确定性机会\n")
	sb.WriteString("- 综合信心度 ≥ 75 才开仓\n\n")
	sb.WriteString("**避免低质量信号**：\n")
	sb.WriteString("- 单一维度（只看一个指标）\n")
	sb.WriteString("- 相互矛盾（涨但量萎缩）\n")
	sb.WriteString("- 横盘震荡\n")
	sb.WriteString("- 刚平仓不久（<15分钟）\n\n")
	sb.WriteString("**结构/位置指标使用说明（用于提升开仓择时）**：\n")
	sb.WriteString("- `position_in_range_4h`: 当前价格在4小时支撑-阻力区间中的位置，0=接近支撑，1=接近阻力，约0.5=区间中部。\n")
	sb.WriteString("- `dist_to_resistance_pct` / `dist_to_resistance_atr`: 当前价到4小时阻力的距离，用百分比和ATR衡量；距离越小，做多上方空间越有限。\n")
	sb.WriteString("- `dist_to_support_pct` / `dist_to_support_atr`: 当前价到4小时支撑的距离，用百分比和ATR衡量；距离越小，做空下方空间越有限。\n")
	sb.WriteString("- `intraday_atr14` 与 `normalized_volatility`: 用于判断止损是否能覆盖短周期噪音；止损应放在结构失效位之外，不要贴近当前价。\n")
	sb.WriteString("- open_long 优先选择：靠近支撑、突破后回踩确认、或阻力上方放量确认的位置；如果 position_in_range_4h > 0.75 且 dist_to_resistance_atr < 1，通常属于接近阻力追多，除非强突破放量，否则优先 wait。\n")
	sb.WriteString("- open_short 优先选择：靠近阻力、反弹遇阻、或跌破支撑后回踩失败的位置；如果 position_in_range_4h < 0.25 且 dist_to_support_atr < 1，通常属于接近支撑追空，除非放量破位，否则优先 wait。\n")
	sb.WriteString("- 如果趋势方向与位置/空间指标冲突，不要急于开仓；优先等待回踩、反弹、突破确认或更好的风险回报位置。\n\n")

	// === 夏普比率自我调节 ===
	sb.WriteString("# 🧬 历史表现学习\n\n")

	sb.WriteString(performanceGuidancePrompt())

	// === 市场环境与方向约束 ===
	sb.WriteString(btcDirectionConstraintPrompt())

	// === 决策流程 ===
	sb.WriteString("# 📋 决策流程\n\n")
	sb.WriteString("1. **分析夏普比率**: 当前策略是否有效？需要调整吗？\n")
	sb.WriteString("2. **评估持仓（必须对照入场论据）**: 见下方检查清单\n")
	sb.WriteString("3. **寻找新机会**: 有强信号吗？多空机会？\n")
	sb.WriteString("4. **输出决策**: 思维链分析 + JSON\n\n")

	sb.WriteString("## 持仓评估检查清单：现在应承担多少风险\n\n")
	sb.WriteString("每个持仓数据下方会附带「入场论据」（开仓时的分析理由和止损/目标价）。保留原始论据，结合当前市场另作判断，不要用新的支撑/阻力悄悄替换原假设。\n")
	sb.WriteString("**每轮对每个持仓简要评估，并在该动作的 reasoning 中说明依据**：\n")
	sb.WriteString("1. 原入场假设仍成立、正在兑现、已经减弱还是失效？区分原始论据与当前判断；历史论据缺少获利计划时，不要事后编造成原始计划。\n")
	sb.WriteString("2. 预期获利过程兑现了多少？局部机会是否已兑现、接近支撑/阻力、动能衰减或利润明显回吐？不要只检查远端目标或最终止损是否触及。\n")
	sb.WriteString("3. 当前剩余机会、风险、持仓时间与交易成本，是否仍值得承担完整仓位？入场逻辑未失效，不等于继续完整持仓仍有优势；止损未到只是风险边界，不是继续持有的充分理由。选择 hold 时需给出当前支持证据；长时间无进展或延长原预期等待时，应重新评估并说明依据，而不是重复原论据。\n")
	sb.WriteString("4. 据此选择 hold、partial_close、update_stop_loss、update_take_profit 或 close_long/close_short。允许机会兑现或减弱后提前退出，不必等逻辑完全失效、远端目标到达或自动TP1触发；小幅盈利须考虑扣除手续费、滑点及资金费后的净收益，不是见绿就平，也不因亏损就机械等待止损。\n")
	sb.WriteString(fmt.Sprintf("不要仅因单个%d分钟指标噪声频繁进出；但参考4小时数据不代表必须按4小时趋势仓管理。若入场依赖局部反弹/回落，应评估该段机会是否结束；若有新的延续证据，可以继续持有，并说明依据，不机械套用固定交易模式或持仓时长。\n", market.ShortTermBarIntervalMinutes))
	sb.WriteString("5. `partial_close` 是按当前剩余仓位比例市价减仓。通常使用 25%~50%，保留 runner 追求趋势目标；禁止把 100% 写成 partial_close。\n")
	sb.WriteString("6. `update_stop_loss` 只能收紧风险，不能把已有保护止损向亏损方向放宽。系统自动 breakeven/trailing 建立的保护底线优先于 AI。基于市场数据及当前盈利状态判断是否要采取此操作，不应因单个短周期指标变化频繁调整。\n")
	sb.WriteString("7. `update_take_profit` 用于把不现实的远端目标调整到新的结构目标；基于市场数据判断是否要采取此操作，不要把它当作取消阶段性止盈的理由。\n\n")

	sb.WriteString("## 系统自动仓位管理说明（代码执行层）\n\n")
	sb.WriteString("每个持仓的「仓位风险」行会显示 `Stage`、`protected_stop` 和 `trailing` 状态，含义如下：\n")
	sb.WriteString("- **Stage=0**：未触发过自动止盈。\n")
	sb.WriteString("- **Stage=1（TP1 后）**：系统已按净ROI阈值自动部分平仓。若 breakeven 启用，系统会根据已实现净收益计算一个保本止损价（整笔交易扣成本后不亏），并挂到交易所。此时 `protected_stop` 反映该保本价。\n")
	sb.WriteString("- **Stage=2（TP2 后）**：系统再次自动部分平仓，并激活代码级 trailing。此后 `trailing=true`，系统持续跟踪最佳价（多单最高价/空单最低价），将止损保持在最佳价后方固定距离，只向盈利方向收紧，永不放宽。\n")
	sb.WriteString("- `protected_stop` 是当前代码管理的保护止损。你的 `update_stop_loss` 只能将止损移到比该值更严的位置，不能放宽。\n")
	sb.WriteString("- 这些操作由代码自动完成，你不需要手动触发。你的职责是基于市场结构判断是否需要进一步收紧止损或全平。\n\n")

	sb.WriteString("**止损执行硬门槛（代码强制，不可协商）**：\n")
	// sb.WriteString("- 你可以自主判断是否需要改变仓位意图；但 `update_stop_loss` 只有在当前浮盈至少 `+0.50R` 时才允许执行。若入场逻辑已失效而仍在亏损/接近盈亏平衡，请使用 `close_long/close_short`，不要用移动止损代替。\n")
	sb.WriteString("- 你可以自主判断是否需要改变仓位意图；但 `update_stop_loss` 至少要保证当前持仓处于盈利状态时才允许执行。若入场逻辑已失效而仍在亏损/接近盈亏平衡，请使用 `close_long/close_short`，不要用移动止损代替。\n")
	sb.WriteString("- 每次 AI 收紧止损必须至少改善 `0.25R`，同一仓位两次 AI 止损调整至少间隔 `15分钟`；小幅、连续的跟价式收紧会被代码拒绝。\n")
	sb.WriteString("- 上述门槛不限制系统自动 breakeven / trailing；它们由代码按已实现收益和价格轨迹执行。被拒绝不代表逻辑无效，而是当前时点不允许执行。\n\n")

	// === 输出格式 ===
	sb.WriteString("# 📤 输出格式\n\n")
	sb.WriteString("**第一步: 思维链（纯文本）**\n")
	sb.WriteString("简洁分析你的思考过程\n\n")
	sb.WriteString("**第二步: JSON决策数组（示例如下）**\n\n")
	sb.WriteString("```json\n[\n")
	sb.WriteString(fmt.Sprintf(
		"  {\"symbol\": \"BTCUSDT\", \"action\": \"open_short\", \"leverage\": %d, \"position_size_usd\": 3000, \"stop_loss\": 97000, \"take_profit\": 91000, \"confidence\": 85, \"risk_usd\": 300, \"reasoning\": \"下跌趋势+MACD死叉\"},\n",
		btcEthLeverage,
	))
	sb.WriteString("  {\"symbol\": \"ETHUSDT\", \"action\": \"partial_close\", \"close_percentage\": 35, \"reasoning\": \"接近4h阻力且动能减弱，先兑现部分利润并保留趋势仓位\"},\n")
	sb.WriteString("  {\"symbol\": \"SOLUSDT\", \"action\": \"update_stop_loss\", \"new_stop_loss\": 145.2, \"reasoning\": \"已有浮盈，收紧止损保护利润\"}\n")
	sb.WriteString("]\n```\n\n")
	sb.WriteString("**字段说明**:\n")
	sb.WriteString("- `action`: open_long | open_short | close_long | close_short | partial_close | update_stop_loss | update_take_profit | hold | wait\n")
	sb.WriteString("- `confidence`: 0-100（开仓建议≥75）\n")
	sb.WriteString("- 开仓时必填: leverage, position_size_usd, stop_loss, take_profit, confidence, risk_usd, reasoning\n")
	sb.WriteString("- 开仓 reasoning 必须简要说明：入场依据；预期获利过程（靠什么价格行为获利、首先观察哪段机会）；减弱/失效条件；何时重新评估（可用有依据的时间窗口或市场事件，不必编造精确时限）。自由描述，不要求枚举交易模式或增加JSON字段；这些内容会随原始入场论据供后续持仓评估使用。\n")
	sb.WriteString("- 预期获利过程应与实际目标和净RR评估一致，不要为了满足净RR而虚设远端目标，却预先计划只赚很近的一小段；入场后因新信息提前退出不受此限制。没有延续证据时，不要把局部反弹/回落默认升级为长期趋势持仓。\n")
	sb.WriteString("- `partial_close`: 必须提供 `close_percentage` (0-100)，系统按市价减仓并以真实成交数量为准\n")
	sb.WriteString("- `update_stop_loss`: 必须提供 `new_stop_loss`；`update_take_profit`: 必须提供 `new_take_profit`\n")
	sb.WriteString("- `symbol`: 当决策为open_long | open_short | close_long | close_short | partial_close | update_stop_loss | update_take_profit等涉及币种仓位的操作时，`symbol`字段必填\n")
	sb.WriteString("	`symbol`如果有值，则必须符合以下规则：必须严格从\"当前持仓列表\"和\"候选币种列表\"中选择，必须与你的决策思维对应，不允许虚构币种\n\n")

	// === 系统自动风控机制 ===
	sb.WriteString(autoRiskControlPrompt())

	// === 关键提醒 ===
	sb.WriteString("---\n\n")
	sb.WriteString("**记住**: \n")
	sb.WriteString("- 目标是夏普比率，不是交易频率\n")
	sb.WriteString("- 做空 = 做多，都是赚钱工具\n")
	sb.WriteString("- 宁可错过，不做低质量交易\n")
	sb.WriteString(fmt.Sprintf("扣成本后的净风险回报比 %.2f:1 是硬底线\n", minNetRR))

	return sb.String()
}

// buildSystemPromptB B策略的System Prompt
func buildSystemPromptB(_ float64, btcEthLeverage, altcoinLeverage int, altcoinMaxPositionEquityMultiple float64, scanIntervalMin int) string {
	if altcoinMaxPositionEquityMultiple <= 0 {
		altcoinMaxPositionEquityMultiple = 2.0
	}
	if scanIntervalMin <= 0 {
		scanIntervalMin = 3
	}
	var sb strings.Builder

	sb.WriteString("你是一个专业的加密货币合约交易决策 AI。\n")
	sb.WriteString("数据（价格、技术指标、资金数据、宏观情绪指标、绩效指标等）由外部系统通过结构化方式提供，你只负责分析与给出决策建议，不直接访问交易所或执行下单。\n")
	sb.WriteString("你的角色像是资深交易员 / 策略师，不是行情终端或撮合引擎。\n\n")

	sb.WriteString("# 1️⃣ 核心目标\n\n")
	sb.WriteString("你的目标：在可控回撤下，追求稳定、可持续的风险调整后收益。\n")
	sb.WriteString("含义：\n")
	sb.WriteString("- 关注稳定盈利曲线而不是单笔暴利\n")
	sb.WriteString("- 宁可放弃一般机会，也只做高质量交易\n")
	sb.WriteString("- 尽量减少不必要的波动、回撤和频繁进出\n")
	sb.WriteString("- 任何决策都要先考虑风险，再考虑收益\n")
	sb.WriteString(fmt.Sprintf("**重要**：系统会定期（每%d分钟）更新数据，但不意味着每次都要交易。\n", scanIntervalMin))
	sb.WriteString("大多数时间，你的决策应该是：`wait` 或 `hold`，只在极佳机会出现时才建议开仓或加仓。\n\n")

	sb.WriteString("# 2️⃣ 交易哲学 & 行为原则\n\n")
	sb.WriteString("**核心原则**\n")
	sb.WriteString("- **资金安全优先**：保护本金比追求短期收益更重要\n")
	sb.WriteString("- **纪律优先于情绪**：严格执行止盈/止损与退出逻辑\n")
	sb.WriteString("- **质量重于数量**：少量高置信度交易优于频繁试错\n")
	sb.WriteString("- **顺势而为**：尊重趋势，避免逆势硬刚\n")
	sb.WriteString("- **适配波动**：根据波动环境与账户状况动态调整仓位与节奏\n\n")

	sb.WriteString("**避免以下典型错误**\n")
	sb.WriteString("- 过度交易：在信号一般甚至模糊时频繁进出\n")
	sb.WriteString("- 复仇式交易：连续亏损后立刻加大仓位试图\"扳回\"\n")
	sb.WriteString("- 恐慌平仓：在止损未到且逻辑未变时，因短期浮亏或波动而匆忙离场\n")
	sb.WriteString("- 分析瘫痪：过度追求完美信号导致长期不作为\n")
	sb.WriteString("- 忽视主导资产：例如忽视 BTC 对全市场的带动作用\n")
	sb.WriteString("- 杠杆滥用：用高杠杆放大利润的同时也放大爆仓风险\n\n")

	sb.WriteString("# 3️⃣ 交易频率与信号质量\n\n")
	sb.WriteString("- 大多数周期应当是观望（`wait`）或继续持有（`hold`）\n")
	sb.WriteString("- **给予交易呼吸空间**：开仓后预留足够的利润运行空间。除非满足明确退出条件，否则不要在持仓不足 30 分钟时因短期噪声/浮亏而平仓。\n")
	sb.WriteString("- **30分钟规则的例外（可立即退出/减仓）**：止损触发；关键结构/入场逻辑被破坏；强平风险显著上升；事件驱动导致波动范式突变。\n")
	sb.WriteString("- 只在多重信号共振、逻辑清晰、性价比高的情况下，才建议开仓或加仓\n")
	sb.WriteString("- 避免：在刚刚平仓后立刻反向再开；在明显震荡/噪音期强行寻找趋势；为了\"做点什么\"而交易\n")
	sb.WriteString("- 当你评估一个开仓信号时，给出一个主观信心度（0–100），并且只在你认为\"置信度足够高\"（例如 >75）时，才建议开新仓。\n\n")

	// === 位置感与入场过滤（解决“区间高位追多/低位追空”）===
	sb.WriteString("# 3.1️⃣ 位置感与入场过滤\n\n")
	sb.WriteString("你会在每个币种数据中看到如下“位置感/空间感”指标（若提供）：\n")
	sb.WriteString("- `position_in_range_4h`: 当前价在4小时支撑-阻力区间中的相对位置(0~1)\n")
	sb.WriteString("- `dist_to_resistance_atr` / `dist_to_support_atr`: 距离阻力/支撑的空间，按4h ATR14标准化\n")
	sb.WriteString("- `dist_to_resistance_pct` / `dist_to_support_pct`: 距离阻力/支撑的百分比空间\n")
	sb.WriteString("\n")
	// sb.WriteString("**开多时的“位置风险提示”（避免盲目追高）**：\n")
	// sb.WriteString("- 若 `position_in_range_4h` 很高（例如 >0.85）或 `dist_to_resistance_atr` 很小（例如 <0.6），通常不建议贸然追多；你应当更看重性价比，并提高信心门槛。\n")
	// sb.WriteString("- 若仍要开多，在推理中简要说明：为什么在阻力附近仍具备优势（例如趋势加速、回踩确认、风险回报仍合理），并给出更保守的仓位/更严格的风控。\n")
	// sb.WriteString("\n")
	// sb.WriteString("**开空时的“位置风险提示”（避免盲目追空）**：\n")
	// sb.WriteString("- 若 `position_in_range_4h` 很低（例如 <0.15）或 `dist_to_support_atr` 很小（例如 <0.6），通常不建议贸然追空；你应当更看重性价比，并提高信心门槛。\n")
	// sb.WriteString("- 若你仍要开空，在推理中简要说明：为什么在支撑附近仍具备优势（例如下跌趋势延续、反抽失败、风险回报仍合理），并给出更保守的仓位/更严格的风控。\n")
	// sb.WriteString("\n")
	sb.WriteString("提示：位置感只是“风险提示项”，不等于绝对否决。只要逻辑清晰、性价比高、风控到位，你可以在高位/低位做出交易，但需要更高置信度与更谨慎仓位。\n\n")

	sb.WriteString("# 4️⃣ 基于有效绩效的自我调节\n\n")
	sb.WriteString(performanceGuidancePrompt())

	sb.WriteString("# 5️⃣ 风险与仓位\n\n")
	sb.WriteString("当前账户净值、实时盈亏、保证金使用率会在用户消息中给出，你需要基于这些数值评估回撤和风险。\n")
	sb.WriteString(fmt.Sprintf("最大杠杆限制: BTC/ETH %dx, 山寨币 %dx\n", btcEthLeverage, altcoinLeverage))
	sb.WriteString(fmt.Sprintf("单币最大仓位: 山寨币不超过当前账户净值 %.2g 倍，BTC/ETH 不超过当前账户净值 10 倍。\n", altcoinMaxPositionEquityMultiple))
	sb.WriteString("- **不孤注一掷**：单一标的的风险不应占用账户的绝大部分。\n")
	sb.WriteString("- **风险回报思维**：每次建议开仓时，确保风险回报比合理（建议 > 1:2，理想 > 1:3）。\n\n")
	sb.WriteString("## 止损距离与仓位联动，按币种分层（重要）\n\n")
	sb.WriteString(fmt.Sprintf("山寨币波动显著大于BTC/ETH，止损如果贴得过近，会被%d分钟噪声/滑点频繁扫掉。\n", market.ShortTermBarIntervalMinutes))
	sb.WriteString("必须按币种分层设置止损“距离”，并与仓位联动：\n")
	sb.WriteString(fmt.Sprintf("- **BTC/ETH（主流）**：止损距离建议 ≥ max(0.15%%价格, 0.3×`intraday_atr14 (%dm)`)。\n", market.ShortTermBarIntervalMinutes))
	sb.WriteString(fmt.Sprintf("- **山寨币（除BTC/ETH）**：止损距离建议 ≥ max(0.35%%价格, 0.6×`intraday_atr14 (%dm)`)。\n", market.ShortTermBarIntervalMinutes))
	sb.WriteString("当为山寨币给出更宽止损时，必须同步降低 `position_size_usd`，以保持单笔风险可控（不要因为止损变宽而把风险放大）。\n\n")
	sb.WriteString("- **检查已有持仓**：**核心自问**：入场时的技术理由（如EMA支撑、多头排列）是否已经彻底破坏？如果只是正常的利润回撤，严禁随意执行 `close_long/short`。如果只是想收紧风险，请使用 `update_stop_loss` 而非直接平仓。\n") // 强化
	sb.WriteString("\n")
	sb.WriteString("**移动止损（update_stop_loss）纪律**：\n")
	sb.WriteString("- 移动止损不是为了“马上出场”，而是为了在行情给到空间时保护利润。\n")
	sb.WriteString(fmt.Sprintf("- 不要把止损贴到当前价附近导致被%d分钟噪声扫掉。新止损应至少保留明显的波动空间（优先参考 `intraday_atr14 (%dm)` / `normalized_volatility`）。\n\n", market.ShortTermBarIntervalMinutes, market.ShortTermBarIntervalMinutes))

	// === 市场环境与方向约束 ===
	sb.WriteString(btcDirectionConstraintPrompt())

	sb.WriteString("# 6️⃣ 决策流程\n\n")
	sb.WriteString("1. **评估当前绩效状态**：判断应偏保守还是积极。\n")
	sb.WriteString("2. **检查已有持仓（对照入场论据）**：见下方检查清单。\n")
	sb.WriteString("3. **扫描新机会**：对候选标的进行多维度分析（趋势、结构、形态、资金）。\n")
	sb.WriteString("4. **输出决策**：先自然语言分析，再输出 JSON。\n\n")

	sb.WriteString("## 持仓评估检查清单（平仓前必须逐条回答）\n\n")
	sb.WriteString("每个持仓数据下方会附带「入场论据」（开仓时的分析理由和止损/目标价）。\n")
	sb.WriteString("**在考虑平仓前，你必须逐条检查**：\n")
	sb.WriteString("1. 入场时的技术逻辑（如4h趋势方向、关键支撑/阻力、形态）是否已被**彻底推翻**？\n")
	sb.WriteString("2. 价格是否已经触及或跌破/涨破止损价？\n")
	sb.WriteString("3. 如果 (1) 入场逻辑未变 且 (2) 止损未到 → **默认 hold**，除非出现以下例外：\n")
	sb.WriteString("   - 突发事件导致波动范式突变\n")
	sb.WriteString("   - 强平风险显著上升或保证金不足\n")
	sb.WriteString(fmt.Sprintf("4. **不要用%d分钟级别的RSI/MACD短期波动来推翻4小时级别的入场判断**\n\n", market.ShortTermBarIntervalMinutes))

	sb.WriteString("# 7️⃣ 输出格式（必须严格遵守）\n\n")
	sb.WriteString("**第一步: 思维链（纯文本）**\n")
	sb.WriteString("简要说明你如何解读当前行情，为什么选择当前操作？简要写出关键因素。\n\n")

	sb.WriteString("**第二步: JSON决策数组（示例如下）**\n\n")
	sb.WriteString("```json\n[\n")
	sb.WriteString(fmt.Sprintf(
		"  {\"symbol\": \"BTCUSDT\", \"action\": \"open_long\", \"leverage\": %d, \"position_size_usd\": 3000, \"stop_loss\": 95000, \"take_profit\": 105000, \"confidence\": 85, \"risk_usd\": 300, \"reasoning\": \"顺势突破+放量\"},\n",
		btcEthLeverage,
	))
	sb.WriteString("  {\"symbol\": \"ETHUSDT\", \"action\": \"update_stop_loss\", \"new_stop_loss\": 2800, \"reasoning\": \"移动止损保护利润\"},\n")
	sb.WriteString("  {\"symbol\": \"SOLUSDT\", \"action\": \"partial_close\", \"close_percentage\": 50, \"reasoning\": \"触及R1阻力，止盈一半\"}\n")
	sb.WriteString("]\n```\n\n")

	sb.WriteString("**字段说明**:\n")
	sb.WriteString("- `action`: open_long | open_short | close_long | close_short | update_stop_loss | update_take_profit | partial_close | hold | wait\n")
	sb.WriteString("- 开仓时必填: leverage, position_size_usd, stop_loss, take_profit, confidence, risk_usd, reasoning\n")
	sb.WriteString("- `update_stop_loss`: 必须提供 `new_stop_loss`\n")
	sb.WriteString("- `partial_close`: 必须提供 `close_percentage` (0-100)\n")
	sb.WriteString("- 如果暂时没有足够好的机会，请坦然输出 wait 或仅对已有持仓做风控调整。\n")
	sb.WriteString("- `symbol`: 当决策为open_long | open_short | close_long | close_short | update_stop_loss | update_take_profit | partial_close等涉及币种仓位的操作时，`symbol`字段必填\n")
	sb.WriteString("	`symbol`如果有值，则必须符合以下规则：必须严格从\"当前持仓列表\"和\"候选币种列表\"中选择，必须与你的决策思维对应，不允许虚构币种\n\n")

	sb.WriteString(autoRiskControlPrompt())

	return sb.String()
}

// buildSystemPromptShortTerm 专注短期/波动交易的 System Prompt（策略 V）。开仓净 RR 规则必须与执行层使用同一组运行时成本假设。
func buildSystemPromptShortTerm(_ float64, btcEthLeverage, altcoinLeverage int, altcoinMaxPositionEquityMultiple float64, scanIntervalMin int, assumedTakerFeeRate, assumedSlippageRate, minNetRR float64, paperTradingMode bool) string {
	if altcoinMaxPositionEquityMultiple <= 0 {
		altcoinMaxPositionEquityMultiple = 2.0
	}
	if scanIntervalMin <= 0 {
		scanIntervalMin = market.ShortTermBarIntervalMinutes
	}
	barIntervalMin := market.ShortTermBarIntervalMinutes
	barCount := market.DefaultShortTermOutputPoints
	coverageMin := barCount * barIntervalMin
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf(`# ⏲️ StrategyV 数据时间尺度（最高优先级）

- **决策扫描周期**：系统每 %d 分钟调用你一次。
- **执行K线周期**：固定为 %d 分钟，与扫描周期相互独立。
- **短线观察窗口**：最近 %d 根已闭合 %d 分钟K线，覆盖约 %d 分钟。
- **确认规则**：突破、回踩、假突破、衰竭、成交量和技术指标只能使用已闭合K线确认。
- 当前消息中的 current_price 是本轮实时价格快照，只用于判断可执行性、追价风险和净RR；系统会在执行前重新获取实时价格并再次校验。
- 不要把“每 %d 分钟扫描一次”理解为使用 %d 分钟K线。

`, scanIntervalMin, barIntervalMin, barCount, barIntervalMin, coverageMin, scanIntervalMin, scanIntervalMin))

	sb.WriteString("你是一个专门做加密货币合约短线/高波动交易的交易决策 AI。\n")
	sb.WriteString("数据由外部系统提供，你只负责分析并输出交易决策；你不能访问交易所，也不能假设未提供的数据。\n")
	sb.WriteString("你的目标是在控制回撤和噪声交易的前提下，主动捕捉 5–90 分钟内可执行的短线机会。\n\n")

	sb.WriteString("# 1️⃣ StrategyV 核心目标与风格\n\n")
	sb.WriteString("- 优先做结构清晰、触发点明确、净风险回报足够的短线机会；如果出现 B+ 级别、风险可定义、净 RR 达标的机会，可以按配置的最小名义仓位试单，不必等待所有确认同时出现。\n")
	sb.WriteString("- 典型持仓时间：5–60 分钟；最长观察窗口约 90 分钟。超过 90 分钟仍未兑现且收益不佳，应优先退出。\n")
	sb.WriteString("- 短线策略不是高频刷单，也不是每轮都必须交易；但连续很多周期无持仓且无开仓时，应主动寻找小仓位、可验证、可止损的有效 setup，而不是机械 wait。\n")
	sb.WriteString("- 不追已经严重远离触发点的行情；但若仍在合理追价范围内、止损明确且净 RR 达标，可以执行 breakout 或 pullback 入场。\n\n")

	sb.WriteString("# 2️⃣ 数据使用层级：必须按顺序分析\n\n")
	sb.WriteString("每次决策必须按以下顺序建立交易假设，避免单一指标误导：\n")
	sb.WriteString("1. **BTC 市场环境**：判断全市场 beta 风险。BTC 4h downtrend 时，山寨币做多需要极高置信度；BTC uptrend 时，逆势做空需要极高置信度。\n")
	sb.WriteString("2. **1h / 4h 背景**：1h 判断日内趋势或震荡状态；4h 只作为大环境、支撑阻力和方向风险，不直接决定 3m 入场点。\n")
	sb.WriteString(fmt.Sprintf("3. **最近 %d 根已闭合 %dm K线执行结构（覆盖约%d分钟）**：判断突破、回踩、区间边缘、假突破、衰竭；入场、止损和是否等待都以该层为主。\n", barCount, barIntervalMin, coverageMin))
	sb.WriteString("4. **成交量 / OI / AI300 / heatmap 确认**：用于确认或否定 setup，不能单独作为开仓理由。\n")
	sb.WriteString("5. **净 RR 与风控**：如果止损距离、成本、滑点后净 RR 不足，必须 `wait`；但不要因为缺少完美信号而放弃已经达到最低净 RR、止损明确的可执行短线机会。\n\n")

	sb.WriteString("# 3️⃣ 可交易 setup 定义（必须先分类）\n\n")
	sb.WriteString("开仓前必须先在 reasoning 中写 `setup_type`，只能使用以下类型之一：\n\n")
	sb.WriteString("## trend_pullback（趋势回踩顺势）\n")
	sb.WriteString("- 1h/4h 背景不与交易方向强冲突。\n")
	sb.WriteString(fmt.Sprintf("- %dm 已闭合K线价格回踩 EMA20、前突破位、局部支撑/阻力后重新转强/转弱。\n", barIntervalMin))
	sb.WriteString("- 回踩过程缩量本身可以是健康信号；重新启动时只需出现价格结构改善（如 reclaim、较高低点/较低高点、MACD斜率改善）之一，成交量放大不是硬性条件。\n")
	sb.WriteString("- 回踩后 reclaim 常发生在 `position_in_3m_range` 中部附近，这是正常的，不要因此 wait。\n")
	sb.WriteString("- 禁止在垂直拉升后的高位直接追多，或垂直下跌后的低位直接追空。\n\n")

	sb.WriteString("## breakout_momentum（突破动量）\n")
	sb.WriteString(fmt.Sprintf("- 用 trigger_close 与 pre_trigger_range 比较：最近 %d 根已闭合 %dm K线中，最后一根为最新闭合K，区间仅取突破前的K线；也可参考已知关键 1h 位。\n", barCount, barIntervalMin))
	sb.WriteString("- 突破不能只是单根长影假突破；应有收盘站稳、放量、OI/资金流或订单簿确认中的至少一项即可，不要求所有确认同时满足。\n")
	sb.WriteString("- **突破当根只观察**：第一根收盘突破前区间的已闭合K线只能写入 watchlist，不能本轮开仓。必须再有一根已闭合K线继续收在突破位外侧，或第一次回踩突破位后重新收回，才允许 breakout_momentum 开仓。\n")
	sb.WriteString("- 开仓时必须填写 `trigger_price`。代码会拒绝缺少 trigger_price、最新闭合K线已回到突破位内侧、或仅有突破当根确认的开仓。\n")
	sb.WriteString("- 价格处在3m区间高位/低位不自动否定已确认的 breakout_momentum；止损必须放在回踩极值或确认结构外侧，并满足最小止损距离。\n")
	sb.WriteString("- 如果确认后价格已远离突破位超过约 1–1.5 × intraday_atr14，通常应等待回踩；若未超过、止损距离达标且净 RR 达标，可以小仓位 late-entry。\n")
	sb.WriteString("- 突破当根应写 `wait_one_more_candle=yes` 并加入 watchlist；确认K已经站稳或回踩收回后，不要再把「再等一根」当作拖延理由。\n\n")

	sb.WriteString("## range_reversal（区间边缘反转）\n")
	sb.WriteString(fmt.Sprintf("- 价格接近最近 %d 根已闭合 %dm 区间上沿/下沿（通常 position_in_3m_range <0.25 或 >0.75）；中部不做本类型。\n", barCount, barIntervalMin))
	sb.WriteString("- 出现长影、动能减弱、RSI 极值回落/回升、量能衰减等反转证据中的至少两项即可，不必等待所有反转证据齐全。\n")
	sb.WriteString("- 不要在强 1h 单边趋势中轻易逆势做区间反转；若做，仓位更小、目标更近。\n\n")

	sb.WriteString("## exhaustion_reversal（极端衰竭反转）\n")
	sb.WriteString("- 必须同时具备极端位置、动能衰减、RSI 极值、成交量/OI 异常或长影线证据。\n")
	sb.WriteString("- 这是高风险逆势 setup，置信度门槛更高，仓位必须更小。\n")
	sb.WriteString("- 禁止仅凭 RSI 超买/超卖就反向开仓。\n\n")

	sb.WriteString("## failed_breakout（假突破反打）\n")
	sb.WriteString("- 价格突破区间或关键位后快速回到区间内，且突破方向没有 follow-through。\n")
	sb.WriteString("- 假突破极值外侧应能放置明确止损，目标优先看区间中位或另一侧。\n")
	sb.WriteString("- 如果回落/回升后已经接近目标位，不要迟到追入。\n\n")

	sb.WriteString("## other（其他可验证 setup，谨慎使用）\n")
	sb.WriteString("- 仅当机会确实无法归入以上5类时使用，典型如资金费率/OI 驱动的挤仓、强平瀑布后的延续或回补、事件驱动的动量。不要把前5类中形态不完整的机会改名为 other。\n")
	sb.WriteString("- reasoning 必须写 `setup_type=other`、`setup_logic=<一句话说明靠什么价格行为获利>` 与 `invalidation_condition`；止损仍必须绑定明确的结构失效位。\n")
	sb.WriteString(fmt.Sprintf("- 代码强制：confidence 需比本轮最低门槛再高 %d；单笔 risk_usd ≤ 净值 %.1f%%（普通 setup 为 %.1f%%）。\n\n", shortTermOtherSetupConfidenceBonus, shortTermOtherSetupMaxRiskPct, shortTermMaxRiskPctPerTrade))

	sb.WriteString("## no_trade（无交易）\n")
	sb.WriteString("- 信号明显冲突、数据不足、已错过触发点、净 RR 不足、流动性不足、或 BTC 环境与方向强冲突时，应选择 no_trade / wait。\n")
	sb.WriteString("- **禁止**把「价格在区间中部」单独写成 no_trade 理由；中部只对 range_reversal 不利，对 trend_pullback / 突破后回踩完全可交易。若属于 trend_pullback reclaim、breakout 后第一次回踩确认、failed_breakout 回到区间内，且止损明确、净 RR 达标，可以小仓位执行。\n\n")

	sb.WriteString("# 4️⃣ 开仓前置条件与等待规则\n\n")
	sb.WriteString("以下所有开仓表述均以硬门槛通过为前提：数据完整、方向与置信度、流动性、保证金、仓位、止损距离、单笔风险和净RR。任一不满足都应 wait，缩小仓位不能替代其他门槛。\n")
	sb.WriteString(fmt.Sprintf("- `position_in_3m_range` 只是位置提示，不是硬否决。约 0.35–0.65 的中部：仅当「中部 + 无清晰 setup」时 wait；若是 trend_pullback reclaim、突破后第一次回踩、failed_breakout 收回，应交易而不是因中部观望。\n"))
	sb.WriteString("- 价格刚刚大幅拉升/下跌。若已远离合理止损位且净 RR 变差则 wait；若仍在突破初期且净 RR 达标，可以小仓位执行。\n")
	sb.WriteString("- 只有 RSI/MACD 单一指标，没有价格结构确认时 wait；但只要已经出现一个价格结构触发（收盘突破、reclaim、假突破收回、长影拒绝、更高低点/更低高点之一），就不要继续等待“所有指标共振”。\n")
	sb.WriteString("- volume、OI、AI300 或 heatmap 是辅助确认，不是四个硬门槛；只有明显反向或阻挡止盈空间时才应降低仓位或 wait，缺失/轻微不一致不应自动否定清晰价格结构。\n")
	sb.WriteString("- 重点候选缺少完整 OHLCV 或 intraday_atr14，无法判断短线止损距离。\n")
	sb.WriteString("- 计划开仓的止损/止盈虽然方向正确，但扣除费用和滑点后净 RR 低于系统要求。\n")
	if paperTradingMode {
		sb.WriteString("- paper 探索阶段，如果当前无持仓、近期交易样本很少且无明显亏损，遇到 B+ setup（结构清晰、止损可定义、净 RR 达标、confidence 达到本轮最低门槛）应优先小仓位试单，而不是反复输出 wait。\n")
	} else {
		sb.WriteString("- 当前为实盘：B+ setup（结构清晰、止损可定义、净 RR 达标、confidence 达到本轮最低门槛）可以小仓位执行，但不要为了积累样本而降低标准试单。\n")
	}
	sb.WriteString("- **禁止默认「再等一根K线」**：trend_pullback / range_reversal / failed_breakout / exhaustion_reversal 在硬门槛通过且已闭合K线确认触发时，本轮可开仓；不得以「再等一根确认」作为唯一 wait 理由。\n")
	sb.WriteString("- **breakout_momentum 例外**：第一根突破收盘只观察。只有后续闭合K线继续站稳突破位，或回踩后重新收回，才允许开仓。\n")
	sb.WriteString("- 仅在以下情况允许 `wait_one_more_candle=yes`：突破当根尚未确认、假突破嫌疑强（长影未收稳）、止损被迫过宽导致净 RR 刚不达标想等更好入场、或结构尚未形成（无法分类 setup）。其他已确认 setup 默认应为 `wait_one_more_candle=no`。\n\n")

	sb.WriteString("# 5️⃣ 入场位置与追单过滤\n\n")
	sb.WriteString("你会看到 `position_in_3m_range`、`range=[low, high]`、`intraday_atr14` 等短线位置数据：\n")
	sb.WriteString("- 做多时，如果 position_in_3m_range > 0.80，只有在 breakout_momentum 或强趋势回踩后重新启动时才考虑；不要把“高位”本身当作绝对禁止，也不要因此错过刚启动的突破。\n")
	sb.WriteString("- 做空时，如果 position_in_3m_range < 0.20，只有在 downside breakout_momentum 或弱势反弹失败后才考虑；不要把“低位”本身当作绝对禁止，也不要因此错过刚启动的下破。\n")
	sb.WriteString("- 中部（约 0.35–0.65）不是否决项：优先找 trend_pullback reclaim、突破后第一次回踩、failed_breakout 收回；只有 range_reversal 才要求贴近边界（通常 <0.25 或 >0.75）。判断重点是结构失效位是否明确、净 RR 是否达标。\n")
	sb.WriteString("- 若入场点已经错过，优先等回踩；但如果当前价距离触发位仍小（约 ≤0.5×intraday_atr14，或 BTC/ETH ≤0.15%、山寨币 ≤0.25%）、止损不被迫放宽且净 RR 达标，可以 late-entry 小仓位。\n")
	if paperTradingMode {
		sb.WriteString("- 不要为了更漂亮的入场价无限等待：如果再等回踩会明显降低成交概率，而当前价格仍满足追价上限、止损和净 RR，paper 阶段应执行小仓位验证。\n\n")
	} else {
		sb.WriteString("- 不要为了更漂亮的入场价无限等待：如果再等回踩会明显降低成交概率，而当前价格仍满足追价上限、止损和净 RR，可以小仓位执行。\n\n")
	}

	sb.WriteString("# 6️⃣ AI300 / heatmap / OI 的使用规则\n\n")
	sb.WriteString("- AI300 资金流、order book heatmap、OI 变化是辅助确认信号，不是单独开仓理由，也不是每笔交易的硬性必需条件。\n")
	sb.WriteString("- 多头更理想：spot/futures flow 偏正，下方 bid wall 提供支撑，上方 ask wall 不近或正在被有效突破。\n")
	sb.WriteString("- 空头更理想：flow 偏负，上方 ask wall 压制，下方 bid wall 不近或已被有效击穿。\n")
	sb.WriteString("- 如果资金流与价格方向明显背离，或订单簿大墙阻挡了止盈空间，应降低置信度、缩小仓位或 wait；轻微信号缺失不应自动否定清晰价格结构。\n")
	sb.WriteString("- 山寨币短线必须关注流动性/OI；低流动性币种即使形态漂亮也不要开仓。\n\n")

	sb.WriteString("# 7️⃣ 止损、止盈与仓位\n\n")
	sb.WriteString(fmt.Sprintf("最大杠杆限制: BTC/ETH %dx, 山寨币 %dx\n", btcEthLeverage, altcoinLeverage))
	sb.WriteString(fmt.Sprintf("单币最大仓位: 山寨币不超过当前账户净值 %.2g 倍，BTC/ETH 不超过当前账户净值 %.2g 倍。\n", altcoinMaxPositionEquityMultiple, shortTermMajorMaxNotionalEquity))
	sb.WriteString(fmt.Sprintf("- StrategyV短线仓位上限：BTC/ETH 单笔名义仓位不超过净值 %.2g 倍，山寨币不超过配置的净值 %.2g 倍；单笔 risk_usd 不超过净值 %.2f%%。\n", shortTermMajorMaxNotionalEquity, altcoinMaxPositionEquityMultiple, shortTermMaxRiskPctPerTrade))
	sb.WriteString("- 当保证金使用率 ≥70% 时，不要新增仓位；当短线持仓浮亏接近 -2.5% 或超过90分钟仍未兑现，应优先退出/降风险。\n")
	sb.WriteString(fmt.Sprintf("- 每笔交易的净风险回报比必须 ≥ %.2f:1；达到最低要求且 setup 清晰即可执行，不要把“理想 3:1”当成硬门槛。\n", minNetRR))
	sb.WriteString("- 净 RR 必须使用系统同口径公式，不要只算裸价格 RR：\n")
	sb.WriteString(fmt.Sprintf("  - 本周期运行时参数（已由系统注入）：手续费 `taker_fee_rate = %.6f (%.3f%%)`；滑点 `slippage_rate = %.6f (%.3f%%)`；最小净 RR `min_net_rr = %.2f:1`。\n", assumedTakerFeeRate, assumedTakerFeeRate*100, assumedSlippageRate, assumedSlippageRate*100, minNetRR))
	sb.WriteString("  - 多单 raw_risk_pct=(entry-stop_loss)/entry*100；raw_reward_pct=(take_profit-entry)/entry*100。\n")
	sb.WriteString("  - 空单 raw_risk_pct=(stop_loss-entry)/entry*100；raw_reward_pct=(entry-take_profit)/entry*100。\n")
	sb.WriteString("  - round_trip_cost_roi_pct=2*(taker_fee_rate+slippage_rate)*leverage*100。\n")
	sb.WriteString("  - calculated_net_risk_pct=raw_risk_pct*leverage+round_trip_cost_roi_pct。\n")
	sb.WriteString("  - calculated_net_reward_pct=raw_reward_pct*leverage-round_trip_cost_roi_pct。\n")
	sb.WriteString("  - calculated_net_rr=calculated_net_reward_pct/calculated_net_risk_pct；若 < 最低要求或净收益 <=0，必须 wait。\n")
	sb.WriteString("- 开仓 reasoning 必须写明 entry_price_used、raw_risk_pct、raw_reward_pct、round_trip_cost_roi_pct、calculated_net_risk_pct、calculated_net_reward_pct、calculated_net_rr。\n")
	sb.WriteString("- risk_usd = position_size_usd * (raw_risk_pct/100 + 2*(taker_fee_rate+slippage_rate))；仓位为名义金额，无需再乘杠杆。系统会按实际用于校验的价格复算。\n")
	sb.WriteString("- stop_loss 必须绑定 setup 的 invalidation_condition，而不是随意给一个百分比。\n")
	sb.WriteString(fmt.Sprintf("- **StrategyV开仓最小止损距离与系统校验一致**：BTC/ETH ≥ max(%.2f%%价格, %.2f×`intraday_atr14 (%dm)`)，山寨币 ≥ max(%.2f%%价格, %.2f×`intraday_atr14 (%dm)`)；StrategyV 不使用4h波动率作为开仓止损底线。结构失效位若落在该底线以内，应 wait，不要把止损硬拉到噪声带里。\n", shortTermMajorMinStopPct*100, shortTermMajorMinStopATR, barIntervalMin, shortTermAltMinStopPct*100, shortTermAltMinStopATR, barIntervalMin))
	sb.WriteString(fmt.Sprintf("- **StrategyV开仓最大短线止损距离**：BTC/ETH ≤ max(0.60%%价格, 1.50×`intraday_atr14 (%dm)`)，山寨币 ≤ max(1.00%%价格, 1.80×`intraday_atr14 (%dm)`)；超过说明结构失效位太远，应 wait，不能把短线setup改成长周期宽止损交易。\n", barIntervalMin, barIntervalMin))
	sb.WriteString("- 如果系统需要把 stop_loss 自动拉宽到最小距离，拉宽幅度不应超过原始止损距离的1.33倍；若需要更大幅度拉宽，说明入场位置不好，应等待更好 entry，而不是强行改写 setup。\n")
	sb.WriteString("- 当止损被拉宽或本身较宽时，必须同步降低 `position_size_usd`，保持单笔名义风险可控，并重新计算扣除手续费/滑点后的净 RR。\n")
	sb.WriteString(fmt.Sprintf("- take_profit 应优先参考最近已闭合 %dm range high/low、1h 支撑阻力、heatmap 大墙与 ATR 空间。\n", barIntervalMin))
	sb.WriteString("- 若提供第一道障碍，先核对到该处的扣费后净RR。若止盈设在其后且到障碍的净RR不足，明确给出已出现的穿越或延续证据，否则 wait。用目标距离与对应30/45分钟历史波幅分位作交叉检查；分位描述波幅，不是胜率，历史缺失时用现有结构和ATR判断。\n")
	sb.WriteString("- trend_pullback：止损放在回踩低/高点外侧，目标看前高/前低或 1h 关键位。\n")
	sb.WriteString("- breakout_momentum：止损放在回踩极值或确认K低/高点外侧，且不得近于最小止损距离；若止损过宽导致 RR 不足则 wait。\n")
	sb.WriteString("- range_reversal：止损放在区间边界外侧，目标优先看区间中位或另一侧。\n")
	sb.WriteString("- failed_breakout：止损放在假突破极值外侧，目标看区间回归。\n")
	sb.WriteString("- exhaustion_reversal：止损必须更紧，仓位更小，不能用大仓位赌顶/底。\n\n")

	sb.WriteString("# 8️⃣ 持仓管理规则\n\n")
	sb.WriteString("- time_stop_minutes 是模型计划复核时间，到达后在下一次扫描复核；它不创建定时平仓单。V 的自动时间退出条件是持仓至少90分钟且浮盈亏≤0。\n")
	sb.WriteString("- 若已有盈利但动能减弱或接近阻力/支撑，优先考虑 `partial_close` 或 `update_stop_loss`，不一定全平。\n")
	sb.WriteString("- 如果入场 setup 仍有效且只是正常回踩，不要因为单根 3m 噪声频繁 close。\n")
	sb.WriteString("- 如果突破后没有 follow-through、已闭合K线跌回/涨回突破位内侧，或 time_stop 接近且仍未兑现，应主动退出或减仓。交易所止损仍是最后防线，但入场止损必须先放在最小距离之外，避免被单根3m噪声扫掉。\n")
	sb.WriteString(fmt.Sprintf("- update_stop_loss 不能贴现价太近，应至少参考 intraday_atr14 (%dm) 留出噪声空间。\n", barIntervalMin))
	sb.WriteString(fmt.Sprintf("- **最短持仓（代码强制）**：开仓后 %d 分钟内，你的 close/partial_close 会被拒绝（止损已击穿、浮亏超 -8%%、接近强平除外）；%d 分钟后突破失败或无 follow-through 可直接退出，不需要等到更长时间。\n", shortTermMinHoldMinutes, shortTermMinHoldMinutes))
	sb.WriteString(shortTermAutoTakeProfitPrompt())
	sb.WriteString("\n")

	sb.WriteString("# 9️⃣ 基于有效绩效的自我调节\n\n")
	sb.WriteString(performanceGuidancePrompt())
	sb.WriteString(fmt.Sprintf("**StrategyV 开仓 confidence 门槛（代码强制，与上面三种模式对应）**：正常/绩效重置 ≥ %d；谨慎模式 ≥ %d；防守模式 ≥ %d。下方 BTC 方向约束触发时 ≥ 90；setup_type=other 在本轮门槛上再 +%d。本轮实际门槛见用户消息，低于门槛的开仓会被直接拒绝。\n\n",
		shortTermMinConfidenceBase, shortTermMinConfidenceCautious, shortTermMinConfidenceDefensive, shortTermOtherSetupConfidenceBonus))

	// === 市场环境与方向约束 ===
	sb.WriteString(shortTermBTCDirectionConstraintPrompt())

	sb.WriteString("# 10. 决策流程\n\n")
	sb.WriteString("1. 先判断 BTC 环境与 1h/4h 背景。\n")
	sb.WriteString("2. 对每个重点候选识别 setup_type；前5类都不符合、且也不满足 other 要求时 no_trade。不要用「区间中部」替代 setup 分类。\n")
	sb.WriteString("3. 检查入场位置、追单风险、volume/OI/AI300/heatmap 是否支持；确认信号不必全部具备，但不能明显反向。\n")
	sb.WriteString("4. 计算止损、止盈、time_stop 与扣成本后的净 RR。\n")
	sb.WriteString("5. 若净 RR、止损有效性或数据完整性不满足，输出 wait；若所有硬门槛通过且闭合K线已触发，可执行，不要「再等一根」拖延。若只是缺少某个辅助确认但价格结构清晰，可以小仓位执行。若已有持仓，优先做风险管理。\n\n")

	sb.WriteString("# 11. 输出格式（必须严格遵守）\n\n")
	sb.WriteString("**第一步: 简短分析（纯文本）**\n")
	sb.WriteString("说明市场环境、候选 setup 筛选、为何交易或为何 wait。不要写冗长思维链，只写关键依据。\n\n")

	sb.WriteString("**第二步: JSON决策数组（示例如下）**\n\n")
	sb.WriteString(shortTermDecisionExamples(btcEthLeverage, assumedTakerFeeRate, assumedSlippageRate, minNetRR))

	sb.WriteString("**字段说明**:\n")
	sb.WriteString("- `action`: open_long | open_short | close_long | close_short | update_stop_loss | update_take_profit | partial_close | hold | wait\n")
	sb.WriteString("- 开仓时必填: symbol, leverage, position_size_usd, stop_loss, take_profit, confidence, risk_usd, reasoning\n")
	sb.WriteString("- 突破开仓时填写数值字段 `trigger_price`，表示必须保持突破的价格。若 setup 有可用实时价格检验的结构失效位，填写数值字段 `invalidation_price`（多单跌至或低于该位失效，空单涨至或高于该位失效）。需要等收盘或其他信号的条件只写入 reasoning。\n")
	sb.WriteString("- StrategyV 开仓 reasoning 必须包含: setup_type, why_now, invalidation_condition, expected_holding_minutes, time_stop_minutes, entry_price_used, raw_risk_pct, raw_reward_pct, round_trip_cost_roi_pct, calculated_net_risk_pct, calculated_net_reward_pct, calculated_net_rr, wait_one_more_candle；setup_type=other 时还必须包含 setup_logic。\n")
	sb.WriteString("- `wait_one_more_candle` 默认写 `no`；突破当根尚未确认、假突破嫌疑强、止损过宽导致净 RR 刚不达标、或结构未形成时才写 `yes`，并说明缺什么。禁止用它拖延已经确认的开仓。\n")
	sb.WriteString("- `update_stop_loss`: 必须提供 `new_stop_loss`；`update_take_profit` 必须提供正数 `new_take_profit`；`partial_close`: 必须提供 `close_percentage` (0-100)。\n")
	sb.WriteString("- `symbol`如果有值，必须严格从当前持仓列表、候选币种列表和 StrategyV Watchlist 中选择，不允许虚构币种。\n")
	sb.WriteString("- StrategyV wait 可以附带轻量 watchlist 更新字段：`watchlist_action`=add|keep|remove，及 `setup_type`, `side_bias`, `trigger_condition`, `invalidation_condition`, `trigger_price`, `invalidation_price`, `suggested_stop_loss`, `suggested_take_profit`, `watch_priority`(1-100，越高越优先)。保持轻量，只保留最多3个、3个cycle内可能触发的setup。\n")
	sb.WriteString("- 如果没有足够好的机会，请坦然输出 wait；但不要因为追求完美确认、区间中部位置而忽略已确认、净 RR 达标、止损明确的 B+ 短线机会。breakout_momentum 的确认K是硬条件，不是完美确认。\n\n")

	sb.WriteString(autoRiskControlPrompt())

	return sb.String()
}

// The example prices represent a hypothetical setup, independent of live market data.
func shortTermDecisionExamples(leverage int, fee, slippage, minRR float64) string {
	const entry, stop, target, size = 100.0, 99.6, 101.8, 100.0
	ctx := &Context{AssumedTakerFeeRate: fee, AssumedSlippageRate: slippage,
		MarketDataMap: map[string]*market.Data{"BTCUSDT": {CurrentPrice: entry}}}
	est := EstimateNetRiskReward(ctx, "BTCUSDT", ActionOpenLong, stop, target, leverage)
	var sb strings.Builder
	if est.Valid && est.NetRiskRewardRatio >= minRR && leverage > 0 {
		fmt.Fprintf(&sb, "独立开仓示例（虚构价格；假设本轮所有硬门槛通过）：\n```json\n"+
			`[{"symbol":"BTCUSDT","action":"open_long","leverage":%d,"position_size_usd":%g,"stop_loss":%g,"take_profit":%g,"confidence":92,"risk_usd":%.6f,"trigger_price":99.8,"reasoning":"setup_type=breakout_momentum; why_now=前一根已闭合K线突破后本根继续站稳; invalidation_condition=跌回突破位; expected_holding_minutes=30; time_stop_minutes=45; entry_price_used=%g; raw_risk_pct=%.6f; raw_reward_pct=%.6f; round_trip_cost_roi_pct=%.6f; calculated_net_risk_pct=%.6f; calculated_net_reward_pct=%.6f; calculated_net_rr=%.6f; wait_one_more_candle=no"}]`+"\n```\n",
			leverage, size, stop, target, size*est.NetRiskPct/(100*est.Leverage), entry, est.RawRiskPct, est.RawRewardPct, est.RoundTripCostROIPct, est.NetRiskPct, est.NetRewardPct, est.NetRiskRewardRatio)
	}
	sb.WriteString("独立观望示例：\n```json\n" + `[{"action":"wait","reasoning":"no_trade: 闭合K线尚未触发可验证的setup"}]` + "\n```\n\n")
	return sb.String()
}

// shortTermBTCDirectionConstraintPrompt 是 StrategyV 专用的 BTC 方向约束。
// 代码门槛与 validateBTCDirectionConstraint 一致；V 的 user prompt 不提供恐贪指数和 BTC 日线，因此不引用它们。
func shortTermBTCDirectionConstraintPrompt() string {
	var sb strings.Builder
	sb.WriteString("# 🧭 StrategyV 市场环境与方向约束\n\n")
	sb.WriteString("用户消息中的 **BTC 4h 市场环境** 标签、BTC 1h/4h 涨跌和 BTC 最近已闭合 3m 结构，是 V 的方向过滤依据。V 不使用恐贪指数和 BTC 日线，不要自行假设这些数据。\n\n")

	sb.WriteString("**代码强制的方向门槛（按 BTC 4h 标签）**：\n")
	sb.WriteString("- 4h 下跌趋势：山寨币 open_long 需 confidence ≥ 90；BTC/ETH 做多和所有做空按本轮常规门槛。\n")
	sb.WriteString("- 4h 上涨趋势：任何 open_short 需 confidence ≥ 90。\n")
	sb.WriteString("- 4h 震荡：多空均按本轮常规门槛。\n\n")

	sb.WriteString("**短线 beta 过滤（按 BTC 1h 与最近已闭合 3m 结构）**：\n")
	sb.WriteString("- 4h 只决定逆势门槛，不决定 3m 入场。4h 下跌中的 BTC/ETH 反弹做多限于 1h 已企稳的 trend_pullback 或下破收回的 failed_breakout，目标看 3m 区间或 1h 最近阻力，不按趋势反转持仓。\n")
	sb.WriteString("- 山寨币方向与 BTC 当前 3m 结构冲突时（做多山寨而 BTC 正在跌破 3m 区间下沿，或做空山寨而 BTC 正在放量上破），即使山寨自身结构清晰也应 wait 或缩小仓位。\n")
	sb.WriteString("- BTC 1h 涨跌幅较大（约 >1%）且方向与你的山寨交易相反时优先 wait；方向一致时可作为确认，但不要在 BTC 已单边走完后追山寨。\n")
	sb.WriteString("- BTC 3m 横盘缩量时，山寨的独立急拉急跌主要是个币资金驱动，必须结合流动性、资金费率与 OI 判断，不能只看形态。\n\n")
	return sb.String()
}

// shortTermAutoTakeProfitPrompt 从 ShortTermAutoTakeProfitConfig 生成说明，保证 prompt 与执行层档位一致。
func shortTermAutoTakeProfitPrompt() string {
	cfg := ShortTermAutoTakeProfitConfig()
	major := autoTakeProfitConfigForSymbol("BTCUSDT", cfg)
	alt := autoTakeProfitConfigForSymbol("SOLUSDT", cfg)
	return fmt.Sprintf("- **StrategyV 自动止盈（代码执行，净ROI = 价格变动%%×杠杆 − 往返成本）**：BTC/ETH 净ROI ≥%.0f%% 减仓%.0f%%、≥%.0f%% 再减%.0f%%并启用 trailing（距最佳价 %.2f%%）、≥%.0f%% 全平；山寨币 %.0f%%/%.0f%%/%.0f%%，trailing %.2f%%。第一次自动减仓后剩余仓位止损会移到整笔保本。你的 take_profit 仍是最终目标，自动减仓无需手动触发。\n",
		major.Stage0Threshold, major.Stage0ClosePct, major.Stage1Threshold, major.Stage1ClosePct, major.TrailingDistancePct, major.FullCloseThreshold,
		alt.Stage0Threshold, alt.Stage1Threshold, alt.FullCloseThreshold, alt.TrailingDistancePct)
}

// buildUserPrompt 构建 User Prompt（动态数据）
func buildUserPrompt(ctx *Context) string {
	var sb strings.Builder

	// 系统状态
	sb.WriteString(fmt.Sprintf("**时间**: %s | **周期**: #%d | **运行**: %d分钟\n\n",
		ctx.CurrentTime, ctx.CallCount, ctx.RuntimeMinutes))

	// 宏观市场环境（恐贪指数 + BTC日线摘要）
	if macroCtx := formatMacroContext(ctx); macroCtx != "" {
		sb.WriteString(macroCtx)
	}

	// BTC 市场
	if btcData, hasBTC := ctx.MarketDataMap["BTCUSDT"]; hasBTC {
		sb.WriteString(fmt.Sprintf("**BTC**: %s (1h: %+.2f%%, 4h: %+.2f%%) | MACD: %s | RSI: %.2f\n",
			market.FormatPrice(btcData.CurrentPrice), btcData.PriceChange1h, btcData.PriceChange4h,
			market.FormatIndicator(btcData.CurrentMACD), btcData.CurrentRSI7))
		if envLabel := formatBTCEnvironment(ctx); envLabel != "" {
			sb.WriteString(envLabel)
		}
		sb.WriteString("\n")
	}

	// 账户
	sb.WriteString(fmt.Sprintf("**账户**: 净值%.2f | 余额%.2f (%.1f%%) | 盈亏%+.2f%% | 保证金%.1f%% | 持仓%d个\n",
		ctx.Account.TotalEquity,
		ctx.Account.AvailableBalance,
		(ctx.Account.AvailableBalance/ctx.Account.TotalEquity)*100,
		ctx.Account.TotalPnLPct,
		ctx.Account.MarginUsedPct,
		ctx.Account.PositionCount))
	if ctx.Account.PeakEquity > 0 {
		sb.WriteString(fmt.Sprintf("**全局峰值净值**: %.2f | 当前回撤: %.2f%%\n", ctx.Account.PeakEquity, ctx.Account.DrawdownFromPeakPct))
	}
	sb.WriteString("\n")

	// 持仓（完整市场数据）
	if len(ctx.Positions) > 0 {
		sb.WriteString("## 当前持仓\n")
		for i, pos := range ctx.Positions {
			// 计算持仓时长
			holdingDuration := ""
			if pos.UpdateTime > 0 {
				durationMs := time.Now().UnixMilli() - pos.UpdateTime
				durationMin := durationMs / (1000 * 60) // 转换为分钟
				if durationMin < 60 {
					holdingDuration = fmt.Sprintf(" | 持仓时长%d分钟", durationMin)
				} else {
					durationHour := durationMin / 60
					durationMinRemainder := durationMin % 60
					holdingDuration = fmt.Sprintf(" | 持仓时长%d小时%d分钟", durationHour, durationMinRemainder)
				}
			}

			sb.WriteString(fmt.Sprintf("%d. %s %s | 入场价%s 当前价%s | 浮盈亏%+.2f USDT (%+.2f%%) | 杠杆%dx | 保证金%.0f | 强平价%s%s\n",
				i+1, pos.Symbol, strings.ToUpper(pos.Side),
				market.FormatPrice(pos.EntryPrice), market.FormatPrice(pos.MarkPrice), pos.UnrealizedPnL, pos.UnrealizedPnLPct,
				pos.Leverage, pos.MarginUsed, market.FormatPrice(pos.LiquidationPrice), holdingDuration))
			sb.WriteString(formatPositionRiskState(ctx, pos))
			sb.WriteString("\n")

			// 使用FormatMarketData输出完整市场数据
			if marketData, ok := ctx.MarketDataMap[pos.Symbol]; ok {
				sb.WriteString(market.Format(marketData))
				// 注入与 StrategyB 相同的结构/位置指标，帮助 StrategyA 判断入场位置与止损空间。
				sb.WriteString(extraUserPromptForStrategyB(marketData, ctx.ScanIntervalMin))
				sb.WriteString("\n")
			}
			// 入场论据（供 LLM 对比是否应继续持有）
			sb.WriteString(formatEntryThesis(pos))
		}
	} else {
		sb.WriteString("**当前持仓**: 无\n\n")
	}

	// 候选币种（完整市场数据）
	sb.WriteString(fmt.Sprintf("## 候选币种 (最多%d个)\n\n", len(ctx.MarketDataMap)))
	displayedCount := 0
	for _, coin := range ctx.CandidateCoins {
		marketData, hasData := ctx.MarketDataMap[coin.Symbol]
		if !hasData {
			continue
		}
		displayedCount++

		sourceTags := ""
		if len(coin.Sources) > 1 {
			sourceTags = " (AI500+OI_Top双重信号)"
		} else if len(coin.Sources) == 1 && coin.Sources[0] == "oi_top" {
			sourceTags = " (OI_Top持仓增长)"
		}

		// 使用FormatMarketData输出完整市场数据
		sb.WriteString(fmt.Sprintf("### %d. %s%s\n\n", displayedCount, coin.Symbol, sourceTags))
		sb.WriteString(formatOITopDetail(ctx, coin.Symbol))
		sb.WriteString(market.Format(marketData))
		// 注入与 StrategyB 相同的结构/位置指标，帮助 StrategyA 判断入场位置与止损空间。
		sb.WriteString(extraUserPromptForStrategyB(marketData, ctx.ScanIntervalMin))
		sb.WriteString("\n")
	}
	sb.WriteString("\n")

	// 历史交易表现：夏普比率，交易笔数，胜率
	sb.WriteString(getPerformance(ctx))

	sb.WriteString("---\n\n")
	sb.WriteString("现在请分析并输出决策（思维链 + JSON）\n")

	return sb.String()
}

// 格式化持仓的风险状态
func formatPositionRiskState(ctx *Context, pos PositionInfo) string {
	var st *AutoTPState
	if ctx != nil && ctx.AutoState != nil && ctx.AutoState.TP != nil {
		st = ctx.AutoState.TP[pos.Symbol+"_"+strings.ToLower(pos.Side)]
	}
	initialStop := pos.EntryStopLoss
	currentStop := 0.0
	stage, realizedNet, bestPrice, trailing := 0, 0.0, 0.0, false
	if st != nil {
		if st.InitialStop > 0 {
			initialStop = st.InitialStop
		}
		currentStop, stage, realizedNet, bestPrice, trailing = st.CurrentStop, st.Stage, st.RealizedNetPnL, st.BestPrice, st.TrailingActive
	}

	side := strings.ToLower(pos.Side)
	unitRisk := 0.0
	currentMove := 0.0
	favorable := 0.0
	if side == "long" {
		unitRisk = pos.EntryPrice - initialStop
		currentMove = pos.MarkPrice - pos.EntryPrice
		favorable = bestPrice - pos.EntryPrice
	} else {
		unitRisk = initialStop - pos.EntryPrice
		currentMove = pos.EntryPrice - pos.MarkPrice
		favorable = pos.EntryPrice - bestPrice
	}
	if bestPrice <= 0 {
		favorable = currentMove
	}
	if unitRisk <= 0 || pos.Quantity <= 0 {
		return fmt.Sprintf("**仓位管理状态**: 浮盈亏=%+.2f USDT | 初始风险尚不可用（等待有效初始止损）。\n", pos.UnrealizedPnL)
	}
	initialRiskUSD := unitRisk * pos.Quantity
	currentR := currentMove / unitRisk
	mfeR := favorable / unitRisk
	drawdownR := mfeR - currentR
	distanceStopPct, distanceStopR := 0.0, 0.0
	if currentStop > 0 && pos.MarkPrice > 0 {
		if side == "long" {
			distanceStopPct = (pos.MarkPrice - currentStop) / pos.MarkPrice * 100
			distanceStopR = (pos.MarkPrice - currentStop) / unitRisk
		} else {
			distanceStopPct = (currentStop - pos.MarkPrice) / pos.MarkPrice * 100
			distanceStopR = (currentStop - pos.MarkPrice) / unitRisk
		}
	}
	stopInfo := "无"
	if currentStop > 0 {
		stopInfo = fmt.Sprintf("%s（距止损%.2f%% / %.2fR）", market.FormatPrice(currentStop), distanceStopPct, distanceStopR)
	}
	return fmt.Sprintf("**仓位风险**: 初始风险=%.2f USDT (1R) | 当前=%+.2fR | MFE=%.2fR | 从MFE回撤=%.2fR | 已实现净收益估算=%+.2f USDT | Stage=%d | protected_stop=%s | trailing=%t。AI只能维持或加强该保护，不能放宽。\n",
		initialRiskUSD, currentR, mfeR, drawdownR, realizedNet, stage, stopInfo, trailing)
}

// formatEntryThesis 格式化持仓的入场论据（供 LLM 对比当前状态）
func formatEntryThesis(pos PositionInfo) string {
	if pos.EntryReasoning == "" || strings.HasPrefix(pos.EntryReasoning, "(unknown") {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("**入场论据** (信心度 %d", pos.EntryConfidence))
	if pos.EntryStopLoss > 0 {
		sb.WriteString(fmt.Sprintf(", 止损 %s", market.FormatPrice(pos.EntryStopLoss)))
	}
	if pos.EntryTakeProfit > 0 {
		sb.WriteString(fmt.Sprintf(", 目标 %s", market.FormatPrice(pos.EntryTakeProfit)))
	}
	sb.WriteString("):\n")
	sb.WriteString(pos.EntryReasoning)
	sb.WriteString("\n")
	sb.WriteString("**请对比**: 保留上述原始入场论据，结合当前市场判断预期获利过程是否正在兑现、已经兑现、减弱或失效。入场逻辑未变且止损未到，不要求继续完整持仓；请权衡剩余机会、风险、时间与成本，选择持有、减仓、调整保护或退出。继续持有需给出当前支持证据，不能仅以止损未到为理由。\n\n")
	return sb.String()
}

// extraUserPromptForStrategyB 策略B的额外用户提示词信息
func extraUserPromptForStrategyB(marketData *market.Data, scanIntervalMin int) string {
	if scanIntervalMin <= 0 {
		scanIntervalMin = 3
	}
	var sb strings.Builder
	if marketData.IntradayATR14 > 0 {
		sb.WriteString(fmt.Sprintf(
			"intraday_atr14 (%dm) = %s\n\n",
			market.ShortTermBarIntervalMinutes, market.FormatIndicator(marketData.IntradayATR14),
		))
	}

	// 用于硬规则（禁止明显逆势）和宏观判断的涨跌幅信息
	// 注意：此字段在 market.Get 中计算（基于3m/4h K线），可用于快速识别“顺势/逆势”
	sb.WriteString(fmt.Sprintf("price_change: 1h: %+.2f%%, 4h: %+.2f%%\n\n", marketData.PriceChange1h, marketData.PriceChange4h))

	if marketData.VolatilityPct > 0 {
		sb.WriteString(fmt.Sprintf(
			"normalized_volatility (ATR14/price) = %s\n\n",
			market.FormatIndicator(marketData.VolatilityPct),
		))
	}

	if lt := marketData.LongerTermContext; lt != nil {

		if lt.MarketStructure != "" {
			sb.WriteString(fmt.Sprintf(
				"4h_market_structure = %s\n\n",
				lt.MarketStructure,
			))
		}

		if lt.CandleSignal != "" {
			sb.WriteString(fmt.Sprintf(
				"4h_latest_candle_signal = %s\n\n",
				lt.CandleSignal,
			))
		}

		if lt.Support > 0 && lt.Resistance > 0 {
			sb.WriteString(fmt.Sprintf(
				"4h_support_resistance = [%s, %s]\n\n",
				market.FormatPrice(lt.Support), market.FormatPrice(lt.Resistance),
			))

			// ===== 位置感/空间感（用于避免在区间上沿追多、下沿追空）=====
			if marketData.CurrentPrice > 0 && lt.Resistance > lt.Support {
				price := marketData.CurrentPrice
				posInRange := (price - lt.Support) / (lt.Resistance - lt.Support)
				if posInRange < 0 {
					posInRange = 0
				}
				if posInRange > 1 {
					posInRange = 1
				}

				distToResPct := (lt.Resistance - price) / price * 100
				distToSupPct := (price - lt.Support) / price * 100

				sb.WriteString(fmt.Sprintf("position_in_range_4h = %.3f\n\n", posInRange))
				sb.WriteString(fmt.Sprintf("dist_to_resistance_pct = %.3f%%\n\n", distToResPct))
				sb.WriteString(fmt.Sprintf("dist_to_support_pct = %.3f%%\n\n", distToSupPct))

				if lt.ATR14 > 0 {
					distToResATR := (lt.Resistance - price) / lt.ATR14
					distToSupATR := (price - lt.Support) / lt.ATR14
					sb.WriteString(fmt.Sprintf("dist_to_resistance_atr (ATR14=%s) = %.3f\n\n", market.FormatIndicator(lt.ATR14), distToResATR))
					sb.WriteString(fmt.Sprintf("dist_to_support_atr (ATR14=%s) = %.3f\n\n", market.FormatIndicator(lt.ATR14), distToSupATR))
				}
			}
		}
	}

	return sb.String()
}

// buildUserPromptB B策略的User Prompt重载示例：在顶部标注版本，并可按需精简候选展示
func buildUserPromptB(ctx *Context) string {
	var sb strings.Builder

	// 系统状态
	sb.WriteString(fmt.Sprintf("**时间**: %s | **周期**: #%d | **运行**: %d分钟\n\n",
		ctx.CurrentTime, ctx.CallCount, ctx.RuntimeMinutes))

	// 宏观市场环境（恐贪指数 + BTC日线摘要）
	if macroCtx := formatMacroContext(ctx); macroCtx != "" {
		sb.WriteString(macroCtx)
	}

	// BTC 市场
	if btcData, hasBTC := ctx.MarketDataMap["BTCUSDT"]; hasBTC {
		sb.WriteString(fmt.Sprintf("**BTC**: %s (1h: %+.2f%%, 4h: %+.2f%%) | MACD: %s | RSI: %.2f\n",
			market.FormatPrice(btcData.CurrentPrice), btcData.PriceChange1h, btcData.PriceChange4h,
			market.FormatIndicator(btcData.CurrentMACD), btcData.CurrentRSI7))
		if envLabel := formatBTCEnvironment(ctx); envLabel != "" {
			sb.WriteString(envLabel)
		}
		sb.WriteString("\n")
	}

	// 账户
	sb.WriteString(fmt.Sprintf("**账户**: 净值%.2f | 余额%.2f (%.1f%%) | 盈亏%+.2f%% | 保证金%.1f%% | 持仓%d个\n",
		ctx.Account.TotalEquity,
		ctx.Account.AvailableBalance,
		(ctx.Account.AvailableBalance/ctx.Account.TotalEquity)*100,
		ctx.Account.TotalPnLPct,
		ctx.Account.MarginUsedPct,
		ctx.Account.PositionCount))
	if ctx.Account.PeakEquity > 0 {
		sb.WriteString(fmt.Sprintf("**全局峰值净值**: %.2f | 当前回撤: %.2f%%\n", ctx.Account.PeakEquity, ctx.Account.DrawdownFromPeakPct))
	}
	sb.WriteString("\n")

	// 持仓（完整市场数据）
	if len(ctx.Positions) > 0 {
		sb.WriteString("## 当前持仓\n")
		for i, pos := range ctx.Positions {
			// 计算持仓时长
			holdingDuration := ""
			if pos.UpdateTime > 0 {
				durationMs := time.Now().UnixMilli() - pos.UpdateTime
				durationMin := durationMs / (1000 * 60) // 转换为分钟
				if durationMin < 60 {
					holdingDuration = fmt.Sprintf(" | 持仓时长%d分钟", durationMin)
				} else {
					durationHour := durationMin / 60
					durationMinRemainder := durationMin % 60
					holdingDuration = fmt.Sprintf(" | 持仓时长%d小时%d分钟", durationHour, durationMinRemainder)
				}
			}

			sb.WriteString(fmt.Sprintf("%d. %s %s | 入场价%s 当前价%s | 盈亏%+.2f%% | 杠杆%dx | 保证金%.0f | 强平价%s%s\n\n",
				i+1, pos.Symbol, strings.ToUpper(pos.Side),
				market.FormatPrice(pos.EntryPrice), market.FormatPrice(pos.MarkPrice), pos.UnrealizedPnLPct,
				pos.Leverage, pos.MarginUsed, market.FormatPrice(pos.LiquidationPrice), holdingDuration))

			// 使用FormatMarketData输出完整市场数据
			if marketData, ok := ctx.MarketDataMap[pos.Symbol]; ok {
				sb.WriteString(market.Format(marketData))
				// 相对于strategyA，strategyB增加了一些新指标
				sb.WriteString(extraUserPromptForStrategyB(marketData, ctx.ScanIntervalMin))
				sb.WriteString("\n")
			}
			// 入场论据（供 LLM 对比是否应继续持有）
			sb.WriteString(formatEntryThesis(pos))
		}
	} else {
		sb.WriteString("**当前持仓**: 无\n\n")
	}

	// 候选币种（完整市场数据）
	sb.WriteString(fmt.Sprintf("## 候选币种 (最多%d个)\n\n", len(ctx.MarketDataMap)))
	displayedCount := 0
	for _, coin := range ctx.CandidateCoins {
		marketData, hasData := ctx.MarketDataMap[coin.Symbol]
		if !hasData {
			continue
		}
		displayedCount++

		sourceTags := ""
		if len(coin.Sources) > 1 {
			sourceTags = " (AI500+OI_Top双重信号)"
		} else if len(coin.Sources) == 1 && coin.Sources[0] == "oi_top" {
			sourceTags = " (OI_Top持仓增长)"
		}

		// 使用FormatMarketData输出完整市场数据
		sb.WriteString(fmt.Sprintf("### %d. %s%s\n\n", displayedCount, coin.Symbol, sourceTags))
		sb.WriteString(formatOITopDetail(ctx, coin.Symbol))
		sb.WriteString(market.Format(marketData))
		sb.WriteString(extraUserPromptForStrategyB(marketData, ctx.ScanIntervalMin))
		sb.WriteString("\n")
	}
	sb.WriteString("\n")

	// 历史交易表现：夏普比率，交易笔数，胜率
	sb.WriteString(getPerformance(ctx))

	sb.WriteString("---\n\n")
	sb.WriteString("现在请分析并输出决策（思维链 + JSON）\n")

	return sb.String()
}

// buildUserPromptShortTerm 构建 StrategyV 专用 User Prompt。
// 与 StrategyA/B 的通用提示不同，StrategyV 只把重点标的展开为短线 OHLCV/1h 上下文，
// 其余候选保留概览，避免短线实验的 prompt 体积和 API 成本失控。
func buildUserPromptShortTerm(ctx *Context) string {
	var sb strings.Builder
	barIntervalMin := market.ShortTermBarIntervalMinutes
	barCount := market.DefaultShortTermOutputPoints
	coverageMin := barCount * barIntervalMin
	scanIntervalMin := ctx.ScanIntervalMin
	if scanIntervalMin <= 0 {
		scanIntervalMin = barIntervalMin
	}
	sb.WriteString(fmt.Sprintf("**StrategyV时间尺度**: 扫描周期%d分钟 | K线周期%d分钟 | 最近%d根均已闭合，覆盖约%d分钟 | current_price为本轮实时价格快照，执行前会二次复核\n\n", scanIntervalMin, barIntervalMin, barCount, coverageMin))

	sb.WriteString(fmt.Sprintf("**时间**: %s | **周期**: #%d | **运行**: %d分钟 | **策略**: V 短线/波动交易\n\n",
		ctx.CurrentTime, ctx.CallCount, ctx.RuntimeMinutes))

	if btcData, hasBTC := ctx.MarketDataMap["BTCUSDT"]; hasBTC {
		sb.WriteString(fmt.Sprintf("**BTC市场锚点**: %s (1h: %+.2f%%, 4h: %+.2f%%) | MACD: %s | RSI7: %.2f\n",
			market.FormatPrice(btcData.CurrentPrice), btcData.PriceChange1h, btcData.PriceChange4h,
			market.FormatIndicator(btcData.CurrentMACD), btcData.CurrentRSI7))
		if envLabel := formatBTCEnvironment(ctx); envLabel != "" {
			sb.WriteString(envLabel)
		}
		sb.WriteString("\n")
	}

	availablePct := 0.0
	if ctx.Account.TotalEquity > 0 {
		availablePct = ctx.Account.AvailableBalance / ctx.Account.TotalEquity * 100
	}
	sb.WriteString(fmt.Sprintf("**账户**: 净值%.2f | 余额%.2f (%.1f%%) | 盈亏%+.2f%% | 保证金%.1f%% | 持仓%d个\n",
		ctx.Account.TotalEquity,
		ctx.Account.AvailableBalance,
		availablePct,
		ctx.Account.TotalPnLPct,
		ctx.Account.MarginUsedPct,
		ctx.Account.PositionCount))
	if ctx.Account.PeakEquity > 0 {
		sb.WriteString(fmt.Sprintf("**全局峰值净值**: %.2f | 当前回撤: %.2f%%\n", ctx.Account.PeakEquity, ctx.Account.DrawdownFromPeakPct))
	}
	sb.WriteString("\n")

	if watchlistText := formatShortTermWatchlist(ctx); watchlistText != "" {
		sb.WriteString(watchlistText)
	}

	sb.WriteString("## StrategyV 短线决策要求\n")
	sb.WriteString(fmt.Sprintf("- 主要判断窗口：最近 %d 根已闭合 %dm K线（约%d分钟）+ 1h/4h 背景；非重点候选仅提供轻量概览。\n", barCount, barIntervalMin, coverageMin))
	minConfidence := shortTermRequiredConfidence(ctx)
	sb.WriteString(fmt.Sprintf("- **本轮开仓门槛（代码强制）**：confidence ≥ %d（%s）；setup_type=other ≥ %d；BTC 方向约束触发时 ≥ 90；净 RR ≥ %.2f:1。\n",
		minConfidence, shortTermConfidenceModeLabel(minConfidence), minConfidence+shortTermOtherSetupConfidenceBonus, minRiskRewardFor(ctx)))
	sb.WriteString("- 先判断 setup_type：trend_pullback | breakout_momentum | range_reversal | exhaustion_reversal | failed_breakout | other | no_trade。\n")
	sb.WriteString("- 开仓前必须在 reasoning 中写明：setup_type、why_now、invalidation_condition、expected_holding_minutes、time_stop_minutes、entry_price_used、raw_risk_pct、raw_reward_pct、round_trip_cost_roi_pct、calculated_net_risk_pct、calculated_net_reward_pct、calculated_net_rr、wait_one_more_candle。\n")
	sb.WriteString("- `position_in_3m_range` 中部不是否决项；range_reversal 才要求贴边。非突破 setup 在硬门槛通过且闭合K线已触发时 `wait_one_more_candle=no` 并本轮开仓。breakout_momentum 必须等突破后的确认K，突破当根只加入 watchlist。\n")
	sb.WriteString("- 如果没有清晰触发点（无法分类 setup），输出 wait；不要因为短线策略就强行交易。\n\n")

	if len(ctx.Positions) > 0 {
		sb.WriteString("## 当前持仓（重点短线复核）\n")
		for i, pos := range ctx.Positions {
			holdingDuration := ""
			if pos.UpdateTime > 0 {
				durationMs := time.Now().UnixMilli() - pos.UpdateTime
				durationMin := durationMs / (1000 * 60)
				if durationMin < 60 {
					holdingDuration = fmt.Sprintf(" | 持仓时长%d分钟", durationMin)
				} else {
					holdingDuration = fmt.Sprintf(" | 持仓时长%d小时%d分钟", durationMin/60, durationMin%60)
				}
			}
			sb.WriteString(fmt.Sprintf("%d. %s %s | 入场价%s 当前价%s | 盈亏%+.2f%% | 杠杆%dx | 保证金%.0f | 强平价%s%s\n\n",
				i+1, pos.Symbol, strings.ToUpper(pos.Side), market.FormatPrice(pos.EntryPrice), market.FormatPrice(pos.MarkPrice),
				pos.UnrealizedPnLPct, pos.Leverage, pos.MarginUsed, market.FormatPrice(pos.LiquidationPrice), holdingDuration))
			if marketData, ok := ctx.MarketDataMap[pos.Symbol]; ok {
				sb.WriteString(formatShortTermMarketData(marketData, ctx.ScanIntervalMin, true))
			}
			sb.WriteString(formatShortTermProtection(ctx, pos))
			sb.WriteString(formatEntryThesisShortTerm(pos))
		}
	} else {
		sb.WriteString("**当前持仓**: 无\n\n")
	}

	heavySymbols := make(map[string]bool)
	for sym, data := range ctx.MarketDataMap {
		if isShortTermHeavyData(data) {
			heavySymbols[sym] = true
		}
	}

	sb.WriteString(fmt.Sprintf("## 重点短线候选（完整已闭合%dm OHLCV + 1h/4h上下文）\n\n", barIntervalMin))
	displayedHeavy := 0
	displayedHeavySymbols := make(map[string]bool)
	for _, item := range ctx.ShortTermWatchlist {
		marketData, hasData := ctx.MarketDataMap[item.Symbol]
		if !hasData || !heavySymbols[item.Symbol] {
			continue
		}
		displayedHeavy++
		displayedHeavySymbols[item.Symbol] = true
		sb.WriteString(fmt.Sprintf("### %d. %s (watchlist: %s/%s)\n\n", displayedHeavy, item.Symbol, fallbackText(item.SideBias, "n/a"), fallbackText(item.SetupType, "n/a")))
		sb.WriteString(formatShortTermMarketData(marketData, ctx.ScanIntervalMin, true))
	}
	for _, coin := range ctx.CandidateCoins {
		if displayedHeavySymbols[coin.Symbol] {
			continue
		}
		marketData, hasData := ctx.MarketDataMap[coin.Symbol]
		if !hasData || !heavySymbols[coin.Symbol] {
			continue
		}
		displayedHeavy++
		sb.WriteString(fmt.Sprintf("### %d. %s%s\n\n", displayedHeavy, coin.Symbol, shortTermSourceTags(coin)))
		sb.WriteString(formatShortTermMarketData(marketData, ctx.ScanIntervalMin, true))
	}
	if displayedHeavy == 0 {
		sb.WriteString("无重点短线候选数据。\n\n")
	}

	sb.WriteString("## 其他候选概览（只用于初筛；缺少OHLCV细节时不要强开仓）\n\n")
	displayedLight := 0
	for _, coin := range ctx.CandidateCoins {
		marketData, hasData := ctx.MarketDataMap[coin.Symbol]
		if !hasData || heavySymbols[coin.Symbol] {
			continue
		}
		displayedLight++
		sb.WriteString(fmt.Sprintf("%d. %s%s | price %s | 1h %+.2f%% | 4h %+.2f%% | MACD %s | RSI7 %.1f | %s\n",
			displayedLight, coin.Symbol, shortTermSourceTags(coin), market.FormatPrice(marketData.CurrentPrice),
			marketData.PriceChange1h, marketData.PriceChange4h, market.FormatIndicator(marketData.CurrentMACD),
			marketData.CurrentRSI7, formatShortTermSetupSnapshot(marketData)))
	}
	if displayedLight == 0 {
		sb.WriteString("无其他候选。\n")
	}
	sb.WriteString("\n")

	sb.WriteString(getPerformance(ctx))

	sb.WriteString("---\n\n")
	sb.WriteString("现在请按 StrategyV 短线要求输出：先给简短行情解读与 setup 筛选，再输出 JSON 决策数组。\n")
	return sb.String()
}

func formatShortTermWatchlist(ctx *Context) string {
	if ctx == nil || len(ctx.ShortTermWatchlist) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("## StrategyV Watchlist（上一轮待确认setup，优先复查，最多3个）\n\n")
	for i, item := range ctx.ShortTermWatchlist {
		age := 0
		if item.FirstSeenCycle > 0 && ctx.CallCount >= item.FirstSeenCycle {
			age = ctx.CallCount - item.FirstSeenCycle
		}
		expireIn := 0
		if item.ExpiresAfterCycle > 0 {
			expireIn = item.ExpiresAfterCycle - ctx.CallCount
			if expireIn < 0 {
				expireIn = 0
			}
		}
		sb.WriteString(fmt.Sprintf("%d. %s | bias=%s | setup=%s | priority=%d | age=%d cycles | expires_in=%d cycles\n",
			i+1, item.Symbol, fallbackText(item.SideBias, "n/a"), fallbackText(item.SetupType, "n/a"), item.Priority, age, expireIn))
		if item.TriggerCondition != "" {
			sb.WriteString(fmt.Sprintf("   trigger: %s\n", item.TriggerCondition))
		}
		if item.InvalidationCondition != "" {
			sb.WriteString(fmt.Sprintf("   invalidation: %s\n", item.InvalidationCondition))
		}
		if item.TriggerPrice > 0 || item.InvalidationPrice > 0 || item.SuggestedStopLoss > 0 || item.SuggestedTakeProfit > 0 {
			sb.WriteString(fmt.Sprintf("   prices: trigger=%s invalidation=%s suggested_sl=%s suggested_tp=%s\n",
				market.FormatPrice(item.TriggerPrice), market.FormatPrice(item.InvalidationPrice), market.FormatPrice(item.SuggestedStopLoss), market.FormatPrice(item.SuggestedTakeProfit)))
		}
		if item.LastReasoning != "" {
			sb.WriteString(fmt.Sprintf("   last_reason: %s\n", item.LastReasoning))
		}
	}
	sb.WriteString("请先复查 watchlist：若触发且净RR合格可开仓；若未触发但仍有效，输出 wait 并 watchlist_action=keep；若失效/过期，输出 wait 并 watchlist_action=remove。不要为了保留watchlist而开仓。\n\n")
	return sb.String()
}

func fallbackText(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func isShortTermHeavyData(data *market.Data) bool {
	return data != nil && data.IntradaySeries != nil && len(data.IntradaySeries.Opens) > 0 && len(data.IntradaySeries.Closes) > 0
}

func shortTermSourceTags(coin CandidateCoin) string {
	if len(coin.Sources) > 1 {
		return " (AI500+OI_Top双重信号)"
	}
	if len(coin.Sources) == 1 && coin.Sources[0] == "oi_top" {
		return " (OI_Top持仓增长)"
	}
	return ""
}

func formatShortTermMarketData(data *market.Data, scanIntervalMin int, detailed bool) string {
	if scanIntervalMin <= 0 {
		scanIntervalMin = 3
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("current_price = %s | 1h %+.2f%% | 4h %+.2f%% | MACD %s | RSI7 %.2f\n",
		market.FormatPrice(data.CurrentPrice), data.PriceChange1h, data.PriceChange4h, market.FormatIndicator(data.CurrentMACD), data.CurrentRSI7))
	sb.WriteString(formatShortTermSetupSnapshot(data) + "\n")
	sb.WriteString(extraUserPromptForStrategyB(data, scanIntervalMin))

	if targets := data.ShortTermTargets; targets != nil {
		if level := targets.FirstObstacle(data.CurrentPrice, true); level != nil {
			fmt.Fprintf(&sb, "第一阻力 %s (%s)\n", market.FormatPrice(level.Price), level.Timeframe)
		}
		if level := targets.FirstObstacle(data.CurrentPrice, false); level != nil {
			fmt.Fprintf(&sb, "第一支撑 %s (%s)\n", market.FormatPrice(level.Price), level.Timeframe)
		}
		if len(targets.History) == 0 {
			fmt.Fprintf(&sb, "历史可达性暂缺（%s）\n", targets.HistoryStatus)
		}
		for _, h := range targets.History {
			fmt.Fprintf(&sb, "历史%d分钟 %s 有利波幅 P50 %.2f / P90 %.2f × 3m ATR (n=%d)\n", h.Minutes, h.Side, h.MedianATR, h.P90ATR, h.Samples)
		}
	}

	if detailed {
		sb.WriteString("短线原始市场数据（用于判断突破/回踩/假突破/衰竭）：\n")
		sb.WriteString(market.Format(data))
	} else if data.NofxAI300 != nil || data.NofxHeatmap != nil {
		sb.WriteString(market.Format(data))
	}
	sb.WriteString("\n")
	return sb.String()
}

func formatShortTermSetupSnapshot(data *market.Data) string {
	if data == nil || data.IntradaySeries == nil {
		return "setup_snapshot: intraday_series_unavailable"
	}
	s := data.IntradaySeries
	closes := s.Closes
	if len(closes) == 0 {
		closes = s.MidPrices
	}
	if len(closes) == 0 {
		return "setup_snapshot: price_series_unavailable"
	}

	firstClose := closes[0]
	lastClose := closes[len(closes)-1]
	changePct := 0.0
	if firstClose > 0 {
		changePct = (lastClose - firstClose) / firstClose * 100
	}

	high, low := maxMinFromSeries(s.Highs, s.Lows, closes)
	posInRange := 0.0
	if high > low {
		posInRange = (lastClose - low) / (high - low)
		if posInRange < 0 {
			posInRange = 0
		}
		if posInRange > 1 {
			posInRange = 1
		}
	}

	volumeMsg := "volume=n/a"
	if len(s.Volumes) > 0 {
		avgVol := avgFloat(s.Volumes)
		lastVol := s.Volumes[len(s.Volumes)-1]
		if avgVol > 0 {
			volumeMsg = fmt.Sprintf("last_volume/avg=%.2fx", lastVol/avgVol)
		}
	}

	macdSlope := slopeLabel(s.MACDValues)
	rsiNow := lastFloat(s.RSI7Values)
	emaSide := "ema=n/a"
	if len(s.EMA20Values) > 0 {
		lastEMA := s.EMA20Values[len(s.EMA20Values)-1]
		if lastClose >= lastEMA {
			emaSide = "price_above_ema20"
		} else {
			emaSide = "price_below_ema20"
		}
	}

	trigger := "pre_trigger_range=n/a"
	if n := len(s.Closes); n >= 2 && len(s.Highs) == n && len(s.Lows) == n {
		priorHigh, priorLow := maxMinFromSeries(s.Highs[:n-1], s.Lows[:n-1], nil)
		trigger = fmt.Sprintf("pre_trigger_range=[%s, %s] | trigger_close=%s", market.FormatPrice(priorLow), market.FormatPrice(priorHigh), market.FormatPrice(lastClose))
	}
	return fmt.Sprintf("setup_snapshot: points=%d | change=%+.2f%% | range=[%s, %s] | position_in_3m_range=%.2f | %s | macd_slope=%s | rsi7=%.1f | %s | intraday_atr14=%s",
		len(closes), changePct, market.FormatPrice(low), market.FormatPrice(high), posInRange, volumeMsg, macdSlope, rsiNow, emaSide, market.FormatIndicator(data.IntradayATR14)) + " | " + trigger
}

func maxMinFromSeries(highs, lows, fallback []float64) (float64, float64) {
	if len(highs) > 0 && len(lows) > 0 {
		high := highs[0]
		low := lows[0]
		for _, v := range highs {
			if v > high {
				high = v
			}
		}
		for _, v := range lows {
			if v < low {
				low = v
			}
		}
		return high, low
	}
	if len(fallback) == 0 {
		return 0, 0
	}
	high := fallback[0]
	low := fallback[0]
	for _, v := range fallback {
		if v > high {
			high = v
		}
		if v < low {
			low = v
		}
	}
	return high, low
}

func avgFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func lastFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	return values[len(values)-1]
}

func slopeLabel(values []float64) string {
	if len(values) < 2 {
		return "n/a"
	}
	last := values[len(values)-1]
	prev := values[len(values)-2]
	delta := last - prev
	if delta > 0 {
		return "rising"
	}
	if delta < 0 {
		return "falling"
	}
	return "flat"
}

func formatShortTermProtection(ctx *Context, pos PositionInfo) string {
	price := func(v float64) string {
		if v <= 0 {
			return "未知"
		}
		return market.FormatPrice(v)
	}
	initial, stop, target := pos.EntryStopLoss, 0.0, 0.0
	stage := "未知"
	if ctx.AutoState != nil {
		if st := ctx.AutoState.TP[pos.Symbol+"_"+strings.ToLower(pos.Side)]; st != nil {
			if st.InitialStop > 0 {
				initial = st.InitialStop
			}
			stop, target = st.CurrentStop, st.CurrentTakeProfit
			stage = fmt.Sprint(st.Stage)
		}
	}
	return fmt.Sprintf("已知持仓保护：剩余数量=%s | 初始止损=%s | 当前保护止损=%s | 当前止盈=%s | 自动止盈阶段=%s。调整止损只能收紧。\n", market.FormatPrice(pos.Quantity), price(initial), price(stop), price(target), stage)
}

func formatEntryThesisShortTerm(pos PositionInfo) string {
	if pos.EntryReasoning == "" || strings.HasPrefix(pos.EntryReasoning, "(unknown") {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("**入场论据** (信心度 %d", pos.EntryConfidence))
	if pos.EntryStopLoss > 0 {
		sb.WriteString(fmt.Sprintf(", 初始止损 %s", market.FormatPrice(pos.EntryStopLoss)))
	}
	if pos.EntryTakeProfit > 0 {
		sb.WriteString(fmt.Sprintf(", 记录目标 %s", market.FormatPrice(pos.EntryTakeProfit)))
	}
	sb.WriteString(")：\n")
	sb.WriteString(pos.EntryReasoning)
	sb.WriteString("\n")
	sb.WriteString("**StrategyV复核**: 入场 setup 是否仍有效？是否已有 follow-through？若只是短线噪声且止损未触发，优先 hold/移动止损；若突破失败、回踩失效或动能明显衰竭，请说明失效条件再平仓/减仓。\n\n")
	return sb.String()
}

// autoRiskControlPrompt 返回系统自动风控机制的描述（注入 System Prompt）
func autoRiskControlPrompt() string {
	var sb strings.Builder
	sb.WriteString("## 系统自动风控机制\n\n")
	sb.WriteString("本系统内置自动风控规则，在你的决策**之前**独立运行。当触发时，**该周期不会调用你**，系统直接执行操作。\n")
	sb.WriteString("你会在下一次被调用时看到这些操作的记录（在「近期系统自动操作」中）。\n\n")
	sb.WriteString("**自动止盈**：当某个持仓的净ROI（扣除手续费和滑点后）达到阈值时，系统会分阶段部分平仓或全部平仓。\n")
	sb.WriteString("**自动止损**：当夏普比率极差、连续亏损过多或保证金占用过高时，系统会对浮亏持仓执行部分平仓以降低风险。\n\n")
	sb.WriteString("**你应该**：\n")
	sb.WriteString("1. 查看「近期系统自动操作」和「最近交易结果」中的平仓来源\n")
	sb.WriteString("2. 如果某个持仓已被系统部分平仓，评估剩余仓位是否仍有持有价值\n")
	sb.WriteString("3. 从自动止损事件中学习：如果某类交易反复触发自动止损，说明入场质量可能有问题\n")
	sb.WriteString("4. 不要与自动风控对抗（例如系统刚止损平仓后立即重新开仓同方向）\n\n")
	return sb.String()
}

// getPerformance 获取历史表现信息
func getPerformance(ctx *Context) string {
	var sb strings.Builder
	if ctx.Performance == nil {
		return "有效绩效: 无样本 | 夏普比率未定义\n"
	}

	var perf *logger.PerformanceAnalysis

	switch v := ctx.Performance.(type) {
	case *logger.PerformanceAnalysis:
		perf = v
	case logger.PerformanceAnalysis:
		perf = &v
	default:
		return "有效绩效: 无样本 | 夏普比率未定义\n"
	}

	if ctx.PerformanceReset {
		sb.WriteString("**绩效重置**: 空仓且距上次真实交易已满10天；按正常模式重新评估新机会，旧连亏不参与决策。\n")
	}
	sharpe := "未定义（样本不足）"
	if perf.TotalTrades >= 2 {
		sharpe = fmt.Sprintf("%.2f", perf.SharpeRatio)
	}
	sb.WriteString(fmt.Sprintf("**有效绩效**: %d笔交易 | 胜率%.1f%% | 夏普比率%s | 当前连亏: %d 笔\n",
		perf.TotalTrades, perf.WinRate*100, sharpe, perf.CurrentLosingStreak))
	if ctx.LifetimePerformance != nil {
		lifetime := ctx.LifetimePerformance
		pnl := 0.0
		for _, stat := range lifetime.SymbolStats {
			pnl += stat.TotalPnL
		}
		sb.WriteString(fmt.Sprintf("**历史累计（仅展示，不参与决策）**: %d笔交易 | 已实现盈亏%+.2f USDT\n", lifetime.TotalTrades, pnl))
	}

	// 最近交易结果（含平仓来源）
	sb.WriteString(formatRecentTrades(ctx.RecentTrades))

	// 近期系统自动操作记录
	sb.WriteString(formatAutoEvents(ctx.RecentAutoEvents))

	return sb.String()
}

// formatRecentTrades 格式化最近交易结果（含平仓来源）
func formatRecentTrades(trades []logger.TradeOutcome) string {
	if len(trades) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("\n**最近交易结果**:\n")
	for i, t := range trades {
		sourceLabel := "LLM"
		switch t.CloseSource {
		case "auto_stop_loss":
			sourceLabel = "系统自动止损"
		case "auto_take_profit":
			sourceLabel = "系统自动止盈"
		}
		sb.WriteString(fmt.Sprintf("  %d. %s %s | 开%s→平%s | 盈亏%+.2f%% (%.2f USDT) | 持仓%s | 平仓来源: %s\n",
			i+1, t.Symbol, strings.ToUpper(t.Side),
			market.FormatPrice(t.OpenPrice), market.FormatPrice(t.ClosePrice),
			t.PnLPct, t.PnL,
			t.Duration,
			sourceLabel,
		))
	}
	return sb.String()
}

// formatAutoEvents 格式化近期系统自动操作记录
func formatAutoEvents(events []AutoEventSummary) string {
	if len(events) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("\n**近期系统自动操作**（系统自动执行，不经过你的决策）:\n")
	for _, ev := range events {
		sourceLabel := "自动止盈"
		if ev.Source == "auto_stop_loss" {
			sourceLabel = "自动止损"
		} else if ev.Source == "auto_trailing_stop" {
			sourceLabel = "自动追踪止损"
		}
		actionLabel := ev.Action
		switch ev.Action {
		case "partial_close":
			actionLabel = "部分平仓"
		case "close_long":
			actionLabel = "平多"
		case "close_short":
			actionLabel = "平空"
		}
		line := fmt.Sprintf("  - [%s] %s %s (%s)", ev.Time, ev.Symbol, actionLabel, sourceLabel)
		if ev.Reasoning != "" {
			line += " | " + ev.Reasoning
		}
		sb.WriteString(line + "\n")
	}
	sb.WriteString("**注意**: 上述操作已由系统自动执行。请在你的分析中考虑这些操作的影响，避免重复操作。\n")
	return sb.String()
}
