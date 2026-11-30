package logger

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"math"
	"nofx/market"
	"nofx/mcp"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DecisionRecord 决策记录
type DecisionRecord struct {
	StrategyAFlatScan *FlatScanResult    `json:"strategy_a_flat_scan,omitempty"`
	StrategyVFlatScan *FlatScanResult    `json:"strategy_v_flat_scan,omitempty"`
	Timestamp         time.Time          `json:"timestamp"`       // 决策时间
	CycleNumber       int                `json:"cycle_number"`    // 周期编号
	InputPrompt       string             `json:"input_prompt"`    // 发送给AI的输入prompt
	CoTTrace          string             `json:"cot_trace"`       // AI思维链（输出）
	DecisionJSON      string             `json:"decision_json"`   // 决策JSON
	AccountState      AccountSnapshot    `json:"account_state"`   // 账户状态快照
	Positions         []PositionSnapshot `json:"positions"`       // 持仓快照
	CandidateCoins    []string           `json:"candidate_coins"` // 候选币种列表
	Decisions         []DecisionAction   `json:"decisions"`       // 执行的决策
	ExecutionLog      []string           `json:"execution_log"`   // 执行日志
	Success           bool               `json:"success"`         // 是否成功
	ErrorMessage      string             `json:"error_message"`   // 错误信息（如果有）
	LLMModel          string             `json:"llm_model,omitempty"`
	LLMResponseID     string             `json:"llm_response_id,omitempty"`
	LLMFinishReason   string             `json:"llm_finish_reason,omitempty"`
	LLMUsage          *mcp.TokenUsage    `json:"llm_usage,omitempty"`
	RawAIResponse     string             `json:"raw_ai_response,omitempty"`
}

// AccountSnapshot 账户状态快照
type AccountSnapshot struct {
	TotalBalance          float64 `json:"total_balance"`
	AvailableBalance      float64 `json:"available_balance"`
	TotalUnrealizedProfit float64 `json:"total_unrealized_profit"`
	PositionCount         int     `json:"position_count"`
	MarginUsedPct         float64 `json:"margin_used_pct"`
}

// PositionSnapshot 持仓快照
type PositionSnapshot struct {
	Symbol           string  `json:"symbol"`
	Side             string  `json:"side"`
	PositionAmt      float64 `json:"position_amt"`
	EntryPrice       float64 `json:"entry_price"`
	MarkPrice        float64 `json:"mark_price"`
	UnrealizedProfit float64 `json:"unrealized_profit"`
	Leverage         float64 `json:"leverage"`
	LiquidationPrice float64 `json:"liquidation_price"`
}

// DecisionAction 决策动作
type DecisionAction struct {
	ExecutionTargetMetrics *market.ShortTermTargetMetrics `json:"execution_target_metrics,omitempty"`
	Action                 string                         `json:"action"`                    // open_long, open_short, close_long, close_short, update_stop_loss, update_take_profit, partial_close
	Symbol                 string                         `json:"symbol"`                    // 币种
	DecisionSource         string                         `json:"decision_source,omitempty"` // 决策来源: llm/auto_stop_loss/auto_take_profit/...
	Reasoning              string                         `json:"reasoning,omitempty"`       // 决策理由（自动止盈/止损时包含触发条件）
	Quantity               float64                        `json:"quantity"`                  // 数量
	Leverage               int                            `json:"leverage"`                  // 杠杆（开仓时）
	Price                  float64                        `json:"price"`                     // 执行价格
	OrderID                int64                          `json:"order_id"`                  // 订单ID
	Timestamp              time.Time                      `json:"timestamp"`                 // 执行时间
	Success                bool                           `json:"success"`                   // 是否成功
	Error                  string                         `json:"error"`                     // 错误信息
}

type FlatScanResult struct {
	Skipped bool     `json:"skipped"`
	Reason  string   `json:"reason"`
	Checked int      `json:"checked_symbols"`
	Matches []string `json:"matches,omitempty"`
}

