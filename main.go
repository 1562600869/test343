package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Transaction struct {
	Date        time.Time
	Type        string
	Peer        string
	Goods       string
	Direction   string
	Amount      float64
	PaymentMethod string
	Status      string
	TxID        string
	MerchantID  string
	Remark      string
	Category    string
}

type CategoryRule struct {
	Category   string   `json:"category"`
	Keywords   []string `json:"keywords"`
}

type Config struct {
	Rules []CategoryRule `json:"rules"`
}

var timeFormats = []string{
	"2006-01-02 15:04:05",
	"2006/01/02 15:04:05",
	"2006-01-02",
	"2006/01/02",
	"20060102",
}

func parseDate(dateStr string) (time.Time, error) {
	dateStr = strings.TrimSpace(dateStr)
	for _, format := range timeFormats {
		if t, err := time.Parse(format, dateStr); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("无法解析日期: %s", dateStr)
}

func parseAmount(amountStr string) (float64, error) {
	amountStr = strings.TrimSpace(amountStr)
	amountStr = strings.ReplaceAll(amountStr, "¥", "")
	amountStr = strings.ReplaceAll(amountStr, "元", "")
	amountStr = strings.ReplaceAll(amountStr, ",", "")
	return strconv.ParseFloat(amountStr, 64)
}

func detectBankFormat(headers []string) string {
	headerMap := make(map[string]bool)
	for _, h := range headers {
		headerMap[strings.TrimSpace(h)] = true
	}

	hasHeader := func(name string) bool {
		for h := range headerMap {
			if strings.Contains(strings.ToLower(h), strings.ToLower(name)) {
				return true
			}
		}
		return false
	}

	if hasHeader("交易日") && hasHeader("交易金额") && hasHeader("交易摘要") {
		return "cmb"
	}
	if hasHeader("记账日") && hasHeader("交易金额") {
		return "icbc"
	}
	if hasHeader("交易时间") && hasHeader("交易类型") && hasHeader("交易对方") {
		return "alipay"
	}
	if hasHeader("交易时间") && hasHeader("收/支") && hasHeader("当前状态") {
		return "wechat"
	}
	return "general"
}

func parseCSV(filePath string) ([]Transaction, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	if len(records) == 0 {
		return nil, fmt.Errorf("CSV文件为空")
	}

	var headerIdx int
	for i, record := range records {
		if len(record) >= 5 {
			headerStr := strings.Join(record, ",")
			if strings.Contains(headerStr, "交易") || strings.Contains(headerStr, "日期") || strings.Contains(headerStr, "金额") {
				headerIdx = i
				break
			}
		}
	}

	headers := records[headerIdx]
	bankFormat := detectBankFormat(headers)
	fmt.Printf("检测到账单格式: %s\n", bankFormat)

	var transactions []Transaction
	for i := headerIdx + 1; i < len(records); i++ {
		record := records[i]
		if len(record) < 6 {
			continue
		}

		date, err := parseDate(record[0])
		if err != nil {
			continue
		}

		amount, err := parseAmount(record[5])
		if err != nil {
			continue
		}

		peer := ""
		goods := ""
		direction := ""
		paymentMethod := ""
		status := ""
		txID := ""
		merchantID := ""
		remark := ""

		if len(record) > 2 {
			peer = record[2]
		}
		if len(record) > 3 {
			goods = record[3]
		}
		if len(record) > 4 {
			direction = record[4]
		}
		if len(record) > 6 {
			paymentMethod = record[6]
		}
		if len(record) > 7 {
			status = record[7]
		}
		if len(record) > 8 {
			txID = record[8]
		}
		if len(record) > 9 {
			merchantID = record[9]
		}
		if len(record) > 10 {
			remark = record[10]
		}

		tx := Transaction{
			Date:        date,
			Type:        record[1],
			Peer:        peer,
			Goods:       goods,
			Direction:   direction,
			Amount:      amount,
			PaymentMethod: paymentMethod,
			Status:      status,
			TxID:        txID,
			MerchantID:  merchantID,
			Remark:      remark,
		}
		transactions = append(transactions, tx)
	}

	return transactions, nil
}

func loadConfig(configPath string) (*Config, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, err
	}
	return &config, nil
}

