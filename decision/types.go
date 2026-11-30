package decision

import (
	"nofx/logger"
	"nofx/market"
	"nofx/mcp"
	"time"
)

// AICaller 抽象 AI 调用接口，解耦 decision 与 mcp 的直接依赖。
// *mcp.Client 实现此接口。
type AICaller interface {
	CallWithMessages(systemPrompt, userPrompt string) (string, error)
	CallWithMessagesDetailed(systemPrompt, userPrompt string) (*mcp.CallResult, error)
}

// PositionInfo 持仓信息
type PositionInfo struct {
	Symbol           string  `json:"symbol"`
	Side             string  `json:"side"` // "long" or "short"
	EntryPrice       float64 `json:"entry_price"`
	MarkPrice        float64 `json:"mark_price"`
	Quantity         float64 `json:"quantity"`
	Leverage         int     `json:"leverage"`
	UnrealizedPnL    float64 `json:"unrealized_pnl"`
	UnrealizedPnLPct float64 `json:"unrealized_pnl_pct"`
	LiquidationPrice float64 `json:"liquidation_price"`
	MarginUsed       float64 `json:"margin_used"`
	UpdateTime       int64   `json:"update_time"` // 持仓更新时间戳（毫秒）

	// 入场论据（从 TradeMemory 注入，用于 prompt 构建，不序列化到日志）
	EntryReasoning  string  `json:"-"`
	EntryStopLoss   float64 `json:"-"`
	EntryTakeProfit float64 `json:"-"`
	EntryConfidence int     `json:"-"`
}

// AccountInfo 账户信息
type AccountInfo struct {
	TotalEquity         float64 `json:"total_equity"`           // 账户净值
	AvailableBalance    float64 `json:"available_balance"`      // 可用余额
	TotalPnL            float64 `json:"total_pnl"`              // 总盈亏
	TotalPnLPct         float64 `json:"total_pnl_pct"`          // 总盈亏百分比
	MarginUsed          float64 `json:"margin_used"`            // 已用保证金
	MarginUsedPct       float64 `json:"margin_used_pct"`        // 保证金使用率
	PositionCount       int     `json:"position_count"`         // 持仓数量
	PeakEquity          float64 `json:"peak_equity"`            // 全局历史最高净值
	DrawdownFromPeakPct float64 `json:"drawdown_from_peak_pct"` // 当前回撤百分比（负数）
}

// CandidateCoin 候选币种（来自币种池）
type CandidateCoin struct {
	Symbol  string   `json:"symbol"`
	Sources []string `json:"sources"` // 来源: "ai500" 和/或 "oi_top"
}

// ShortTermWatchItem 是 StrategyV 专用的轻量 watchlist 项。
// 它保存“待确认 setup”的结构化状态，而不是只保存上一轮 symbol。
// 状态由每个 trader.AutoTrader 实例独立持有，避免影响 StrategyA/B 或其他 trader。
type ShortTermWatchItem struct {
	Symbol                string  `json:"symbol"`
	SideBias              string  `json:"side_bias,omitempty"` // long / short / neutral
	SetupType             string  `json:"setup_type,omitempty"`
	FirstSeenCycle        int     `json:"first_seen_cycle,omitempty"`
	LastSeenCycle         int     `json:"last_seen_cycle,omitempty"`
	ExpiresAfterCycle     int     `json:"expires_after_cycle,omitempty"`
	TriggerCondition      string  `json:"trigger_condition,omitempty"`
	InvalidationCondition string  `json:"invalidation_condition,omitempty"`
	TriggerPrice          float64 `json:"trigger_price,omitempty"`
	InvalidationPrice     float64 `json:"invalidation_price,omitempty"`
	SuggestedStopLoss     float64 `json:"suggested_stop_loss,omitempty"`
	SuggestedTakeProfit   float64 `json:"suggested_take_profit,omitempty"`
	LastReasoning         string  `json:"last_reasoning,omitempty"`
	Priority              int     `json:"priority,omitempty"`
	Source                string  `json:"source,omitempty"` // llm_wait / rejected_open_rr / heavy_candidate / position_review
}