// DecisionLogger 决策日志记录器
type DecisionLogger struct {
	logDir      string
	cycleNumber int
	statsCache  *TradeStatsCache
	chart       *chartIndex
}

// NewDecisionLogger 创建决策日志记录器
// 自动从已有日志文件中恢复 cycleNumber，实现重启接续
func NewDecisionLogger(logDir string) *DecisionLogger {
	if logDir == "" {
		logDir = "decision_logs"
	}

	// 确保日志目录存在
	if err := os.MkdirAll(logDir, 0755); err != nil {
		fmt.Printf("⚠ 创建日志目录失败: %v\n", err)
	}

	maxCycle := scanMaxCycleNumber(logDir)
	if maxCycle > 0 {
		fmt.Printf("🔄 从已有日志恢复，当前最大周期编号: %d\n", maxCycle)
	}

	dl := &DecisionLogger{
		logDir:      logDir,
		cycleNumber: maxCycle,
	}

	dl.statsCache = NewTradeStatsCache(logDir)
	// 启动时增量补算：从 statsCache.LastProcessedCycle 之后的记录
	if dl.statsCache.GetLastProcessedCycle() < maxCycle {
		dl.rebuildStatsCache()
	}

	dl.chart = newChartIndex(logDir)
	go func() {
		if err := dl.chart.rebuild(); err != nil {
			fmt.Printf("⚠ Chart index backfill unavailable: %v\n", err)
		}
	}()
	return dl
}

// GetCycleNumber 返回当前 cycleNumber（供外部同步 callCount 等）
func (l *DecisionLogger) GetCycleNumber() int {
	return l.cycleNumber
}

var cycleNumberRe = regexp.MustCompile(`_cycle(\d+)\.json$`)

// scanMaxCycleNumber 扫描目录中已有日志文件，返回最大的 cycle 编号
func scanMaxCycleNumber(logDir string) int {
	files, err := ioutil.ReadDir(logDir)
	if err != nil {
		return 0
	}
	maxCycle := 0
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		if m := cycleNumberRe.FindStringSubmatch(f.Name()); len(m) == 2 {
			if n, err := strconv.Atoi(m[1]); err == nil && n > maxCycle {
				maxCycle = n
			}
		}
	}
	return maxCycle
}

// ArchiveLogs 将当前目录中的所有日志文件归档到带时间戳的子目录
func ArchiveLogs(logDir string) error {
	files, err := ioutil.ReadDir(logDir)
	if err != nil {
		return nil // 目录不存在或为空，无需归档
	}

	hasLogs := false
	for _, f := range files {
		if !f.IsDir() && strings.HasPrefix(f.Name(), "decision_") && strings.HasSuffix(f.Name(), ".json") {
			hasLogs = true
			break
		}
	}
	if !hasLogs {
		return nil
	}

	archiveDir := filepath.Join(logDir, fmt.Sprintf("archived_%s", time.Now().Format("20060102_150405")))
	if err := os.MkdirAll(archiveDir, 0755); err != nil {
		return fmt.Errorf("创建归档目录失败: %w", err)
	}

	count := 0
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		if !strings.HasPrefix(f.Name(), "decision_") || !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		src := filepath.Join(logDir, f.Name())
		dst := filepath.Join(archiveDir, f.Name())
		if err := os.Rename(src, dst); err != nil {
			fmt.Printf("⚠ 归档文件失败 %s: %v\n", f.Name(), err)
			continue
		}
		count++
	}

	// The chart index is derived from the active logs. Rebuild it from the
	// remaining files on next startup; archived cycles must never leak into a
	// fresh run that reuses cycle numbers.
	if count > 0 {
		if err := os.RemoveAll(filepath.Join(logDir, "chart_index")); err != nil {
			return fmt.Errorf("删除旧图表索引失败: %w", err)
		}
	}
	fmt.Printf("📦 已归档 %d 个日志文件到 %s\n", count, archiveDir)
	return nil
}

