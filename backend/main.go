package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type OrderStatus string

const (
	StatusDraft     OrderStatus = "draft"
	StatusSettled   OrderStatus = "settled"
	StatusPaid      OrderStatus = "paid"
	StatusCancelled OrderStatus = "cancelled"
)

type PricingBreakdownItem struct {
	Name            string `json:"name"`
	Amount          int    `json:"amount"`
	UseCustomRule   bool   `json:"useCustomRule"`
	RuleDescription string `json:"ruleDescription,omitempty"`
}

type PricingRuleSnapshot struct {
	ID                string           `json:"id"`
	CustomerName      string           `json:"customerName"`
	VehicleBaseFees   []VehicleBaseFee `json:"vehicleBaseFees,omitempty"`
	DistanceUnitPrice *int             `json:"distanceUnitPrice,omitempty"`
	WeightUnitPrice   *int             `json:"weightUnitPrice,omitempty"`
	UrgentRate        *float64         `json:"urgentRate,omitempty"`
	DiscountFactor    *float64         `json:"discountFactor,omitempty"`
	EffectiveDate     time.Time        `json:"effectiveDate"`
	ExpiryDate        *time.Time       `json:"expiryDate,omitempty"`
	Version           int              `json:"version"`
	Remark            string           `json:"remark,omitempty"`
}

type Order struct {
	ID                  string                 `json:"id"`
	OrderNo             string                 `json:"orderNo"`
	CustomerName        string                 `json:"customerName"`
	Origin              string                 `json:"origin"`
	Destination         string                 `json:"destination"`
	VehicleType         string                 `json:"vehicleType"`
	DistanceKM          float64                `json:"distanceKm"`
	WeightKG            float64                `json:"weightKg"`
	Urgent              bool                   `json:"urgent"`
	Remark              string                 `json:"remark"`
	BaseFee             int                    `json:"baseFee"`
	DistanceFee         int                    `json:"distanceFee"`
	WeightFee           int                    `json:"weightFee"`
	UrgentFee           int                    `json:"urgentFee"`
	TotalFee            int                    `json:"totalFee"`
	Status              OrderStatus            `json:"status"`
	SettlementID        string                 `json:"settlementId,omitempty"`
	CreatedAt           time.Time              `json:"createdAt"`
	SettledAt           *time.Time             `json:"settledAt,omitempty"`
	PaidAt              *time.Time             `json:"paidAt,omitempty"`
	CancelledAt         *time.Time             `json:"cancelledAt,omitempty"`
	PaymentMethod       string                 `json:"paymentMethod,omitempty"`
	SettlementRemark    string                 `json:"settlementRemark,omitempty"`
	PricingRuleID       string                 `json:"pricingRuleId,omitempty"`
	PricingRuleVersion  int                    `json:"pricingRuleVersion,omitempty"`
	PricingRuleSnapshot *PricingRuleSnapshot   `json:"pricingRuleSnapshot,omitempty"`
	PricingBreakdown    []PricingBreakdownItem `json:"pricingBreakdown,omitempty"`
}

type Settlement struct {
	ID            string     `json:"id"`
	SettlementNo  string     `json:"settlementNo"`
	OrderID       string     `json:"orderId"`
	OrderNo       string     `json:"orderNo"`
	CustomerName  string     `json:"customerName"`
	ReceivableFee int        `json:"receivableFee"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"createdAt"`
	PaidAt        *time.Time `json:"paidAt,omitempty"`
	PaymentMethod string     `json:"paymentMethod,omitempty"`
	Remark        string     `json:"remark,omitempty"`
}