// OITopData 持仓量增长Top数据（用于AI决策参考）
type OITopData struct {
	Rank              int     // OI Top排名
	OIDeltaPercent    float64 // 持仓量变化百分比（1小时）
	OIDeltaValue      float64 // 持仓量变化价值
	PriceDeltaPercent float64 // 价格变化百分比
	NetLong           float64 // 净多仓
	NetShort          float64 // 净空仓
}

// StopLossDistanceConfig 止损最小距离配置（从 config 层传入）
// 最终 minDist = max(minPct * price, atrMult * ATR14, volMult * price * volatilityPct)
type StopLossDistanceConfig struct {
	MajorMinPct  float64 // BTC/ETH 百分比底线（小数形式，如 0.0015 = 0.15%）
	MajorATRMult float64 // BTC/ETH ATR14倍数
	MajorVolMult float64 // BTC/ETH 波动率倍数
	AltMinPct    float64 // 山寨币百分比底线（小数形式，如 0.0035 = 0.35%）
	AltATRMult   float64 // 山寨币 ATR14倍数
	AltVolMult   float64 // 山寨币波动率倍数
}

// DefaultStopLossDistanceConfig 返回默认的止损最小距离配置（已放宽）
func DefaultStopLossDistanceConfig() StopLossDistanceConfig {
	return StopLossDistanceConfig{
		MajorMinPct:  0.0015, // 0.15%（原0.25%）
		MajorATRMult: 0.3,    // 原0.5
		MajorVolMult: 0.3,    // 原0.5
		AltMinPct:    0.0035, // 0.35%（原0.60%）
		AltATRMult:   0.6,    // 原1.0
		AltVolMult:   0.5,    // 原0.7
	}
}

// LeverageClipConfig 杠杆裁剪配置（decision 层使用，避免依赖 config 包）。
type LeverageClipConfig struct {
	Enabled   bool `json:"enabled"`
	ClipToMax bool `json:"clip_to_max"`
}

// MarginValidationConfig 开仓前保证金预检配置（decision 层使用，避免依赖 config 包）。
type MarginValidationConfig struct {
	Enabled                  bool    `json:"enabled"`
	AvailableBalanceUsagePct float64 `json:"available_balance_usage_pct"`
	FeeBufferPct             float64 `json:"fee_buffer_pct"`
}

// AutoTakeProfitConfig 自动止盈配置
// 净ROI = 价格变动% × 杠杆 - round-trip成本%
type AutoTakeProfitConfig struct {
	Stage0Threshold      float64               `json:"stage0_threshold"`        // Stage0 触发净ROI%（默认10.0）
	Stage0ClosePct       float64               `json:"stage0_close_pct"`        // Stage0 平仓比例%（默认35）
	Stage1Threshold      float64               `json:"stage1_threshold"`        // Stage1 触发净ROI%（默认15.0）
	Stage1ClosePct       float64               `json:"stage1_close_pct"`        // Stage1 平仓比例%（默认35）
	FullCloseThreshold   float64               `json:"full_close_threshold"`    // 全部平仓净ROI%（默认22.0）
	CooldownMinutes      int                   `json:"cooldown_minutes"`        // 同一持仓两次止盈间隔（默认30分钟）
	BreakevenEnabled     bool                  `json:"breakeven_enabled"`       // TP1 后为剩余仓位设置整笔交易级 breakeven
	BreakevenFloorUSDT   float64               `json:"breakeven_floor_usdt"`    // breakeven 希望锁定的整笔交易最低净收益
	TrailingEnabled      bool                  `json:"trailing_enabled"`        // TP2 后启用代码级 trailing
	TrailingDistancePct  float64               `json:"trailing_distance_pct"`   // trailing 与最佳价格的距离（标的价格百分比）
	TrailingMinUpdatePct float64               `json:"trailing_min_update_pct"` // 止损至少改善该价格百分比才更新
	Major                *AutoTakeProfitConfig `json:"major,omitempty"`         // BTC/ETH 专用自动止盈配置；未设置字段继承顶层配置
}