func categorizeTransactions(transactions []Transaction, config *Config) []Transaction {
	for i, tx := range transactions {
		for _, rule := range config.Rules {
			text := strings.ToLower(tx.Peer + " " + tx.Goods + " " + tx.Remark)
			for _, keyword := range rule.Keywords {
				if strings.Contains(text, strings.ToLower(keyword)) {
					transactions[i].Category = rule.Category
					break
				}
			}
			if transactions[i].Category != "" {
				break
			}
		}
		if transactions[i].Category == "" {
			transactions[i].Category = "其他"
		}
	}
	return transactions
}

type MonthlyStats struct {
	Month     string
	Income    float64
	Expense   float64
	Balance   float64
	Count     int
}

func calculateMonthlyStats(transactions []Transaction) []MonthlyStats {
	statsMap := make(map[string]*MonthlyStats)
	
	for _, tx := range transactions {
		month := tx.Date.Format("2006-01")
		if _, ok := statsMap[month]; !ok {
			statsMap[month] = &MonthlyStats{Month: month}
		}
		statsMap[month].Count++
		if tx.Direction == "收入" || tx.Direction == "收" {
			statsMap[month].Income += tx.Amount
		} else {
			statsMap[month].Expense += tx.Amount
		}
	}

	var stats []MonthlyStats
	for _, s := range statsMap {
		s.Balance = s.Income - s.Expense
		stats = append(stats, *s)
	}
	
	sort.Slice(stats, func(i, j int) bool {
		return stats[i].Month < stats[j].Month
	})
	return stats
}

type CategoryStats struct {
	Category string
	Amount   float64
	Percent  float64
}

func calculateCategoryStats(transactions []Transaction) []CategoryStats {
	categoryMap := make(map[string]float64)
	total := 0.0

	for _, tx := range transactions {
		if tx.Direction == "支出" || tx.Direction == "支" {
			categoryMap[tx.Category] += tx.Amount
			total += tx.Amount
		}
	}

	var stats []CategoryStats
	for cat, amt := range categoryMap {
		stats = append(stats, CategoryStats{
			Category: cat,
			Amount:   amt,
			Percent:  (amt / total) * 100,
		})
	}

	sort.Slice(stats, func(i, j int) bool {
		return stats[i].Amount > stats[j].Amount
	})
	return stats
}

func generatePieChart(stats []CategoryStats) string {
	var result strings.Builder
	result.WriteString("\n分类支出分布:\n")
	
	maxBarLen := 40

	for _, s := range stats {
		barLen := int(math.Round((s.Percent / 100) * float64(maxBarLen)))
		bar := strings.Repeat("█", barLen)
		result.WriteString(fmt.Sprintf("  %-6s %s %.1f%%\n", s.Category, bar, s.Percent))
	}
	return result.String()
}

func getTop10Expenses(transactions []Transaction) []Transaction {
	var expenses []Transaction
	for _, tx := range transactions {
		if tx.Direction == "支出" || tx.Direction == "支" {
			expenses = append(expenses, tx)
		}
	}

	sort.Slice(expenses, func(i, j int) bool {
		return expenses[i].Amount > expenses[j].Amount
	})

	if len(expenses) > 10 {
		return expenses[:10]
	}
	return expenses
}

func calculateDailyAverage(transactions []Transaction) float64 {
	if len(transactions) == 0 {
		return 0
	}

	dateMap := make(map[string]bool)
	totalExpense := 0.0

	for _, tx := range transactions {
		dateMap[tx.Date.Format("2006-01-02")] = true
		if tx.Direction == "支出" || tx.Direction == "支" {
			totalExpense += tx.Amount
		}
	}

	if len(dateMap) == 0 {
		return 0
	}
	return totalExpense / float64(len(dateMap))
}

func generateTrendChart(stats []MonthlyStats) string {
	var result strings.Builder
	result.WriteString("\n月度消费趋势:\n")

	if len(stats) == 0 {
		return result.String()
	}

	maxExpense := 0.0
	for _, s := range stats {
		if s.Expense > maxExpense {
			maxExpense = s.Expense
		}
	}

	for _, s := range stats {
		barLen := 0
		if maxExpense > 0 {
			barLen = int(math.Round((s.Expense / maxExpense) * 30))
		}
		bar := strings.Repeat("█", barLen)
		result.WriteString(fmt.Sprintf("  %s %8.2f元 %s\n", s.Month, s.Expense, bar))
	}
	return result.String()
}