// LogDecision 记录决策
func (l *DecisionLogger) LogDecision(record *DecisionRecord) error {
	l.cycleNumber++
	record.CycleNumber = l.cycleNumber
	record.Timestamp = time.Now()

	// 生成文件名：decision_YYYYMMDD_HHMMSS_cycleN.json
	filename := fmt.Sprintf("decision_%s_cycle%d.json",
		record.Timestamp.Format("20060102_150405"),
		record.CycleNumber)

	filepath := filepath.Join(l.logDir, filename)

	// 序列化为JSON（带缩进，方便阅读）
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化决策记录失败: %w", err)
	}

	// 写入文件
	if err := ioutil.WriteFile(filepath, data, 0644); err != nil {
		return fmt.Errorf("写入决策记录失败: %w", err)
	}

	fmt.Printf("📝 决策记录已保存: %s\n", filename)

	// The full decision is authoritative; derivative failures never fail trading.
	if l.chart != nil {
		p := chartPointFromDecision(record, filename)
		if err := l.chart.appendPoint(p); err != nil {
			fmt.Printf("⚠ Chart index append failed (will reconcile on restart): %v\n", err)
		}
	}

	// 增量更新统计缓存
	if l.statsCache != nil {
		l.statsCache.ProcessRecords([]*DecisionRecord{record})
		if err := l.statsCache.Save(); err != nil {
			fmt.Printf("⚠ 保存统计缓存失败: %v\n", err)
		}
	}

	return nil
}

// GetTradeStatsCache 返回交易统计缓存
func (l *DecisionLogger) GetTradeStatsCache() *TradeStatsCache {
	return l.statsCache
}

// rebuildStatsCache 从磁盘日志增量补算统计
func (l *DecisionLogger) rebuildStatsCache() {
	lastCycle := l.statsCache.GetLastProcessedCycle()
	fmt.Printf("🔄 补算交易统计缓存（从 cycle %d 开始）...\n", lastCycle+1)

	files, err := os.ReadDir(l.logDir)
	if err != nil {
		fmt.Printf("⚠ 读取日志用于统计补算失败: %v\n", err)
		return
	}

	// Numeric cycle order, one narrow raw decode at a time; never retain prompts.
	sort.Slice(files, func(i, j int) bool {
		return chartSourceCycle(files[i].Name()) < chartSourceCycle(files[j].Name())
	})
	count := 0
	for _, file := range files {
		if !file.Type().IsRegular() || !chartFilename.MatchString(file.Name()) || chartSourceCycle(file.Name()) <= lastCycle {
			continue
		}
		p, err := readChartRaw(l.logDir, file.Name())
		if err != nil {
			continue
		}
		r := &DecisionRecord{Timestamp: p.Timestamp, CycleNumber: p.CycleNumber}
		for _, a := range p.Actions {
			r.Decisions = append(r.Decisions, DecisionAction{Action: a.Action, Symbol: a.Symbol, DecisionSource: a.DecisionSource, Quantity: a.Quantity, Leverage: a.Leverage, Price: a.Price, OrderID: a.OrderID, Timestamp: a.Timestamp, Success: a.Success})
		}
		l.statsCache.ProcessRecords([]*DecisionRecord{r})
		count++
	}
	if err := l.statsCache.Save(); err != nil {
		fmt.Printf("⚠ 保存统计缓存失败: %v\n", err)
	}
	fmt.Printf("✅ 统计缓存已更新，处理了 %d 条新记录\n", count)
}