// DefaultAutoTakeProfitConfig 返回默认的自动止盈配置
func DefaultAutoTakeProfitConfig() AutoTakeProfitConfig {
	return AutoTakeProfitConfig{
		Stage0Threshold:      10.0,
		Stage0ClosePct:       35.0,
		Stage1Threshold:      15.0,
		Stage1ClosePct:       35.0,
		FullCloseThreshold:   22.0,
		CooldownMinutes:      30,
		BreakevenEnabled:     false,
		BreakevenFloorUSDT:   0,
		TrailingEnabled:      false,
		TrailingDistancePct:  0.8,
		TrailingMinUpdatePct: 0.15,
	}
}

// Context 交易上下文（传递给AI的完整信息）
type Context struct {
	CurrentTime                      string                      `json:"current_time"`
	RuntimeMinutes                   int                         `json:"runtime_minutes"`
	CallCount                        int                         `json:"call_count"`
	Account                          AccountInfo                 `json:"account"`
	Positions                        []PositionInfo              `json:"positions"`
	CandidateCoins                   []CandidateCoin             `json:"candidate_coins"`
	MarketDataMap                    map[string]*market.Data     `json:"-"` // 不序列化，但内部使用
	OITopDataMap                     map[string]*OITopData       `json:"-"` // OI Top数据映射
	Performance                      interface{}                 `json:"-"` // 历史表现分析（logger.PerformanceAnalysis）
	LifetimePerformance              *logger.PerformanceAnalysis `json:"-"` // display only; never use for risk decisions
	PerformanceReset                 bool                        `json:"-"` // flat after >=240h inactivity
	PerformanceCooldown              PerformanceCooldownState    `json:"-"` // 基于绩效的真实时间冷却状态
	BTCETHLeverage                   int                         `json:"-"` // BTC/ETH杠杆倍数（从配置读取）
	AltcoinLeverage                  int                         `json:"-"` // 山寨币杠杆倍数（从配置读取）
	AltcoinMaxPositionEquityMultiple float64                     `json:"-"` // 山寨币单币名义仓位上限：账户净值倍数（从配置读取）
	LeverageClip                     LeverageClipConfig          `json:"-"` // 杠杆裁剪配置
	MarginValidation                 MarginValidationConfig      `json:"-"` // 保证金预检配置
	PromptStrategy                   PromptStrategy              `json:"-"` // 可插拔策略实现（为空时默认StrategyA）
	AutoState                        *AutoDecisionState          `json:"-"` // 自动决策跨周期状态（由trader层注入）

	// 成本假设（用于风控/自动止盈/校验，不传给LLM）
	AssumedTakerFeeRate float64 `json:"-"` // 例如 0.0004
	AssumedSlippageRate float64 `json:"-"` // 例如 0.0005

	// 是否为纸上交易（StrategyV prompt 仅在 paper 下使用探索性试单措辞）
	PaperTradingMode bool `json:"-"`

	// 当前 trader 的最小净风险回报比（<=0 时使用 DefaultMinRiskReward）
	MinRiskReward                  float64                `json:"-"`
	MinPositionSizeUSD             float64                `json:"-"`
	StrategyAScan                  *StrategyAScanState    `json:"-"`
	DisableStrategyVFlatScanFilter bool                   `json:"-"`
	FlatScan                       *logger.FlatScanResult `json:"-"`
	flatScanDataIncomplete         bool
	PositionsUnconfirmed           bool `json:"-"`

	// 止损最小距离配置（从config层传入，零值时使用默认）
	StopLossDistance StopLossDistanceConfig `json:"-"`

	// 自动止盈配置（从config层传入，零值时使用默认）
	AutoTakeProfit AutoTakeProfitConfig `json:"-"`

	// 近期系统自动操作记录（注入 prompt，供 LLM 学习止盈/止损反馈）
	RecentAutoEvents []AutoEventSummary `json:"-"`
	// 近期完整交易结果（注入 prompt，含平仓来源）
	RecentTrades []logger.TradeOutcome `json:"-"`

	// 扫描周期（分钟），用于 prompt 中动态替换写死的 "3分钟"
	ScanIntervalMin int `json:"-"`
	// 最低持仓时间（分钟），LLM 平仓前的硬约束（0=不限制）
	MinHoldMinutes int `json:"-"`
	// 候选币种 OI 价值过滤门槛（百万USD，0=不过滤）
	MinOIValueMillions float64 `json:"-"`

	// StrategyV 专用轻量 watchlist（per-trader 状态注入，不影响 A/B）
	ShortTermWatchlist []ShortTermWatchItem `json:"-"`

	// 宏观市场数据（best-effort，nil = 获取失败）
	FearGreedIndex  *market.FearGreedData `json:"-"`
	BTCDailySummary *market.DailySummary  `json:"-"`

	// 录制回放专用字段
	EnableRecording bool   `json:"-"` // 是否开启录制
	TraderID        string `json:"-"` // TraderID (用于区分目录)

	// AI 客户端（每个 trader 独立实例，为 nil 时使用全局默认）
	AI AICaller `json:"-"`
}