func calculateMoMChanges(stats []MonthlyStats) []map[string]interface{} {
	var changes []map[string]interface{}
	for i := 1; i < len(stats); i++ {
		prev := stats[i-1].Expense
		curr := stats[i].Expense
		change := 0.0
		if prev > 0 {
			change = ((curr - prev) / prev) * 100
		}
		changes = append(changes, map[string]interface{}{
			"month":   stats[i].Month,
			"change":  change,
			"current": curr,
			"prev":    prev,
		})
	}
	return changes
}

func calculateSeasonalPattern(stats []MonthlyStats) map[string]float64 {
	monthMap := make(map[string][]float64)
	for _, s := range stats {
		parts := strings.Split(s.Month, "-")
		if len(parts) == 2 {
			month := parts[1]
			monthMap[month] = append(monthMap[month], s.Expense)
		}
	}

	pattern := make(map[string]float64)
	for m, amounts := range monthMap {
		sum := 0.0
		for _, a := range amounts {
			sum += a
		}
		pattern[m] = sum / float64(len(amounts))
	}
	return pattern
}

func detectAnomalies(transactions []Transaction) []Transaction {
	var expenses []Transaction
	total := 0.0

	for _, tx := range transactions {
		if tx.Direction == "支出" || tx.Direction == "支" {
			expenses = append(expenses, tx)
			total += tx.Amount
		}
	}

	if len(expenses) == 0 {
		return nil
	}

	avg := total / float64(len(expenses))
	threshold := avg * 3

	var anomalies []Transaction
	for _, tx := range expenses {
		if tx.Amount > threshold {
			anomalies = append(anomalies, tx)
		}
	}
	return anomalies
}

func detectSubscriptions(transactions []Transaction) []map[string]interface{} {
	patternMap := make(map[string][]Transaction)

	for _, tx := range transactions {
		if tx.Direction == "支出" || tx.Direction == "支" {
			key := fmt.Sprintf("%s-%.2f", tx.Peer, tx.Amount)
			patternMap[key] = append(patternMap[key], tx)
		}
	}

	var subscriptions []map[string]interface{}
	for _, txs := range patternMap {
		if len(txs) >= 3 {
			months := make(map[string]bool)
			for _, tx := range txs {
				months[tx.Date.Format("2006-01")] = true
			}
			if len(months) >= 3 {
				subscriptions = append(subscriptions, map[string]interface{}{
					"name":   txs[0].Peer,
					"amount": txs[0].Amount,
					"count":  len(txs),
				})
			}
		}
	}
	return subscriptions
}