// GetLatestRecords 获取最近N条记录（按时间正序：从旧到新）
func (l *DecisionLogger) GetLatestRecords(n int) ([]*DecisionRecord, error) {
	files, err := ioutil.ReadDir(l.logDir)
	if err != nil {
		return nil, fmt.Errorf("读取日志目录失败: %w", err)
	}

	// 先按修改时间倒序收集（最新的在前）
	var records []*DecisionRecord
	count := 0
	for i := len(files) - 1; i >= 0 && count < n; i-- {
		file := files[i]
		if file.IsDir() {
			continue
		}

		name := file.Name()
		// 只处理形如 decision_YYYYMMDD_HHMMSS_cycleN.json 的决策日志文件
		if !strings.HasPrefix(name, "decision_") || !strings.HasSuffix(name, ".json") || !strings.Contains(name, "_cycle") {
			continue
		}

		filepath := filepath.Join(l.logDir, name)
		data, err := ioutil.ReadFile(filepath)
		if err != nil {
			continue
		}

		var record DecisionRecord
		if err := json.Unmarshal(data, &record); err != nil {
			continue
		}

		records = append(records, &record)
		count++
	}

	// 反转数组，让时间从旧到新排列（用于图表显示）
	for i, j := 0, len(records)-1; i < j; i, j = i+1, j-1 {
		records[i], records[j] = records[j], records[i]
	}

	return records, nil
}

// GetRecordByDate 获取指定日期的所有记录
func (l *DecisionLogger) GetRecordByDate(date time.Time) ([]*DecisionRecord, error) {
	dateStr := date.Format("20060102")
	pattern := filepath.Join(l.logDir, fmt.Sprintf("decision_%s_*.json", dateStr))

	files, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("查找日志文件失败: %w", err)
	}

	var records []*DecisionRecord
	for _, filepath := range files {
		data, err := ioutil.ReadFile(filepath)
		if err != nil {
			continue
		}

		var record DecisionRecord
		if err := json.Unmarshal(data, &record); err != nil {
			continue
		}

		records = append(records, &record)
	}

	return records, nil
}

// CleanOldRecords 清理N天前的旧记录
func (l *DecisionLogger) CleanOldRecords(days int) error {
	cutoffTime := time.Now().AddDate(0, 0, -days)

	files, err := ioutil.ReadDir(l.logDir)
	if err != nil {
		return fmt.Errorf("读取日志目录失败: %w", err)
	}

	removedCount := 0
	for _, file := range files {
		if file.IsDir() {
			continue
		}

		if file.ModTime().Before(cutoffTime) {
			filepath := filepath.Join(l.logDir, file.Name())
			if err := os.Remove(filepath); err != nil {
				fmt.Printf("⚠ 删除旧记录失败 %s: %v\n", file.Name(), err)
				continue
			}
			removedCount++
		}
	}

	if removedCount > 0 {
		fmt.Printf("🗑️ 已清理 %d 条旧记录（%d天前）\n", removedCount, days)
	}

	return nil
}

// GetStatistics 获取统计信息
func (l *DecisionLogger) GetStatistics() (*Statistics, error) {
	files, err := ioutil.ReadDir(l.logDir)
	if err != nil {
		return nil, fmt.Errorf("读取日志目录失败: %w", err)
	}

	stats := &Statistics{}

	for _, file := range files {
		if file.IsDir() {
			continue
		}

		filepath := filepath.Join(l.logDir, file.Name())
		data, err := ioutil.ReadFile(filepath)
		if err != nil {
			continue
		}

		var record DecisionRecord
		if err := json.Unmarshal(data, &record); err != nil {
			continue
		}

		stats.TotalCycles++

		for _, action := range record.Decisions {
			if action.Success {
				switch action.Action {
				case "open_long", "open_short":
					stats.TotalOpenPositions++
				case "close_long", "close_short":
					stats.TotalClosePositions++
				}
			}
		}

		if record.Success {
			stats.SuccessfulCycles++
		} else {
			stats.FailedCycles++
		}
	}

	return stats, nil
}

// Statistics 统计信息
type Statistics struct {
	TotalCycles         int `json:"total_cycles"`
	SuccessfulCycles    int `json:"successful_cycles"`
	FailedCycles        int `json:"failed_cycles"`
	TotalOpenPositions  int `json:"total_open_positions"`
	TotalClosePositions int `json:"total_close_positions"`
}