type AuditLog struct {
	ID        string    `json:"id"`
	OrderID   string    `json:"orderId"`
	Action    string    `json:"action"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}

type VehicleBaseFee struct {
	VehicleType string `json:"vehicleType"`
	BaseFee     int    `json:"baseFee"`
}

type CustomerPricingRule struct {
	ID                string           `json:"id"`
	CustomerName      string           `json:"customerName"`
	VehicleBaseFees   []VehicleBaseFee `json:"vehicleBaseFees,omitempty"`
	DistanceUnitPrice *int             `json:"distanceUnitPrice,omitempty"`
	WeightUnitPrice   *int             `json:"weightUnitPrice,omitempty"`
	UrgentRate        *float64         `json:"urgentRate,omitempty"`
	DiscountFactor    *float64         `json:"discountFactor,omitempty"`
	EffectiveDate     time.Time        `json:"effectiveDate"`
	ExpiryDate        *time.Time       `json:"expiryDate,omitempty"`
	Version           int              `json:"version"`
	IsActive          bool             `json:"isActive"`
	CreatedAt         time.Time        `json:"createdAt"`
	UpdatedAt         time.Time        `json:"updatedAt"`
	CreatedBy         string           `json:"createdBy"`
	UpdatedBy         string           `json:"updatedBy"`
	Remark            string           `json:"remark,omitempty"`
}

type PricingRuleChangeLog struct {
	ID            string               `json:"id"`
	RuleID        string               `json:"ruleId"`
	CustomerName  string               `json:"customerName"`
	Action        string               `json:"action"`
	Operator      string               `json:"operator"`
	OldRule       *CustomerPricingRule `json:"oldRule,omitempty"`
	NewRule       *CustomerPricingRule `json:"newRule,omitempty"`
	ChangeSummary string               `json:"changeSummary"`
	CreatedAt     time.Time            `json:"createdAt"`
}

type GlobalPricingConfig struct {
	VehicleBaseFees     []VehicleBaseFee `json:"vehicleBaseFees"`
	DistanceUnitPrice   int              `json:"distanceUnitPrice"`
	WeightUnitPrice     int              `json:"weightUnitPrice"`
	WeightFreeThreshold int              `json:"weightFreeThreshold"`
	UrgentRate          float64          `json:"urgentRate"`
	UpdatedAt           time.Time        `json:"updatedAt"`
}

type StoreData struct {
	Orders                []Order                `json:"orders"`
	Settlements           []Settlement           `json:"settlements"`
	AuditLogs             []AuditLog             `json:"auditLogs"`
	CustomerPricingRules  []CustomerPricingRule  `json:"customerPricingRules"`
	PricingRuleChangeLogs []PricingRuleChangeLog `json:"pricingRuleChangeLogs"`
	GlobalPricingConfig   GlobalPricingConfig    `json:"globalPricingConfig"`
}

type App struct {
	mu       sync.Mutex
	dataFile string
	data     StoreData
}

type createOrderRequest struct {
	CustomerName string  `json:"customerName"`
	Origin       string  `json:"origin"`
	Destination  string  `json:"destination"`
	VehicleType  string  `json:"vehicleType"`
	DistanceKM   float64 `json:"distanceKm"`
	WeightKG     float64 `json:"weightKg"`
	Urgent       bool    `json:"urgent"`
	Remark       string  `json:"remark"`
}

type settleRequest struct {
	Remark string `json:"remark"`
}

type payRequest struct {
	PaymentMethod string `json:"paymentMethod"`
}

type createPricingRuleRequest struct {
	CustomerName      string           `json:"customerName"`
	VehicleBaseFees   []VehicleBaseFee `json:"vehicleBaseFees,omitempty"`
	DistanceUnitPrice *int             `json:"distanceUnitPrice,omitempty"`
	WeightUnitPrice   *int             `json:"weightUnitPrice,omitempty"`
	UrgentRate        *float64         `json:"urgentRate,omitempty"`
	DiscountFactor    *float64         `json:"discountFactor,omitempty"`
	EffectiveDate     string           `json:"effectiveDate"`
	ExpiryDate        *string          `json:"expiryDate,omitempty"`
	Operator          string           `json:"operator"`
	Remark            string           `json:"remark,omitempty"`
}

type updatePricingRuleRequest struct {
	VehicleBaseFees   []VehicleBaseFee `json:"vehicleBaseFees,omitempty"`
	DistanceUnitPrice *int             `json:"distanceUnitPrice,omitempty"`
	WeightUnitPrice   *int             `json:"weightUnitPrice,omitempty"`
	UrgentRate        *float64         `json:"urgentRate,omitempty"`
	DiscountFactor    *float64         `json:"discountFactor,omitempty"`
	EffectiveDate     *string          `json:"effectiveDate,omitempty"`
	ExpiryDate        *string          `json:"expiryDate,omitempty"`
	IsActive          *bool            `json:"isActive,omitempty"`
	Operator          string           `json:"operator"`
	Remark            string           `json:"remark,omitempty"`
}

type pricingMatchResult struct {
	Rule    *CustomerPricingRule
	Matched bool
}

func main() {
	dataFile := os.Getenv("CITY_BILLING_DATA")
	if dataFile == "" {
		dataFile = filepath.Join(".", "data.json")
	}

	app := &App{dataFile: dataFile}
	if err := app.load(); err != nil {
		log.Fatalf("load data: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/overview", app.handleOverview)
	mux.HandleFunc("/api/orders", app.handleOrders)
	mux.HandleFunc("/api/orders/", app.handleOrderByID)
	mux.HandleFunc("/api/settlements", app.handleSettlements)
	mux.HandleFunc("/api/audit-logs", app.handleAuditLogs)
	mux.HandleFunc("/api/pricing-rules", app.handlePricingRules)
	mux.HandleFunc("/api/pricing-rules/", app.handlePricingRuleAction)
	mux.HandleFunc("/api/pricing-rule-change-logs", app.handlePricingRuleChangeLogs)
	mux.HandleFunc("/api/global-pricing-config", app.handleGlobalPricingConfig)

	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("resolve executable path: %v", err)
	}
	frontendDir := filepath.Clean(filepath.Join(filepath.Dir(exePath), "..", "frontend"))
	if _, err := os.Stat(filepath.Join(frontendDir, "index.html")); err != nil {
		cwd, _ := os.Getwd()
		altDir := filepath.Clean(filepath.Join(cwd, "..", "frontend"))
		if _, err2 := os.Stat(filepath.Join(altDir, "index.html")); err2 == nil {
			frontendDir = altDir
		}
	}
	mux.Handle("/", http.FileServer(http.Dir(frontendDir)))

	addr := "127.0.0.1:8327"
	log.Printf("city billing service listening on http://%s", addr)
	if err := http.ListenAndServe(addr, withCORS(mux)); err != nil {
		log.Fatal(err)
	}
}

func (a *App) load() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	content, err := os.ReadFile(a.dataFile)
	if errors.Is(err, os.ErrNotExist) {
		now := time.Now()
		a.data = StoreData{
			Orders: []Order{
				newSeedOrder("ORD-20260619-001", "星河便利店", "成都高新区仓", "天府三街门店", "van", 18.4, 320, false, now.Add(-3*time.Hour)),
				newSeedOrder("ORD-20260619-002", "锦城生鲜", "龙泉分拨中心", "春熙路前置仓", "truck", 31.2, 860, true, now.Add(-90*time.Minute)),
			},
			Settlements:           []Settlement{},
			AuditLogs:             []AuditLog{},
			CustomerPricingRules:  []CustomerPricingRule{},
			PricingRuleChangeLogs: []PricingRuleChangeLog{},
			GlobalPricingConfig: GlobalPricingConfig{
				VehicleBaseFees: []VehicleBaseFee{
					{VehicleType: "bike", BaseFee: 1500},
					{VehicleType: "van", BaseFee: 2800},
					{VehicleType: "truck", BaseFee: 4600},
				},
				DistanceUnitPrice:   420,
				WeightUnitPrice:     8,
				WeightFreeThreshold: 100,
				UrgentRate:          0.18,
				UpdatedAt:           now,
			},
		}
		for i := range a.data.Orders {
			a.data.Orders[i].ID = newID("ord")
			a.data.AuditLogs = append(a.data.AuditLogs, AuditLog{
				ID:        newID("log"),
				OrderID:   a.data.Orders[i].ID,
				Action:    "seed",
				Message:   "初始化演示订单",
				CreatedAt: a.data.Orders[i].CreatedAt,
			})
		}
		return a.saveLocked()
	}
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(content))) == 0 {
		a.data = StoreData{}
		return nil
	}
	return json.Unmarshal(content, &a.data)
}

func newSeedOrder(orderNo, customer, origin, destination, vehicle string, distance, weight float64, urgent bool, createdAt time.Time) Order {
	order := Order{
		OrderNo:      orderNo,
		CustomerName: customer,
		Origin:       origin,
		Destination:  destination,
		VehicleType:  vehicle,
		DistanceKM:   distance,
		WeightKG:     weight,
		Urgent:       urgent,
		Status:       StatusDraft,
		CreatedAt:    createdAt,
		Remark:       "种子演示数据",
	}
	applyPricing(&order)
	breakdown := []PricingBreakdownItem{
		{Name: "基础费", Amount: order.BaseFee, UseCustomRule: false},
		{Name: "里程费", Amount: order.DistanceFee, UseCustomRule: false},
		{Name: "超重费", Amount: order.WeightFee, UseCustomRule: false},
	}
	if order.Urgent {
		breakdown = append(breakdown, PricingBreakdownItem{Name: "加急费", Amount: order.UrgentFee, UseCustomRule: false})
	}
	order.PricingBreakdown = breakdown
	return order
}

func (a *App) handleOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	var totalOrders, draftOrders, settledOrders, paidOrders, cancelledOrders int
	var receivable, paid int
	for _, order := range a.data.Orders {
		totalOrders++
		switch order.Status {
		case StatusDraft:
			draftOrders++
			receivable += order.TotalFee
		case StatusSettled:
			settledOrders++
			receivable += order.TotalFee
		case StatusPaid:
			paidOrders++
			paid += order.TotalFee
		case StatusCancelled:
			cancelledOrders++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"totalOrders":     totalOrders,
		"draftOrders":     draftOrders,
		"settledOrders":   settledOrders,
		"paidOrders":      paidOrders,
		"cancelledOrders": cancelledOrders,
		"receivableFee":   receivable,
		"paidFee":         paid,
	})
}

func (a *App) handleOrders(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.mu.Lock()
		orders := make([]Order, 0, len(a.data.Orders))
		orders = append(orders, a.data.Orders...)
		a.mu.Unlock()
		sort.Slice(orders, func(i, j int) bool {
			return orders[i].CreatedAt.After(orders[j].CreatedAt)
		})
		writeJSON(w, http.StatusOK, orders)
	case http.MethodPost:
		var req createOrderRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
			return
		}
		a.mu.Lock()
		order, err := a.buildOrder(req)
		if err != nil {
			a.mu.Unlock()
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		a.data.Orders = append(a.data.Orders, order)
		auditMsg := "创建订单并完成自动计费"
		if order.PricingRuleID != "" {
			auditMsg += fmt.Sprintf("（使用客户专属规则 v%d）", order.PricingRuleVersion)
		}
		a.appendAuditLocked(order.ID, "create", auditMsg)
		err = a.saveLocked()
		a.mu.Unlock()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "保存订单失败")
			return
		}
		writeJSON(w, http.StatusCreated, order)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

type OrderPricingRuleStatus string

const (
	PricingRuleCurrent OrderPricingRuleStatus = "current"
	PricingRuleUpdated OrderPricingRuleStatus = "updated"
	PricingRuleDeleted OrderPricingRuleStatus = "deleted"
	PricingRuleGlobal  OrderPricingRuleStatus = "global"
)

type OrderDetailResponse struct {
	Order                 Order                  `json:"order"`
	PricingRuleStatus     OrderPricingRuleStatus `json:"pricingRuleStatus"`
	PricingRuleStatusText string                 `json:"pricingRuleStatusText"`
	AppliedPricingRule    *CustomerPricingRule   `json:"appliedPricingRule,omitempty"`
	LatestPricingRule     *CustomerPricingRule   `json:"latestPricingRule,omitempty"`
	RuleVersionExact      bool                   `json:"ruleVersionExact"`
}

func (a *App) handleOrderByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/orders/")
	parts := strings.Split(path, "/")

	if len(parts) == 1 && r.Method == http.MethodGet {
		a.getOrderDetail(w, parts[0])
		return
	}

	if len(parts) != 2 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	id, action := parts[0], parts[1]
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	switch action {
	case "settle":
		var req settleRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		a.settleOrder(w, id, req.Remark)
	case "pay":
		var req payRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		a.payOrder(w, id, req.PaymentMethod)
	case "cancel":
		a.cancelOrder(w, id)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) getOrderDetail(w http.ResponseWriter, orderID string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := a.data.Orders[idx]

	resp := OrderDetailResponse{
		Order:            order,
		RuleVersionExact: true,
	}

	if order.PricingRuleID == "" {
		resp.PricingRuleStatus = PricingRuleGlobal
		resp.PricingRuleStatusText = "使用全局规则"
		writeJSON(w, http.StatusOK, resp)
		return
	}

	var appliedRule *CustomerPricingRule
	ruleFound := false

	if order.PricingRuleSnapshot != nil {
		appliedRule = snapshotToRule(order.PricingRuleSnapshot)
		ruleFound = true
	}

	if !ruleFound {
		foundRule := a.findPricingRuleVersion(order.PricingRuleID, order.PricingRuleVersion)
		if foundRule != nil {
			appliedRule = deepCopyRule(foundRule)
			ruleFound = true
		}
	}

	if !ruleFound {
		closestRule := a.findClosestPricingRuleVersion(order.PricingRuleID, order.CreatedAt)
		if closestRule != nil {
			appliedRule = deepCopyRule(closestRule)
			ruleFound = true
			resp.RuleVersionExact = false
		}
	}

	currentRuleIdx := a.findPricingRuleIndex(order.PricingRuleID)
	if currentRuleIdx >= 0 {
		currentRulePtr := &a.data.CustomerPricingRules[currentRuleIdx]
		resp.LatestPricingRule = deepCopyRule(currentRulePtr)

		if currentRulePtr.Version == order.PricingRuleVersion {
			if !ruleFound {
				appliedRule = deepCopyRule(currentRulePtr)
				ruleFound = true
			}
			if currentRulePtr.IsActive {
				resp.PricingRuleStatus = PricingRuleCurrent
				resp.PricingRuleStatusText = fmt.Sprintf("客户专属规则 v%d（当前生效）", order.PricingRuleVersion)
			} else {
				resp.PricingRuleStatus = PricingRuleUpdated
				resp.PricingRuleStatusText = fmt.Sprintf("客户专属规则 v%d（规则已停用）", order.PricingRuleVersion)
			}
		} else {
			resp.PricingRuleStatus = PricingRuleUpdated
			resp.PricingRuleStatusText = fmt.Sprintf("客户专属规则 v%d（规则已更新，当前最新版本 v%d）", order.PricingRuleVersion, currentRulePtr.Version)
		}
	} else {
		resp.PricingRuleStatus = PricingRuleDeleted
		resp.PricingRuleStatusText = fmt.Sprintf("客户专属规则 v%d（规则已删除）", order.PricingRuleVersion)
	}

	if ruleFound {
		if appliedRule.Version != order.PricingRuleVersion {
			appliedRule.Version = order.PricingRuleVersion
		}
		resp.AppliedPricingRule = appliedRule
	}

	writeJSON(w, http.StatusOK, resp)
}

func (a *App) settleOrder(w http.ResponseWriter, orderID, remark string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status != StatusDraft {
		writeError(w, http.StatusConflict, "只有待结算订单可以生成结算单")
		return
	}
	now := time.Now()
	settlement := Settlement{
		ID:            newID("set"),
		SettlementNo:  nextBizNo("SET"),
		OrderID:       order.ID,
		OrderNo:       order.OrderNo,
		CustomerName:  order.CustomerName,
		ReceivableFee: order.TotalFee,
		Status:        "unpaid",
		CreatedAt:     now,
		Remark:        strings.TrimSpace(remark),
	}
	order.Status = StatusSettled
	order.SettlementID = settlement.ID
	order.SettledAt = &now
	order.SettlementRemark = settlement.Remark
	a.data.Settlements = append(a.data.Settlements, settlement)
	a.appendAuditLocked(order.ID, "settle", "生成结算单 "+settlement.SettlementNo)

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存结算单失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": order, "settlement": settlement})
}

func (a *App) payOrder(w http.ResponseWriter, orderID, paymentMethod string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status != StatusSettled {
		writeError(w, http.StatusConflict, "只有已出结算单的订单可以确认收款")
		return
	}
	paymentMethod = strings.TrimSpace(paymentMethod)
	if paymentMethod == "" {
		writeError(w, http.StatusBadRequest, "请选择收款方式")
		return
	}

	now := time.Now()
	order.Status = StatusPaid
	order.PaidAt = &now
	order.PaymentMethod = paymentMethod

	for i := range a.data.Settlements {
		if a.data.Settlements[i].ID == order.SettlementID {
			a.data.Settlements[i].Status = "paid"
			a.data.Settlements[i].PaidAt = &now
			a.data.Settlements[i].PaymentMethod = paymentMethod
			break
		}
	}
	a.appendAuditLocked(order.ID, "pay", "确认收款："+paymentMethod)

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存收款状态失败")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (a *App) cancelOrder(w http.ResponseWriter, orderID string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	idx := a.findOrderIndex(orderID)
	if idx < 0 {
		writeError(w, http.StatusNotFound, "订单不存在")
		return
	}
	order := &a.data.Orders[idx]
	if order.Status == StatusPaid {
		writeError(w, http.StatusConflict, "已收款订单不能取消")
		return
	}
	if order.Status == StatusCancelled {
		writeError(w, http.StatusConflict, "订单已取消")
		return
	}
	now := time.Now()
	order.Status = StatusCancelled
	order.CancelledAt = &now
	a.appendAuditLocked(order.ID, "cancel", "取消订单")

	if err := a.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存取消状态失败")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (a *App) handleSettlements(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	settlements := make([]Settlement, 0, len(a.data.Settlements))
	settlements = append(settlements, a.data.Settlements...)
	a.mu.Unlock()
	sort.Slice(settlements, func(i, j int) bool {
		return settlements[i].CreatedAt.After(settlements[j].CreatedAt)
	})
	writeJSON(w, http.StatusOK, settlements)
}

func (a *App) handleAuditLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	logs := make([]AuditLog, 0, len(a.data.AuditLogs))
	logs = append(logs, a.data.AuditLogs...)
	a.mu.Unlock()
	sort.Slice(logs, func(i, j int) bool {
		return logs[i].CreatedAt.After(logs[j].CreatedAt)
	})
	writeJSON(w, http.StatusOK, logs)
}

func (a *App) handleGlobalPricingConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	a.mu.Lock()
	config := a.data.GlobalPricingConfig
	a.mu.Unlock()
	writeJSON(w, http.StatusOK, config)
}

func (a *App) handlePricingRules(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.mu.Lock()
		rules := make([]CustomerPricingRule, 0, len(a.data.CustomerPricingRules))
		rules = append(rules, a.data.CustomerPricingRules...)
		a.mu.Unlock()
		sort.Slice(rules, func(i, j int) bool {
			return rules[i].CreatedAt.After(rules[j].CreatedAt)
		})
		writeJSON(w, http.StatusOK, rules)
	case http.MethodPost:
		var req createPricingRuleRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
			return
		}
		a.mu.Lock()
		rule, err := a.createPricingRuleLocked(req)
		if err != nil {
			a.mu.Unlock()
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := a.saveLocked(); err != nil {
			a.mu.Unlock()
			writeError(w, http.StatusInternalServerError, "保存规则失败")
			return
		}
		a.mu.Unlock()
		writeJSON(w, http.StatusCreated, rule)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) handlePricingRuleAction(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/pricing-rules/"), "/")
	if len(parts) != 1 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	id := parts[0]

	switch r.Method {
	case http.MethodGet:
		a.mu.Lock()
		idx := a.findPricingRuleIndex(id)
		if idx < 0 {
			a.mu.Unlock()
			writeError(w, http.StatusNotFound, "规则不存在")
			return
		}
		rule := a.data.CustomerPricingRules[idx]
		a.mu.Unlock()
		writeJSON(w, http.StatusOK, rule)
	case http.MethodPut:
		var req updatePricingRuleRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
			return
		}
		a.mu.Lock()
		rule, err := a.updatePricingRuleLocked(id, req)
		if err != nil {
			a.mu.Unlock()
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := a.saveLocked(); err != nil {
			a.mu.Unlock()
			writeError(w, http.StatusInternalServerError, "保存规则失败")
			return
		}
		a.mu.Unlock()
		writeJSON(w, http.StatusOK, rule)
	case http.MethodDelete:
		a.mu.Lock()
		err := a.deletePricingRuleLocked(id, r.URL.Query().Get("operator"))
		if err != nil {
			a.mu.Unlock()
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := a.saveLocked(); err != nil {
			a.mu.Unlock()
			writeError(w, http.StatusInternalServerError, "保存失败")
			return
		}
		a.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]string{"message": "删除成功"})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *App) handlePricingRuleChangeLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	customerName := r.URL.Query().Get("customerName")
	ruleID := r.URL.Query().Get("ruleId")

	a.mu.Lock()
	logs := make([]PricingRuleChangeLog, 0, len(a.data.PricingRuleChangeLogs))
	for _, log := range a.data.PricingRuleChangeLogs {
		if customerName != "" && log.CustomerName != customerName {
			continue
		}
		if ruleID != "" && log.RuleID != ruleID {
			continue
		}
		logs = append(logs, log)
	}
	a.mu.Unlock()

	sort.Slice(logs, func(i, j int) bool {
		return logs[i].CreatedAt.After(logs[j].CreatedAt)
	})
	writeJSON(w, http.StatusOK, logs)
}

func (a *App) findPricingRuleIndex(id string) int {
	for i := range a.data.CustomerPricingRules {
		if a.data.CustomerPricingRules[i].ID == id {
			return i
		}
	}
	return -1
}

func (a *App) findPricingRuleVersion(ruleID string, version int) *CustomerPricingRule {
	for i := range a.data.PricingRuleChangeLogs {
		log := a.data.PricingRuleChangeLogs[i]
		if log.RuleID != ruleID {
			continue
		}
		if log.NewRule != nil && log.NewRule.Version == version {
			return log.NewRule
		}
		if log.OldRule != nil && log.OldRule.Version == version {
			return log.OldRule
		}
	}
	return nil
}

func (a *App) findClosestPricingRuleVersion(ruleID string, beforeTime time.Time) *CustomerPricingRule {
	var bestRule *CustomerPricingRule
	var bestTime time.Time

	var earliestAfterRule *CustomerPricingRule
	var earliestAfterTime time.Time
	foundEarliestAfter := false

	for i := range a.data.PricingRuleChangeLogs {
		log := a.data.PricingRuleChangeLogs[i]
		if log.RuleID != ruleID {
			continue
		}

		if !log.CreatedAt.After(beforeTime) {
			if log.NewRule != nil {
				if bestRule == nil || log.CreatedAt.After(bestTime) {
					bestRule = log.NewRule
					bestTime = log.CreatedAt
				}
			}
			if log.OldRule != nil {
				if bestRule == nil || log.CreatedAt.After(bestTime) {
					bestRule = log.OldRule
					bestTime = log.CreatedAt
				}
			}
		} else {
			if log.OldRule != nil {
				if !foundEarliestAfter || log.CreatedAt.Before(earliestAfterTime) {
					earliestAfterRule = log.OldRule
					earliestAfterTime = log.CreatedAt
					foundEarliestAfter = true
				}
			}
		}
	}

	if bestRule != nil {
		return bestRule
	}

	return earliestAfterRule
}

func snapshotToRule(snapshot *PricingRuleSnapshot) *CustomerPricingRule {
	if snapshot == nil {
		return nil
	}
	var vehicleFees []VehicleBaseFee
	if len(snapshot.VehicleBaseFees) > 0 {
		vehicleFees = make([]VehicleBaseFee, len(snapshot.VehicleBaseFees))
		copy(vehicleFees, snapshot.VehicleBaseFees)
	}
	var distPrice *int
	if snapshot.DistanceUnitPrice != nil {
		d := *snapshot.DistanceUnitPrice
		distPrice = &d
	}
	var weightPrice *int
	if snapshot.WeightUnitPrice != nil {
		w := *snapshot.WeightUnitPrice
		weightPrice = &w
	}
	var urgent *float64
	if snapshot.UrgentRate != nil {
		u := *snapshot.UrgentRate
		urgent = &u
	}
	var discount *float64
	if snapshot.DiscountFactor != nil {
		d := *snapshot.DiscountFactor
		discount = &d
	}
	var expiry *time.Time
	if snapshot.ExpiryDate != nil {
		e := *snapshot.ExpiryDate
		expiry = &e
	}
	return &CustomerPricingRule{
		ID:                snapshot.ID,
		CustomerName:      snapshot.CustomerName,
		VehicleBaseFees:   vehicleFees,
		DistanceUnitPrice: distPrice,
		WeightUnitPrice:   weightPrice,
		UrgentRate:        urgent,
		DiscountFactor:    discount,
		EffectiveDate:     snapshot.EffectiveDate,
		ExpiryDate:        expiry,
		Version:           snapshot.Version,
		IsActive:          true,
		Remark:            snapshot.Remark,
	}
}

func deepCopyRule(rule *CustomerPricingRule) *CustomerPricingRule {
	if rule == nil {
		return nil
	}
	copied := *rule
	copied.VehicleBaseFees = make([]VehicleBaseFee, len(rule.VehicleBaseFees))
	copy(copied.VehicleBaseFees, rule.VehicleBaseFees)
	if rule.DistanceUnitPrice != nil {
		price := *rule.DistanceUnitPrice
		copied.DistanceUnitPrice = &price
	}
	if rule.WeightUnitPrice != nil {
		price := *rule.WeightUnitPrice
		copied.WeightUnitPrice = &price
	}
	if rule.UrgentRate != nil {
		rate := *rule.UrgentRate
		copied.UrgentRate = &rate
	}
	if rule.DiscountFactor != nil {
		factor := *rule.DiscountFactor
		copied.DiscountFactor = &factor
	}
	if rule.ExpiryDate != nil {
		expiry := *rule.ExpiryDate
		copied.ExpiryDate = &expiry
	}
	return &copied
}

func generateChangeSummary(oldRule, newRule *CustomerPricingRule) string {
	var changes []string
	if oldRule == nil {
		return "创建新规则"
	}
	if oldRule.CustomerName != newRule.CustomerName {
		changes = append(changes, fmt.Sprintf("客户: %s → %s", oldRule.CustomerName, newRule.CustomerName))
	}
	if len(oldRule.VehicleBaseFees) != len(newRule.VehicleBaseFees) {
		changes = append(changes, "车型基础价已变更")
	} else {
		for i := range oldRule.VehicleBaseFees {
			if oldRule.VehicleBaseFees[i].VehicleType != newRule.VehicleBaseFees[i].VehicleType ||
				oldRule.VehicleBaseFees[i].BaseFee != newRule.VehicleBaseFees[i].BaseFee {
				changes = append(changes, "车型基础价已变更")
				break
			}
		}
	}
	if (oldRule.DistanceUnitPrice == nil && newRule.DistanceUnitPrice != nil) ||
		(oldRule.DistanceUnitPrice != nil && newRule.DistanceUnitPrice == nil) ||
		(oldRule.DistanceUnitPrice != nil && newRule.DistanceUnitPrice != nil && *oldRule.DistanceUnitPrice != *newRule.DistanceUnitPrice) {
		changes = append(changes, "里程单价已变更")
	}
	if (oldRule.WeightUnitPrice == nil && newRule.WeightUnitPrice != nil) ||
		(oldRule.WeightUnitPrice != nil && newRule.WeightUnitPrice == nil) ||
		(oldRule.WeightUnitPrice != nil && newRule.WeightUnitPrice != nil && *oldRule.WeightUnitPrice != *newRule.WeightUnitPrice) {
		changes = append(changes, "超重单价已变更")
	}
	if (oldRule.UrgentRate == nil && newRule.UrgentRate != nil) ||
		(oldRule.UrgentRate != nil && newRule.UrgentRate == nil) ||
		(oldRule.UrgentRate != nil && newRule.UrgentRate != nil && *oldRule.UrgentRate != *newRule.UrgentRate) {
		changes = append(changes, "加急费率已变更")
	}
	if (oldRule.DiscountFactor == nil && newRule.DiscountFactor != nil) ||
		(oldRule.DiscountFactor != nil && newRule.DiscountFactor == nil) ||
		(oldRule.DiscountFactor != nil && newRule.DiscountFactor != nil && *oldRule.DiscountFactor != *newRule.DiscountFactor) {
		changes = append(changes, "折扣系数已变更")
	}
	if !oldRule.EffectiveDate.Equal(newRule.EffectiveDate) {
		changes = append(changes, "生效日期已变更")
	}
	if (oldRule.ExpiryDate == nil && newRule.ExpiryDate != nil) ||
		(oldRule.ExpiryDate != nil && newRule.ExpiryDate == nil) ||
		(oldRule.ExpiryDate != nil && newRule.ExpiryDate != nil && !oldRule.ExpiryDate.Equal(*newRule.ExpiryDate)) {
		changes = append(changes, "失效日期已变更")
	}
	if oldRule.IsActive != newRule.IsActive {
		if newRule.IsActive {
			changes = append(changes, "规则已启用")
		} else {
			changes = append(changes, "规则已停用")
		}
	}
	if oldRule.Remark != newRule.Remark {
		changes = append(changes, "备注已变更")
	}
	if len(changes) == 0 {
		return "无实质变更"
	}
	return strings.Join(changes, "；")
}

func (a *App) createPricingRuleLocked(req createPricingRuleRequest) (*CustomerPricingRule, error) {
	customerName := strings.TrimSpace(req.CustomerName)
	if customerName == "" {
		return nil, errors.New("客户名称不能为空")
	}
	operator := strings.TrimSpace(req.Operator)
	if operator == "" {
		operator = "system"
	}

	effectiveDate, err := time.ParseInLocation("2006-01-02", req.EffectiveDate, time.Local)
	if err != nil {
		return nil, errors.New("生效日期格式错误，应为 YYYY-MM-DD")
	}
	effectiveDate = time.Date(effectiveDate.Year(), effectiveDate.Month(), effectiveDate.Day(), 0, 0, 0, 0, time.Local)

	var expiryDate *time.Time
	if req.ExpiryDate != nil {
		ed, err := time.ParseInLocation("2006-01-02", *req.ExpiryDate, time.Local)
		if err != nil {
			return nil, errors.New("失效日期格式错误，应为 YYYY-MM-DD")
		}
		ed = time.Date(ed.Year(), ed.Month(), ed.Day(), 23, 59, 59, 999999999, time.Local)
		expiryDate = &ed
		if expiryDate.Before(effectiveDate) {
			return nil, errors.New("失效日期不能早于生效日期")
		}
	}

	now := time.Now()
	rule := CustomerPricingRule{
		ID:                newID("pr"),
		CustomerName:      customerName,
		VehicleBaseFees:   req.VehicleBaseFees,
		DistanceUnitPrice: req.DistanceUnitPrice,
		WeightUnitPrice:   req.WeightUnitPrice,
		UrgentRate:        req.UrgentRate,
		DiscountFactor:    req.DiscountFactor,
		EffectiveDate:     effectiveDate,
		ExpiryDate:        expiryDate,
		Version:           1,
		IsActive:          true,
		CreatedAt:         now,
		UpdatedAt:         now,
		CreatedBy:         operator,
		UpdatedBy:         operator,
		Remark:            strings.TrimSpace(req.Remark),
	}

	a.data.CustomerPricingRules = append(a.data.CustomerPricingRules, rule)

	changeLog := PricingRuleChangeLog{
		ID:            newID("pcl"),
		RuleID:        rule.ID,
		CustomerName:  rule.CustomerName,
		Action:        "create",
		Operator:      operator,
		OldRule:       nil,
		NewRule:       deepCopyRule(&rule),
		ChangeSummary: generateChangeSummary(nil, &rule),
		CreatedAt:     now,
	}
	a.data.PricingRuleChangeLogs = append(a.data.PricingRuleChangeLogs, changeLog)

	return &rule, nil
}

func (a *App) updatePricingRuleLocked(id string, req updatePricingRuleRequest) (*CustomerPricingRule, error) {
	idx := a.findPricingRuleIndex(id)
	if idx < 0 {
		return nil, errors.New("规则不存在")
	}

	oldRule := deepCopyRule(&a.data.CustomerPricingRules[idx])
	rule := &a.data.CustomerPricingRules[idx]

	operator := strings.TrimSpace(req.Operator)
	if operator == "" {
		operator = "system"
	}

	if req.VehicleBaseFees != nil {
		rule.VehicleBaseFees = req.VehicleBaseFees
	}
	if req.DistanceUnitPrice != nil {
		rule.DistanceUnitPrice = req.DistanceUnitPrice
	}
	if req.WeightUnitPrice != nil {
		rule.WeightUnitPrice = req.WeightUnitPrice
	}
	if req.UrgentRate != nil {
		rule.UrgentRate = req.UrgentRate
	}
	if req.DiscountFactor != nil {
		rule.DiscountFactor = req.DiscountFactor
	}
	if req.EffectiveDate != nil {
		ed, err := time.ParseInLocation("2006-01-02", *req.EffectiveDate, time.Local)
		if err != nil {
			return nil, errors.New("生效日期格式错误，应为 YYYY-MM-DD")
		}
		rule.EffectiveDate = time.Date(ed.Year(), ed.Month(), ed.Day(), 0, 0, 0, 0, time.Local)
	}
	if req.ExpiryDate != nil {
		if *req.ExpiryDate == "" {
			rule.ExpiryDate = nil
		} else {
			ed, err := time.ParseInLocation("2006-01-02", *req.ExpiryDate, time.Local)
			if err != nil {
				return nil, errors.New("失效日期格式错误，应为 YYYY-MM-DD")
			}
			ed = time.Date(ed.Year(), ed.Month(), ed.Day(), 23, 59, 59, 999999999, time.Local)
			rule.ExpiryDate = &ed
			if rule.ExpiryDate.Before(rule.EffectiveDate) {
				return nil, errors.New("失效日期不能早于生效日期")
			}
		}
	}
	if req.IsActive != nil {
		rule.IsActive = *req.IsActive
	}
	if req.Remark != "" {
		rule.Remark = strings.TrimSpace(req.Remark)
	}

	rule.Version++
	rule.UpdatedAt = time.Now()
	rule.UpdatedBy = operator

	changeLog := PricingRuleChangeLog{
		ID:            newID("pcl"),
		RuleID:        rule.ID,
		CustomerName:  rule.CustomerName,
		Action:        "update",
		Operator:      operator,
		OldRule:       oldRule,
		NewRule:       deepCopyRule(rule),
		ChangeSummary: generateChangeSummary(oldRule, rule),
		CreatedAt:     time.Now(),
	}
	a.data.PricingRuleChangeLogs = append(a.data.PricingRuleChangeLogs, changeLog)

	return rule, nil
}

func (a *App) deletePricingRuleLocked(id, operator string) error {
	idx := a.findPricingRuleIndex(id)
	if idx < 0 {
		return errors.New("规则不存在")
	}

	operator = strings.TrimSpace(operator)
	if operator == "" {
		operator = "system"
	}

	oldRule := deepCopyRule(&a.data.CustomerPricingRules[idx])

	changeLog := PricingRuleChangeLog{
		ID:            newID("pcl"),
		RuleID:        oldRule.ID,
		CustomerName:  oldRule.CustomerName,
		Action:        "delete",
		Operator:      operator,
		OldRule:       oldRule,
		NewRule:       nil,
		ChangeSummary: "删除规则",
		CreatedAt:     time.Now(),
	}
	a.data.PricingRuleChangeLogs = append(a.data.PricingRuleChangeLogs, changeLog)

	a.data.CustomerPricingRules = append(a.data.CustomerPricingRules[:idx], a.data.CustomerPricingRules[idx+1:]...)
	return nil
}

func (a *App) buildOrder(req createOrderRequest) (Order, error) {
	req.CustomerName = strings.TrimSpace(req.CustomerName)
	req.Origin = strings.TrimSpace(req.Origin)
	req.Destination = strings.TrimSpace(req.Destination)
	req.VehicleType = strings.TrimSpace(req.VehicleType)
	if req.CustomerName == "" || req.Origin == "" || req.Destination == "" {
		return Order{}, errors.New("客户、起点和终点都不能为空")
	}
	if req.VehicleType == "" {
		req.VehicleType = "van"
	}
	if req.DistanceKM <= 0 {
		return Order{}, errors.New("配送公里数必须大于 0")
	}
	if req.WeightKG <= 0 {
		return Order{}, errors.New("货物重量必须大于 0")
	}
	now := time.Now()
	order := Order{
		ID:           newID("ord"),
		OrderNo:      nextBizNo("ORD"),
		CustomerName: req.CustomerName,
		Origin:       req.Origin,
		Destination:  req.Destination,
		VehicleType:  req.VehicleType,
		DistanceKM:   req.DistanceKM,
		WeightKG:     req.WeightKG,
		Urgent:       req.Urgent,
		Remark:       strings.TrimSpace(req.Remark),
		Status:       StatusDraft,
		CreatedAt:    now,
	}
	matchResult := a.matchCustomerPricingRule(req.CustomerName, now)
	if matchResult.Matched {
		a.applyPricingWithRule(&order, matchResult.Rule)
	} else {
		a.applyPricingWithRule(&order, nil)
	}
	return order, nil
}

func getVehicleBaseFee(vehicleType string, baseFees []VehicleBaseFee, defaultFee int) int {
	for _, bf := range baseFees {
		if bf.VehicleType == vehicleType {
			return bf.BaseFee
		}
	}
	return defaultFee
}

func (a *App) matchCustomerPricingRule(customerName string, orderTime time.Time) pricingMatchResult {
	now := orderTime
	var bestMatch *CustomerPricingRule

	for i := range a.data.CustomerPricingRules {
		rule := &a.data.CustomerPricingRules[i]
		if rule.CustomerName != customerName || !rule.IsActive {
			continue
		}
		if rule.EffectiveDate.After(now) {
			continue
		}
		if rule.ExpiryDate != nil && rule.ExpiryDate.Before(now) {
			continue
		}
		if bestMatch == nil || rule.EffectiveDate.After(bestMatch.EffectiveDate) {
			bestMatch = rule
		}
	}

	return pricingMatchResult{
		Rule:    bestMatch,
		Matched: bestMatch != nil,
	}
}

func (a *App) applyPricingWithRule(order *Order, rule *CustomerPricingRule) {
	globalConfig := a.data.GlobalPricingConfig
	defaultBaseFee := getVehicleBaseFee(order.VehicleType, globalConfig.VehicleBaseFees, 2800)

	breakdown := make([]PricingBreakdownItem, 0, 4)

	baseFee := defaultBaseFee
	baseFeeUseCustom := false
	baseFeeDesc := ""
	if rule != nil {
		customBase := getVehicleBaseFee(order.VehicleType, rule.VehicleBaseFees, 0)
		if customBase > 0 {
			baseFee = customBase
			baseFeeUseCustom = true
			baseFeeDesc = fmt.Sprintf("客户专属价 ¥%.2f", float64(customBase)/100)
		}
	}
	if order.VehicleType != "bike" && order.VehicleType != "van" && order.VehicleType != "truck" {
		order.VehicleType = "van"
	}
	order.BaseFee = baseFee
	breakdown = append(breakdown, PricingBreakdownItem{
		Name:            "基础费",
		Amount:          baseFee,
		UseCustomRule:   baseFeeUseCustom,
		RuleDescription: baseFeeDesc,
	})

	distanceUnitPrice := globalConfig.DistanceUnitPrice
	distanceUseCustom := false
	distanceDesc := ""
	if rule != nil && rule.DistanceUnitPrice != nil {
		distanceUnitPrice = *rule.DistanceUnitPrice
		distanceUseCustom = true
		distanceDesc = fmt.Sprintf("专属里程单价 ¥%.2f/公里", float64(distanceUnitPrice)/100)
	}
	order.DistanceFee = int(math.Round(order.DistanceKM * float64(distanceUnitPrice)))
	breakdown = append(breakdown, PricingBreakdownItem{
		Name:            "里程费",
		Amount:          order.DistanceFee,
		UseCustomRule:   distanceUseCustom,
		RuleDescription: distanceDesc,
	})

	weightUnitPrice := globalConfig.WeightUnitPrice
	weightFreeThreshold := globalConfig.WeightFreeThreshold
	weightUseCustom := false
	weightDesc := ""
	if rule != nil && rule.WeightUnitPrice != nil {
		weightUnitPrice = *rule.WeightUnitPrice
		weightUseCustom = true
		weightDesc = fmt.Sprintf("专属超重单价 ¥%.2f/kg", float64(weightUnitPrice)/100)
	}
	overWeight := math.Max(0, order.WeightKG-float64(weightFreeThreshold))
	order.WeightFee = int(math.Round(overWeight * float64(weightUnitPrice)))
	breakdown = append(breakdown, PricingBreakdownItem{
		Name:            "超重费",
		Amount:          order.WeightFee,
		UseCustomRule:   weightUseCustom,
		RuleDescription: weightDesc,
	})

	urgentRate := globalConfig.UrgentRate
	urgentUseCustom := false
	urgentDesc := ""
	if rule != nil && rule.UrgentRate != nil {
		urgentRate = *rule.UrgentRate
		urgentUseCustom = true
		urgentDesc = fmt.Sprintf("专属加急费率 %.1f%%", urgentRate*100)
	}
	if order.Urgent {
		order.UrgentFee = int(math.Round(float64(order.BaseFee+order.DistanceFee+order.WeightFee) * urgentRate))
	} else {
		order.UrgentFee = 0
	}
	if order.Urgent {
		breakdown = append(breakdown, PricingBreakdownItem{
			Name:            "加急费",
			Amount:          order.UrgentFee,
			UseCustomRule:   urgentUseCustom,
			RuleDescription: urgentDesc,
		})
	}

	subtotal := order.BaseFee + order.DistanceFee + order.WeightFee + order.UrgentFee
	order.TotalFee = subtotal

	discountUseCustom := false
	discountDesc := ""
	if rule != nil && rule.DiscountFactor != nil {
		originalTotal := subtotal
		order.TotalFee = int(math.Round(float64(subtotal) * *rule.DiscountFactor))
		discountUseCustom = true
		discountDesc = fmt.Sprintf("全单折扣 %.1f折，减免 ¥%.2f", *rule.DiscountFactor*10, float64(originalTotal-order.TotalFee)/100)
		breakdown = append(breakdown, PricingBreakdownItem{
			Name:            "折扣调整",
			Amount:          order.TotalFee - subtotal,
			UseCustomRule:   discountUseCustom,
			RuleDescription: discountDesc,
		})
	}

	if rule != nil {
		order.PricingRuleID = rule.ID
		order.PricingRuleVersion = rule.Version
		order.PricingRuleSnapshot = ruleToSnapshot(rule)
	}
	order.PricingBreakdown = breakdown
}

func ruleToSnapshot(rule *CustomerPricingRule) *PricingRuleSnapshot {
	if rule == nil {
		return nil
	}
	var vehicleFees []VehicleBaseFee
	if len(rule.VehicleBaseFees) > 0 {
		vehicleFees = make([]VehicleBaseFee, len(rule.VehicleBaseFees))
		copy(vehicleFees, rule.VehicleBaseFees)
	}
	var expiry *time.Time
	if rule.ExpiryDate != nil {
		t := *rule.ExpiryDate
		expiry = &t
	}
	var distPrice *int
	if rule.DistanceUnitPrice != nil {
		p := *rule.DistanceUnitPrice
		distPrice = &p
	}
	var weightPrice *int
	if rule.WeightUnitPrice != nil {
		p := *rule.WeightUnitPrice
		weightPrice = &p
	}
	var urgent *float64
	if rule.UrgentRate != nil {
		r := *rule.UrgentRate
		urgent = &r
	}
	var discount *float64
	if rule.DiscountFactor != nil {
		d := *rule.DiscountFactor
		discount = &d
	}
	return &PricingRuleSnapshot{
		ID:                rule.ID,
		CustomerName:      rule.CustomerName,
		VehicleBaseFees:   vehicleFees,
		DistanceUnitPrice: distPrice,
		WeightUnitPrice:   weightPrice,
		UrgentRate:        urgent,
		DiscountFactor:    discount,
		EffectiveDate:     rule.EffectiveDate,
		ExpiryDate:        expiry,
		Version:           rule.Version,
		Remark:            rule.Remark,
	}
}

func applyPricing(order *Order) {
	baseFeeByVehicle := map[string]int{
		"bike":  1500,
		"van":   2800,
		"truck": 4600,
	}
	base, ok := baseFeeByVehicle[order.VehicleType]
	if !ok {
		base = baseFeeByVehicle["van"]
		order.VehicleType = "van"
	}
	order.BaseFee = base
	order.DistanceFee = int(math.Round(order.DistanceKM * 420))
	overWeight := math.Max(0, order.WeightKG-100)
	order.WeightFee = int(math.Round(overWeight * 8))
	if order.Urgent {
		order.UrgentFee = int(math.Round(float64(order.BaseFee+order.DistanceFee+order.WeightFee) * 0.18))
	}
	order.TotalFee = order.BaseFee + order.DistanceFee + order.WeightFee + order.UrgentFee
}

func (a *App) findOrderIndex(id string) int {
	for i := range a.data.Orders {
		if a.data.Orders[i].ID == id {
			return i
		}
	}
	return -1
}

func (a *App) appendAuditLocked(orderID, action, message string) {
	a.data.AuditLogs = append(a.data.AuditLogs, AuditLog{
		ID:        newID("log"),
		OrderID:   orderID,
		Action:    action,
		Message:   message,
		CreatedAt: time.Now(),
	})
}

func (a *App) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(a.dataFile), 0755); err != nil {
		return err
	}
	content, err := json.MarshalIndent(a.data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(a.dataFile, content, 0644)
}

func nextBizNo(prefix string) string {
	return fmt.Sprintf("%s-%s-%04d", prefix, time.Now().Format("20060102-150405"), time.Now().Nanosecond()%10000)
}

func newID(prefix string) string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return prefix + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return prefix + "-" + hex.EncodeToString(b[:])
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