func generateReport(transactions []Transaction, monthlyStats []MonthlyStats, categoryStats []CategoryStats, top10 []Transaction, dailyAvg float64, anomalies []Transaction, subscriptions []map[string]interface{}) string {
	var report strings.Builder

	totalIncome := 0.0
	totalExpense := 0.0
	for _, tx := range transactions {
		if tx.Direction == "收入" || tx.Direction == "收" {
			totalIncome += tx.Amount
		} else {
			totalExpense += tx.Amount
		}
	}

	report.WriteString("# 个人财务分析报告\n\n")
	report.WriteString("## 概览\n\n")
	report.WriteString(fmt.Sprintf("- 交易总笔数: %d 笔\n", len(transactions)))
	report.WriteString(fmt.Sprintf("- 总收入: %.2f 元\n", totalIncome))
	report.WriteString(fmt.Sprintf("- 总支出: %.2f 元\n", totalExpense))
	report.WriteString(fmt.Sprintf("- 净结余: %.2f 元\n", totalIncome-totalExpense))
	report.WriteString(fmt.Sprintf("- 日均消费: %.2f 元\n\n", dailyAvg))

	report.WriteString("## 月度收支汇总\n\n")
	report.WriteString("| 月份 | 收入 | 支出 | 结余 | 交易笔数 |\n")
	report.WriteString("|------|------|------|------|----------|\n")
	for _, s := range monthlyStats {
		report.WriteString(fmt.Sprintf("| %s | %.2f | %.2f | %.2f | %d |\n", s.Month, s.Income, s.Expense, s.Balance, s.Count))
	}
	report.WriteString("\n")

	report.WriteString(generatePieChart(categoryStats))
	report.WriteString("\n")

	report.WriteString(generateTrendChart(monthlyStats))
	report.WriteString("\n")

	report.WriteString("## 环比变化\n\n")
	changes := calculateMoMChanges(monthlyStats)
	for _, c := range changes {
		symbol := ""
		if c["change"].(float64) > 0 {
			symbol = "↑"
		} else if c["change"].(float64) < 0 {
			symbol = "↓"
		}
		report.WriteString(fmt.Sprintf("  %s: %+.1f%% %s (%.2f → %.2f)\n", c["month"], c["change"], symbol, c["prev"], c["current"]))
	}
	report.WriteString("\n")

	report.WriteString("## 最大单笔支出 Top10\n\n")
	report.WriteString("| 排名 | 日期 | 商户 | 商品 | 金额 | 分类 |\n")
	report.WriteString("|------|------|------|------|------|------|\n")
	for i, tx := range top10 {
		report.WriteString(fmt.Sprintf("| %d | %s | %s | %s | %.2f | %s |\n", i+1, tx.Date.Format("2006-01-02"), tx.Peer, tx.Goods, tx.Amount, tx.Category))
	}
	report.WriteString("\n")

	report.WriteString("## 异常检测\n\n")
	if len(anomalies) > 0 {
		report.WriteString("### 大额异常交易\n\n")
		for _, tx := range anomalies {
			report.WriteString(fmt.Sprintf("- %s %s %s: %.2f元\n", tx.Date.Format("2006-01-02"), tx.Peer, tx.Goods, tx.Amount))
		}
	} else {
		report.WriteString("未检测到大额异常交易\n")
	}
	report.WriteString("\n")

	if len(subscriptions) > 0 {
		report.WriteString("### 可能的订阅服务\n\n")
		for _, sub := range subscriptions {
			report.WriteString(fmt.Sprintf("- %s: %.2f元 (共%d笔)\n", sub["name"], sub["amount"], sub["count"]))
		}
	} else {
		report.WriteString("未检测到可能的订阅服务\n")
	}

	return report.String()
}

func main() {
	filePath := flag.String("file", "", "CSV账单文件路径")
	configPath := flag.String("config", "", "分类规则配置文件路径")
	outputPath := flag.String("output", "report.md", "输出报告路径")
	flag.Parse()

	if *filePath == "" {
		fmt.Println("错误: 请指定CSV文件路径 (--file)")
		flag.Usage()
		os.Exit(1)
	}

	if *configPath == "" {
		fmt.Println("错误: 请指定配置文件路径 (--config)")
		flag.Usage()
		os.Exit(1)
	}

	fmt.Println("正在解析CSV文件...")
	transactions, err := parseCSV(*filePath)
	if err != nil {
		fmt.Printf("解析CSV失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("成功解析 %d 条交易记录\n", len(transactions))

	fmt.Println("正在加载分类规则...")
	config, err := loadConfig(*configPath)
	if err != nil {
		fmt.Printf("加载配置失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("加载了 %d 条分类规则\n", len(config.Rules))

	fmt.Println("正在进行交易分类...")
	transactions = categorizeTransactions(transactions, config)

	fmt.Println("正在计算统计数据...")
	monthlyStats := calculateMonthlyStats(transactions)
	categoryStats := calculateCategoryStats(transactions)
	top10 := getTop10Expenses(transactions)
	dailyAvg := calculateDailyAverage(transactions)
	anomalies := detectAnomalies(transactions)
	subscriptions := detectSubscriptions(transactions)

	fmt.Println("正在生成分析报告...")
	report := generateReport(transactions, monthlyStats, categoryStats, top10, dailyAvg, anomalies, subscriptions)

	absOutputPath, _ := filepath.Abs(*outputPath)
	if err := os.WriteFile(*outputPath, []byte(report), 0644); err != nil {
		fmt.Printf("写入报告失败: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\n===== 分析完成 =====")
	fmt.Printf("报告已生成: %s\n", absOutputPath)
	fmt.Printf("\n总交易笔数: %d\n", len(transactions))
	fmt.Printf("日均消费: %.2f元\n", dailyAvg)
	fmt.Printf("检测到 %d 条异常交易\n", len(anomalies))
	fmt.Printf("检测到 %d 个可能的订阅服务\n", len(subscriptions))
}