// TradeOutcome 单笔交易结果
type TradeOutcome struct {
	Symbol      string    `json:"symbol"`        // 币种
	Side        string    `json:"side"`          // long/short
	OpenPrice   float64   `json:"open_price"`    // 开仓价
	ClosePrice  float64   `json:"close_price"`   // 平仓价
	PnL         float64   `json:"pn_l"`          // 盈亏（USDT）
	PnLPct      float64   `json:"pn_l_pct"`      // 盈亏百分比
	Duration    string    `json:"duration"`      // 持仓时长
	OpenTime    time.Time `json:"open_time"`     // 开仓时间
	CloseTime   time.Time `json:"close_time"`    // 平仓时间
	WasStopLoss bool      `json:"was_stop_loss"` // 是否止损（auto_stop_loss 触发）
	CloseSource string    `json:"close_source"`  // 平仓来源: llm/auto_stop_loss/auto_take_profit
}

// PerformanceAnalysis 交易表现分析
type PerformanceAnalysis struct {
	TotalTrades   int     `json:"total_trades"`   // 总交易数
	WinningTrades int     `json:"winning_trades"` // 盈利交易数
	LosingTrades  int     `json:"losing_trades"`  // 亏损交易数
	WinRate       float64 `json:"win_rate"`       // 胜率
	AvgWin        float64 `json:"avg_win"`        // 平均盈利
	AvgLoss       float64 `json:"avg_loss"`       // 平均亏损
	ProfitFactor  float64 `json:"profit_factor"`  // 盈亏比
	SharpeRatio   float64 `json:"sharpe_ratio"`   // 夏普比率（风险调整后收益）

	// 连续亏损统计（基于最近 lookbackCycles 内完成的交易）
	CurrentLosingStreak int `json:"current_losing_streak"` // 当前连续亏损笔数
	MaxLosingStreak     int `json:"max_losing_streak"`     // 最大连续亏损笔数

	RecentTrades []TradeOutcome                `json:"recent_trades"` // 最近N笔交易
	SymbolStats  map[string]*SymbolPerformance `json:"symbol_stats"`  // 各币种表现
	BestSymbol   string                        `json:"best_symbol"`   // 表现最好的币种
	WorstSymbol  string                        `json:"worst_symbol"`  // 表现最差的币种
}

// SymbolPerformance 币种表现统计
type SymbolPerformance struct {
	Symbol        string  `json:"symbol"`         // 币种
	TotalTrades   int     `json:"total_trades"`   // 交易次数
	WinningTrades int     `json:"winning_trades"` // 盈利次数
	LosingTrades  int     `json:"losing_trades"`  // 亏损次数
	WinRate       float64 `json:"win_rate"`       // 胜率
	TotalPnL      float64 `json:"total_pn_l"`     // 总盈亏
	AvgPnL        float64 `json:"avg_pn_l"`       // 平均盈亏
}