// PerformanceCooldownState 是 trader 层计算后注入 prompt/执行层的绩效冷却快照。
// 冷却不是由 LLM 通过自然语言自行计数，而是由代码按时间和决策周期维护。
type PerformanceCooldownState struct {
	Active            bool      `json:"active"`
	EverTriggered     bool      `json:"ever_triggered"`
	TriggeredAt       time.Time `json:"triggered_at,omitempty"`
	ReleaseAt         time.Time `json:"release_at,omitempty"`
	TriggerCycle      int       `json:"trigger_cycle,omitempty"`
	WaitCycles        int       `json:"wait_cycles,omitempty"`
	WaitMinutes       int       `json:"wait_minutes,omitempty"`
	CooldownMinutes   int       `json:"cooldown_minutes,omitempty"`
	LastTriggerReason string    `json:"last_trigger_reason,omitempty"`
}

// AutoEventSummary 近期系统自动操作摘要（注入 prompt，供 LLM 学习）
type AutoEventSummary struct {
	Time      string  // 触发时间 (HH:MM)
	Symbol    string  // 币种
	Action    string  // partial_close / close_long / close_short
	Source    string  // auto_stop_loss / auto_take_profit
	Reasoning string  // 触发原因
	ClosePct  float64 // 平仓比例（0 表示全平）
	Price     float64 // 执行价格
}

// AutoDecisionState 自动决策跨周期状态（用于TP档位只触发一次、冷却等）
// 注意：该状态由 trader 层持有并注入 Context，decision 层只读取/使用。
type AutoDecisionState struct {
	TP map[string]*AutoTPState `json:"-"` // key: symbol_side
}

// AutoTPState 单个持仓的自动止盈状态
type AutoTPState struct {
	Stage                   int     `json:"-"` // 0=未触发, 1=已触发TP1, 2=已触发TP2
	LastActionTimeMs        int64   `json:"-"` // 上次自动止盈动作时间（毫秒）
	BaselineEntry           float64 `json:"-"` // 基准入场价（用于检测加仓/均价变化）
	BaselineQty             float64 `json:"-"` // 基准数量（用于检测加仓）
	InitialStop             float64 `json:"-"` // 开仓时初始止损，用于恢复和风险阶段管理
	CurrentStop             float64 `json:"-"` // 当前已知保护止损
	CurrentTakeProfit       float64 `json:"-"` // 当前已知止盈价
	BestPrice               float64 `json:"-"` // 多单最高价/空单最低价
	RealizedNetPnL          float64 `json:"-"` // 本进程已记录的部分平仓估算净收益
	TrailingActive          bool    `json:"-"` // TP2 后是否已经进入 trailing 阶段
	LastStopUpdateTimeMs    int64   `json:"-"` // 上次代码级 trailing 更新交易所止损的时间（20s 节流）
	LastLLMStopUpdateTimeMs int64   `json:"-"` // 上次 AI/LLM update_stop_loss 的时间（15min 冷却）
}