// AnalyzePerformance 分析最近N个周期的交易表现
// tradeLimit: 返回 recent_trades 的最大条数（<=0 表示不限制）
func (l *DecisionLogger) AnalyzePerformance(lookbackCycles int, tradeLimit int) (*PerformanceAnalysis, error) {
	records, err := l.GetLatestRecords(lookbackCycles)
	if err != nil {
		return nil, fmt.Errorf("读取历史记录失败: %w", err)
	}

	if len(records) == 0 {
		return &PerformanceAnalysis{
			RecentTrades: []TradeOutcome{},
			SymbolStats:  make(map[string]*SymbolPerformance),
		}, nil
	}

	analysis := &PerformanceAnalysis{
		RecentTrades: []TradeOutcome{},
		SymbolStats:  make(map[string]*SymbolPerformance),
	}

	// 连续亏损统计
	currentLosingStreak := 0
	maxLosingStreak := 0

	// 追踪持仓状态：symbol_side -> {side, openPrice, openTime, quantity, leverage}
	openPositions := make(map[string]map[string]interface{})

	// 遍历所有记录
	for _, record := range records {
		for _, action := range record.Decisions {
			if !action.Success {
				continue
			}

			symbol := action.Symbol
			side := ""
			if action.Action == "open_long" || action.Action == "close_long" {
				side = "long"
			} else if action.Action == "open_short" || action.Action == "close_short" {
				side = "short"
			}
			posKey := symbol + "_" + side // 使用symbol_side作为key，区分多空持仓

			switch action.Action {
			case "open_long", "open_short":
				// 记录开仓（包括数量）
				openPositions[posKey] = map[string]interface{}{
					"side":      side,
					"openPrice": action.Price,
					"openTime":  action.Timestamp,
					"quantity":  action.Quantity,
				}

			case "close_long", "close_short":
				// 查找对应的开仓记录
				if openPos, exists := openPositions[posKey]; exists {
					openPrice := openPos["openPrice"].(float64)
					openTime := openPos["openTime"].(time.Time)
					side := openPos["side"].(string)
					quantity := openPos["quantity"].(float64)

					pnlPct := 0.0
					if side == "long" {
						pnlPct = ((action.Price - openPrice) / openPrice) * 100
					} else {
						pnlPct = ((openPrice - action.Price) / openPrice) * 100
					}

					pnl := 0.0
					if side == "long" {
						pnl = (action.Price - openPrice) * quantity
					} else {
						pnl = (openPrice - action.Price) * quantity
					}

					closeSource := action.DecisionSource
					if closeSource == "" {
						closeSource = "llm"
					}

					outcome := TradeOutcome{
						Symbol:      symbol,
						Side:        side,
						OpenPrice:   openPrice,
						ClosePrice:  action.Price,
						PnL:         pnl,
						PnLPct:      pnlPct,
						Duration:    action.Timestamp.Sub(openTime).String(),
						OpenTime:    openTime,
						CloseTime:   action.Timestamp,
						WasStopLoss: closeSource == "auto_stop_loss",
						CloseSource: closeSource,
					}

					analysis.RecentTrades = append(analysis.RecentTrades, outcome)
					analysis.TotalTrades++

					// 更新连续亏损统计
					if pnl < 0 {
						currentLosingStreak++
						if currentLosingStreak > maxLosingStreak {
							maxLosingStreak = currentLosingStreak
						}
					} else if pnl > 0 {
						// 盈利交易会打断亏损连击
						currentLosingStreak = 0
					}
					// 持平 (pnl == 0) 的情况既不增加也不清空连败，可以根据需要调整逻辑

					if pnl > 0 {
						analysis.WinningTrades++
						analysis.AvgWin += pnl
					} else {
						analysis.LosingTrades++
						analysis.AvgLoss += pnl
					}

					// 更新币种统计
					if _, exists := analysis.SymbolStats[symbol]; !exists {
						analysis.SymbolStats[symbol] = &SymbolPerformance{
							Symbol: symbol,
						}
					}
					stats := analysis.SymbolStats[symbol]
					stats.TotalTrades++
					stats.TotalPnL += pnl
					if pnl > 0 {
						stats.WinningTrades++
					} else {
						stats.LosingTrades++
					}

					// 移除已平仓记录
					delete(openPositions, posKey)
				}
			}
		}
	}

	// 计算统计指标
	if analysis.TotalTrades > 0 {
		analysis.WinRate = (float64(analysis.WinningTrades) / float64(analysis.TotalTrades))

		// 计算总盈利和总亏损
		totalWinAmount := analysis.AvgWin   // 当前是累加的总和
		totalLossAmount := analysis.AvgLoss // 当前是累加的总和（负数）

		if analysis.WinningTrades > 0 {
			analysis.AvgWin /= float64(analysis.WinningTrades)
		}
		if analysis.LosingTrades > 0 {
			analysis.AvgLoss /= float64(analysis.LosingTrades)
		}

		// Profit Factor = 总盈利 / 总亏损（绝对值）
		// 注意：totalLossAmount 是负数，所以取负号得到绝对值
		if totalLossAmount != 0 {
			analysis.ProfitFactor = totalWinAmount / (-totalLossAmount)
		}
	}

	// 计算各币种胜率和平均盈亏
	bestPnL := -999999.0
	worstPnL := 999999.0
	for symbol, stats := range analysis.SymbolStats {
		if stats.TotalTrades > 0 {
			stats.WinRate = (float64(stats.WinningTrades) / float64(stats.TotalTrades)) * 100
			stats.AvgPnL = stats.TotalPnL / float64(stats.TotalTrades)

			if stats.TotalPnL > bestPnL {
				bestPnL = stats.TotalPnL
				analysis.BestSymbol = symbol
			}
			if stats.TotalPnL < worstPnL {
				worstPnL = stats.TotalPnL
				analysis.WorstSymbol = symbol
			}
		}
	}

	// recent_trades：倒序（最新在前），并按 tradeLimit 截断
	if len(analysis.RecentTrades) > 0 {
		// 反转数组，让最新的在前
		for i, j := 0, len(analysis.RecentTrades)-1; i < j; i, j = i+1, j-1 {
			analysis.RecentTrades[i], analysis.RecentTrades[j] = analysis.RecentTrades[j], analysis.RecentTrades[i]
		}

		if tradeLimit > 0 && len(analysis.RecentTrades) > tradeLimit {
			analysis.RecentTrades = analysis.RecentTrades[:tradeLimit]
		}
	}

	// 写入连续亏损统计
	analysis.CurrentLosingStreak = currentLosingStreak
	analysis.MaxLosingStreak = maxLosingStreak

	// 计算夏普比率（需要至少2个数据点）
	analysis.SharpeRatio = l.calculateSharpeRatio(records)

	return analysis, nil
}

// calculateSharpeRatio 计算夏普比率
// 基于账户净值的变化计算风险调整后收益
func (l *DecisionLogger) calculateSharpeRatio(records []*DecisionRecord) float64 {
	if len(records) < 2 {
		return 0.0
	}

	// 提取每个周期的账户净值
	// 注意：TotalBalance字段实际存储的是TotalEquity（账户总净值）
	// TotalUnrealizedProfit字段实际存储的是TotalPnL（相对初始余额的盈亏）
	var equities []float64
	for _, record := range records {
		// 直接使用TotalBalance，因为它已经是完整的账户净值
		equity := record.AccountState.TotalBalance
		if equity > 0 {
			equities = append(equities, equity)
		}
	}

	if len(equities) < 2 {
		return 0.0
	}

	// 计算周期收益率（period returns）
	var returns []float64
	for i := 1; i < len(equities); i++ {
		if equities[i-1] > 0 {
			periodReturn := (equities[i] - equities[i-1]) / equities[i-1]
			returns = append(returns, periodReturn)
		}
	}

	if len(returns) == 0 {
		return 0.0
	}

	// 计算平均收益率
	sumReturns := 0.0
	for _, r := range returns {
		sumReturns += r
	}
	meanReturn := sumReturns / float64(len(returns))

	// 计算收益率标准差
	sumSquaredDiff := 0.0
	for _, r := range returns {
		diff := r - meanReturn
		sumSquaredDiff += diff * diff
	}
	variance := sumSquaredDiff / float64(len(returns))
	stdDev := math.Sqrt(variance)

	// 避免除以零
	if stdDev == 0 {
		if meanReturn > 0 {
			return 999.0 // 无波动的正收益
		} else if meanReturn < 0 {
			return -999.0 // 无波动的负收益
		}
		return 0.0
	}

	// 计算夏普比率（假设无风险利率为0）
	// 注：直接返回周期级别的夏普比率（非年化），正常范围 -2 到 +2
	sharpeRatio := meanReturn / stdDev
	return sharpeRatio
}