// Decision AI的交易决策
type Decision struct {
	Symbol           string  `json:"symbol"`
	Action           string  `json:"action"` // 支持 "update_stop_loss", "partial_close" 等
	Leverage         int     `json:"leverage,omitempty"`
	OriginalLeverage int     `json:"original_leverage,omitempty"`
	PositionSizeUSD  float64 `json:"position_size_usd,omitempty"`
	StopLoss         float64 `json:"stop_loss,omitempty"`
	TakeProfit       float64 `json:"take_profit,omitempty"`

	NewStopLoss     float64 `json:"new_stop_loss,omitempty"`    // 用于 update_stop_loss
	NewTakeProfit   float64 `json:"new_take_profit,omitempty"`  // 用于 update_take_profit
	ClosePercentage float64 `json:"close_percentage,omitempty"` // 用于 partial_close (0-100)

	Confidence int     `json:"confidence,omitempty"`
	RiskUSD    float64 `json:"risk_usd,omitempty"`
	Reasoning  string  `json:"reasoning"`

	// StrategyV watchlist update fields.
	// For wait decisions, the LLM may set watchlist_action=add|keep|remove.
	WatchlistAction       string  `json:"watchlist_action,omitempty"`
	SetupType             string  `json:"setup_type,omitempty"`
	SideBias              string  `json:"side_bias,omitempty"`
	TriggerCondition      string  `json:"trigger_condition,omitempty"`
	InvalidationCondition string  `json:"invalidation_condition,omitempty"`
	TriggerPrice          float64 `json:"trigger_price,omitempty"`
	InvalidationPrice     float64 `json:"invalidation_price,omitempty"`
	SuggestedStopLoss     float64 `json:"suggested_stop_loss,omitempty"`
	SuggestedTakeProfit   float64 `json:"suggested_take_profit,omitempty"`
	WatchPriority         int     `json:"watch_priority,omitempty"`

	// 决策来源标记: "llm" = LLM生成, "auto_stop_loss" = 自动止损, "auto_take_profit" = 自动止盈
	DecisionSource        string                         `json:"decision_source,omitempty"`
	TargetMetrics         *market.ShortTermTargetMetrics `json:"target_metrics,omitempty"`
	RealtimeTargetMetrics *market.ShortTermTargetMetrics `json:"realtime_target_metrics,omitempty"`
	// ValidationError is internal validation state; invalid actions are logged and skipped.
	ValidationError  string `json:"-"`
	ExpectedStage    int    `json:"-"` // 自动仓位动作生成时预期的阶段，用于并发幂等校验
	HasExpectedStage bool   `json:"-"`
}

// FullDecision AI的完整决策（包含思维链）
type FullDecision struct {
	UserPrompt      string          `json:"user_prompt"` // 发送给AI的输入prompt
	CoTTrace        string          `json:"cot_trace"`   // 思维链分析（AI输出）
	Decisions       []Decision      `json:"decisions"`   // 具体决策列表
	Timestamp       time.Time       `json:"timestamp"`
	LLMCostUSDT     float64         `json:"llm_cost_usdt,omitempty"` // 本次 LLM 调用费用（USDT）
	LLMUsage        *mcp.TokenUsage `json:"llm_usage,omitempty"`     // 本次 LLM token 用量
	LLMModel        string          `json:"llm_model,omitempty"`
	LLMResponseID   string          `json:"llm_response_id,omitempty"`
	LLMFinishReason string          `json:"llm_finish_reason,omitempty"`
	RawAIResponse   string          `json:"raw_ai_response,omitempty"`
}

// PromptStrategy 可插拔策略接口
type PromptStrategy interface {
	Name() string
	BuildSystemPrompt(ctx *Context) string
	BuildUserPrompt(ctx *Context) string

	// LLM前的硬约束条件或自动决策
	GenerateAutoDecisions(ctx *Context) []Decision

	// LLM后的硬约束条件
	ExtraValidate(d *Decision, ctx *Context) error
}
