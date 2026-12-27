package portfolio

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/hrthas-king/Samuel/internal/bjtime"
)

const PerformanceTimeZone = bjtime.ZoneName

var beijingLoc = bjtime.Location()

// BeijingLocation returns the fixed/canonical Asia/Shanghai location.
func BeijingLocation() *time.Location {
	return beijingLoc
}

// ToBeijingDate maps an instant to its YYYY-MM-DD calendar date in Asia/Shanghai.
func ToBeijingDate(t time.Time) string {
	return t.In(beijingLoc).Format("2006-01-02")
}

// ParseBeijingDate parses a YYYY-MM-DD date in Asia/Shanghai at 00:00:00.
func ParseBeijingDate(dateStr string) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(dateStr), beijingLoc)
	if err != nil {
		return time.Time{}, fmt.Errorf("无效日期 %q: %w", dateStr, err)
	}
	return t, nil
}

// DayWindow returns the left-closed Asia/Shanghai [start, end) interval for dateStr (YYYY-MM-DD).
func DayWindow(dateStr string) (time.Time, time.Time, error) {
	start, err := ParseBeijingDate(dateStr)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	return start, start.AddDate(0, 0, 1), nil
}

// WeekWindow returns the Monday..Sunday date range and left-closed [Mon 00:00, next Mon 00:00)
// interval in Asia/Shanghai for any date inside that week.
func WeekWindow(dateStr string) (weekKey, startDate, endDate string, start, end time.Time, err error) {
	d, err := ParseBeijingDate(dateStr)
	if err != nil {
		return "", "", "", time.Time{}, time.Time{}, err
	}
	offset := (int(d.Weekday()) + 6) % 7 // Monday = 0, ..., Sunday = 6
	mon := d.AddDate(0, 0, -offset)
	nextMon := mon.AddDate(0, 0, 7)
	sun := mon.AddDate(0, 0, 6)
	k := mon.Format("2006-01-02")
	return k, k, sun.Format("2006-01-02"), mon, nextMon, nil
}

// MonthWindow returns the 1st..lastDay date range and left-closed [1st 00:00, next 1st 00:00)
// interval in Asia/Shanghai for monthKey (YYYY-MM or YYYY-MM-DD).
func MonthWindow(keyOrDate string) (monthKey, startDate, endDate string, start, end time.Time, err error) {
	s := strings.TrimSpace(keyOrDate)
	if len(s) >= 7 {
		s = s[:7]
	}
	start, err = time.ParseInLocation("2006-01", s, beijingLoc)
	if err != nil {
		return "", "", "", time.Time{}, time.Time{}, fmt.Errorf("无效月份 %q: %w", keyOrDate, err)
	}
	next := start.AddDate(0, 1, 0)
	last := next.AddDate(0, 0, -1)
	k := start.Format("2006-01")
	return k, start.Format("2006-01-02"), last.Format("2006-01-02"), start, next, nil
}

// ReturnMethod identifies how a period or cumulative return percentage was calculated.
type ReturnMethod string

const (
	MethodNone     ReturnMethod = ""
	MethodTWR      ReturnMethod = "twr"
	MethodDietz    ReturnMethod = "dietz"
	MethodZeroBase ReturnMethod = "zero_base"
)

// ValuationQuality summarizes the data completeness/evidence tier of a point.
type ValuationQuality string

const (
	QualityVerified ValuationQuality = "verified"
	QualityClosed   ValuationQuality = "closed"
	QualityEstimate ValuationQuality = "estimate"
	QualityPending  ValuationQuality = "pending"
	QualityFuture   ValuationQuality = "future"
)

// PerformancePoint is the unified daily / weekly / monthly point rendered by the native chart.
type PerformancePoint struct {
	Key                 string             `json:"key"`
	Label               string             `json:"label"`
	StartDate           string             `json:"startDate"`
	EndDate             string             `json:"endDate"`
	ValuedAt            string             `json:"valuedAt,omitempty"`
	AsOfText            string             `json:"asOfText,omitempty"`
	InProgress          bool               `json:"inProgress,omitempty"`
	IsOrigin            bool               `json:"isOrigin,omitempty"`
	Future              bool               `json:"future,omitempty"`
	HasGap              bool               `json:"hasGap,omitempty"`
	OpeningAssetsCNY    *float64           `json:"openingAssetsCny,omitempty"`
	CumOpeningAssetsCNY *float64           `json:"cumOpeningAssetsCny,omitempty"`
	PeriodStartAt       string             `json:"periodStartAt,omitempty"`
	PeriodOpeningSource string             `json:"periodOpeningSource,omitempty"`
	ClosingAssetsCNY    *float64           `json:"closingAssetsCny,omitempty"`
	PositionsMVCNY      *float64           `json:"positionsMvCny,omitempty"`
	CashCNY             *float64           `json:"cashCny,omitempty"`
	ExternalInflowCNY   float64            `json:"externalInflowCny"`
	CumInflowCNY        float64            `json:"cumInflowCny"`
	PeriodPnLCNY        *float64           `json:"periodPnlCny,omitempty"`
	CumPnLCNY           *float64           `json:"cumPnlCny,omitempty"`
	PeriodReturnPct     *float64           `json:"periodReturnPct,omitempty"`
	CumReturnPct        *float64           `json:"cumReturnPct,omitempty"`
	NetInvestedCNY      *float64           `json:"netInvestedCny,omitempty"`
	AccountPnLCNY       *float64           `json:"accountPnlCny,omitempty"`
	AccountReturnPct    *float64           `json:"accountReturnPct,omitempty"`
	PeriodMethod        ReturnMethod       `json:"periodMethod,omitempty"`
	CumMethod           ReturnMethod       `json:"cumMethod,omitempty"`
	Quality             ValuationQuality   `json:"quality"`
	ValuationQuality    ValuationQuality   `json:"valuationQuality,omitempty"`
	PeriodEstimated     bool               `json:"periodEstimated,omitempty"`
	CumEstimated        bool               `json:"cumEstimated,omitempty"`
	IsCarryForward      bool               `json:"isCarryForward,omitempty"`
	PeriodFlowUnknown   bool               `json:"periodFlowUnknown,omitempty"`
	CumFlowUnknown      bool               `json:"cumFlowUnknown,omitempty"`
	StatusBadge         string             `json:"statusBadge,omitempty"`
	MethodNote          string             `json:"methodNote,omitempty"`
	EvidenceNotes       []string           `json:"evidenceNotes,omitempty"`
	FlowCount           int                `json:"flowCount,omitempty"`
	Days                []PerformancePoint `json:"days,omitempty"`
}

// PerformanceWindow shares dates and closing valuations with the daily series.
type PerformanceWindow struct {
	RequestedStartDate string                            `json:"requestedStartDate"`
	EffectiveStartAt   string                            `json:"effectiveStartAt"`
	OpeningAssetsCNY   *float64                          `json:"openingAssetsCny"`
	OpeningSource      string                            `json:"openingSource"`
	Points             map[string]PerformanceWindowPoint `json:"points"`
}

type PerformanceWindowPoint struct {
	PnLCNY     *float64     `json:"pnlCny"`
	ReturnPct  *float64     `json:"returnPct"`
	NetFlowCNY *float64     `json:"netFlowCny"`
	Method     ReturnMethod `json:"method,omitempty"`
	Estimated  bool         `json:"estimated"`
}

// PortfolioPerformance holds the computed daily, weekly, and monthly curve series.
type PortfolioPerformance struct {
	TimeZone          string                       `json:"timeZone"`
	OriginDate        string                       `json:"originDate,omitempty"`
	OriginAt          string                       `json:"originAt,omitempty"`
	AsOfDate          string                       `json:"asOfDate"`
	AsOfTime          string                       `json:"asOfTime"`
	DefaultWindowDays int                          `json:"defaultWindowDays"`
	MethodTag         string                       `json:"methodTag"`
	Estimated         bool                         `json:"estimated"`
	HasPendingGaps    bool                         `json:"hasPendingGaps"`
	Daily             []PerformancePoint           `json:"daily"`
	Weekly            []PerformancePoint           `json:"weekly"`
	Monthly           []PerformancePoint           `json:"monthly"`
	Today             []PerformancePoint           `json:"today,omitempty"`
	Windows           map[string]PerformanceWindow `json:"windows,omitempty"`
}

// IntradayValuationInput represents an intraday portfolio valuation point for Today's real-time curve.
type IntradayValuationInput struct {
	At             time.Time
	TotalAssetsCNY *big.Rat
	PositionsMVCNY *big.Rat
	CashCNY        *big.Rat
	Quality        ValuationQuality
}

// CashFlowInput describes an external portfolio cash movement (deposit or withdraw) in CNY.
type CashFlowInput struct {
	ID            string
	At            time.Time
	NetAmountCNY  *big.Rat // positive = deposit, negative = withdraw, nil = unpriced
	PreAssetsCNY  *big.Rat // total assets right before flow, if known
	PreKnown      bool
	PreEstimated  bool
	PostAssetsCNY *big.Rat // total assets right after flow, if known
	PostKnown     bool
	EvidenceNote  string
}

// DailyValuationInput represents end-of-day (or in-progress latest) portfolio state on a Beijing calendar day.
type DailyValuationInput struct {
	Date             string
	OriginStartTime  time.Time // Optional sub-day start bound on origin day (defaults to 00:00 +08:00)
	ValuedAt         time.Time
	TotalAssetsCNY   *big.Rat
	PositionsMVCNY   *big.Rat
	CashCNY          *big.Rat
	Quality          ValuationQuality
	EvidenceNotes    []string
	IsOriginAnchor   bool
	IsCarryForward   bool
	OpeningAssetsCNY *big.Rat
	OpeningKnown     bool
	calendarOpening  *performanceOpening
}

// PerformanceInput feeds pure M1 curve computation.
type PerformanceInput struct {
	Now                   time.Time
	Days                  []DailyValuationInput
	CashFlows             []CashFlowInput
	OpeningNetInvestedCNY *big.Rat
}

// accountGain is shared by the account summary and the net-invested chart.
func accountGain(assets, netInvested *big.Rat) (gain *big.Rat, returnPct *float64) {
	gain = new(big.Rat).Sub(assets, netInvested)
	if netInvested.Sign() > 0 {
		pct := RatFloat(new(big.Rat).Mul(new(big.Rat).Quo(gain, netInvested), rat100))
		returnPct = &pct
	}
	return
}

type investedCapital struct {
	flows    []CashFlowInput
	balances []*big.Rat // index i represents the opening balance plus the first i flows
}

func newInvestedCapital(opening *big.Rat, sortedFlows []CashFlowInput) investedCapital {
	if opening == nil {
		return investedCapital{}
	}
	balances := make([]*big.Rat, len(sortedFlows)+1)
	balances[0] = opening
	for i, f := range sortedFlows {
		if f.NetAmountCNY == nil {
			break // Every subsequent balance depends on this unpriced flow.
		}
		balances[i+1] = new(big.Rat).Add(balances[i], f.NetAmountCNY)
	}
	return investedCapital{flows: sortedFlows, balances: balances}
}

func (c investedCapital) setAccountPerformance(pt *PerformancePoint, assets *big.Rat, cutoff time.Time) {
	if len(c.balances) == 0 {
		return
	}
	n := sort.Search(len(c.flows), func(i int) bool { return !c.flows[i].At.Before(cutoff) })
	net := c.balances[n]
	if net == nil {
		return
	}
	pnl, pct := accountGain(assets, net)
	investedCNY, pnlCNY := RatFloatRounded(net, 2), RatFloatRounded(pnl, 2)
	pt.NetInvestedCNY, pt.AccountPnLCNY, pt.AccountReturnPct = &investedCNY, &pnlCNY, pct
}

type normalizedDay struct {
	date            string
	dayStart        time.Time
	dayEnd          time.Time
	effectiveFrom   time.Time
	valuedAt        time.Time
	total           *big.Rat
	posMV           *big.Rat
	cash            *big.Rat
	hasTotal        bool
	quality         ValuationQuality
	notes           []string
	isOrigin        bool
	isCarryForward  bool
	opening         *big.Rat
	openingKnown    bool
	calendarOpening *performanceOpening
}

type windowCalcResult struct {
	netInflow *big.Rat
	pnl       *big.Rat
	retPct    *big.Rat
	method    ReturnMethod
	estimated bool
	flowCount int
}

type flowBatch struct {
	at           time.Time
	net          *big.Rat
	pre          *big.Rat
	preKnown     bool
	preEstimated bool
	post         *big.Rat
	postKnown    bool
}

// ComputePerformance deterministically calculates Daily, Weekly, and Monthly
// performance series in Asia/Shanghai from daily valuations and external cash flows.
func ComputePerformance(in PerformanceInput) PortfolioPerformance {
	now := in.Now
	if now.IsZero() {
		now = bjtime.Now()
	}
	nowCST := now.In(beijingLoc)
	todayStr := nowCST.Format("2006-01-02")

	out := PortfolioPerformance{
		TimeZone:          PerformanceTimeZone,
		AsOfDate:          todayStr,
		AsOfTime:          nowCST.Format("2006-01-02 15:04:05 -07:00"),
		DefaultWindowDays: 30,
		MethodTag:         "时间加权",
		Daily:             []PerformancePoint{},
		Weekly:            []PerformancePoint{},
		Monthly:           []PerformancePoint{},
	}

	if len(in.Days) == 0 {
		return out
	}

	// Deduplicate and sort days up to todayStr (future dates are left blank / excluded from main series).
	dayMap := make(map[string]normalizedDay)
	for _, d := range in.Days {
		dateStr := strings.TrimSpace(d.Date)
		if dateStr == "" && !d.ValuedAt.IsZero() {
			dateStr = ToBeijingDate(d.ValuedAt)
		}
		dayStart, dayEnd, err := DayWindow(dateStr)
		if err != nil {
			continue
		}
		if dateStr > todayStr {
			continue
		}
		effFrom := dayStart
		if d.OpeningKnown && !d.OriginStartTime.IsZero() && !d.OriginStartTime.Before(dayStart) && d.OriginStartTime.Before(dayEnd) {
			effFrom = d.OriginStartTime.In(beijingLoc)
		}
		nd := normalizedDay{
			date:            dateStr,
			dayStart:        dayStart,
			dayEnd:          dayEnd,
			effectiveFrom:   effFrom,
			valuedAt:        d.ValuedAt.In(beijingLoc),
			total:           cloneRat(d.TotalAssetsCNY),
			posMV:           cloneRat(d.PositionsMVCNY),
			cash:            cloneRat(d.CashCNY),
			hasTotal:        d.TotalAssetsCNY != nil && d.Quality != QualityPending && d.Quality != QualityFuture,
			quality:         d.Quality,
			notes:           append([]string(nil), d.EvidenceNotes...),
			isOrigin:        d.IsOriginAnchor,
			isCarryForward:  d.IsCarryForward,
			opening:         cloneRat(d.OpeningAssetsCNY),
			openingKnown:    d.OpeningKnown && d.OpeningAssetsCNY != nil,
			calendarOpening: d.calendarOpening,
		}
		if nd.quality == "" {
			if nd.hasTotal {
				nd.quality = QualityVerified
			} else {
				nd.quality = QualityPending
			}
		}
		if !nd.hasTotal {
			nd.total = nil
		}
		dayMap[dateStr] = nd
	}

	if len(dayMap) == 0 {
		return out
	}

	var minDate, maxDate string
	for k := range dayMap {
		if minDate == "" || k < minDate {
			minDate = k
		}
		if maxDate == "" || k > maxDate {
			maxDate = k
		}
	}
	// Densify through the latest day supplied by the caller.
	startD, _ := ParseBeijingDate(minDate)
	endD, _ := ParseBeijingDate(maxDate)

	flows := normalizePerformanceFlows(in.CashFlows)
	capital := newInvestedCapital(in.OpeningNetInvestedCNY, flows)

	// Build contiguous daily sequence [minDate .. maxDate].
	var dense []normalizedDay
	for cur := startD; !cur.After(endD); cur = cur.AddDate(0, 0, 1) {
		key := cur.Format("2006-01-02")
		if nd, ok := dayMap[key]; ok {
			dense = append(dense, nd)
		} else {
			dStart, dEnd, _ := DayWindow(key)
			dense = append(dense, normalizedDay{
				date:          key,
				dayStart:      dStart,
				dayEnd:        dEnd,
				effectiveFrom: dStart,
				quality:       QualityPending,
				notes:         []string{"缺少当日估值记录"},
			})
		}
	}

	// Determine the earliest verifiable cumulative baseline (origin).
	originIdx := -1
	var originStart time.Time
	var originAssets *big.Rat
	var originEstimated bool
	for i := range dense {
		if dense[i].openingKnown {
			originIdx = i
			originStart = dense[i].effectiveFrom
			originAssets = cloneRat(dense[i].opening)
			originEstimated = dense[i].quality == QualityEstimate
			break
		}
		if dense[i].hasTotal {
			originIdx = i
			// When a baseline day provides a valid closing valuation without an explicit opening before flows,
			// the cumulative baseline starts at that day's valuation timestamp.
			if !dense[i].valuedAt.IsZero() && !dense[i].valuedAt.Before(dense[i].dayStart) && dense[i].valuedAt.Before(dense[i].dayEnd) {
				originStart = dense[i].valuedAt
			} else {
				originStart = dense[i].dayEnd
			}
			originAssets = cloneRat(dense[i].total)
			originEstimated = dense[i].quality == QualityEstimate
			break
		}
	}
	if originIdx >= 0 {
		out.OriginDate = dense[originIdx].date
		out.OriginAt = originStart.In(beijingLoc).Format("2006-01-02 15:04:05 -07:00")
	}

	// Compute Daily PerformancePoints.
	dailyByDate := make(map[string]PerformancePoint, len(dense))
	for i, nd := range dense {
		isToday := nd.date == todayStr
		dayEndEval := effectiveDayEvalEnd(nd, nowCST)
		periodStart := nd.effectiveFrom
		if nd.calendarOpening != nil {
			periodStart = nd.calendarOpening.at
		}
		dayFlows, inflowSum := flowsInWindow(flows, periodStart, dayEndEval)
		pt := PerformancePoint{
			Key:               nd.date,
			Label:             nd.date[5:],
			StartDate:         nd.date,
			EndDate:           nd.date,
			InProgress:        isToday,
			IsOrigin:          nd.isOrigin && i == originIdx,
			HasGap:            !nd.hasTotal,
			ExternalInflowCNY: RatFloatRounded(inflowSum, 2),
			Quality:           nd.quality,
			ValuationQuality:  nd.quality,
			IsCarryForward:    nd.isCarryForward,
			PeriodFlowUnknown: inflowSum == nil,
			EvidenceNotes:     append([]string(nil), nd.notes...),
			FlowCount:         len(dayFlows),
		}
		if !nd.valuedAt.IsZero() {
			pt.ValuedAt = nd.valuedAt.Format("2006-01-02 15:04:05 -07:00")
		}
		if isToday {
			if !nd.valuedAt.IsZero() {
				pt.AsOfText = "截至 " + nd.valuedAt.Format("15:04")
			} else {
				pt.AsOfText = "截至今日"
			}
		}
		if nd.posMV != nil {
			v := RatFloatRounded(nd.posMV, 2)
			pt.PositionsMVCNY = &v
		}
		if nd.cash != nil {
			v := RatFloatRounded(nd.cash, 2)
			pt.CashCNY = &v
		}
		if nd.hasTotal {
			v := RatFloatRounded(nd.total, 2)
			pt.ClosingAssetsCNY = &v
			capital.setAccountPerformance(&pt, nd.total, dayEndEval)
		}

		// Determine day's opening balance & period metrics.
		var dayOpen *big.Rat
		var dayOpenKnown, dayOpenEst bool
		if open := nd.calendarOpening; open != nil {
			dayOpen, dayOpenKnown, dayOpenEst = open.assets, open.assets != nil, open.estimated
			pt.PeriodOpeningSource = open.source
		} else if nd.openingKnown {
			dayOpen = cloneRat(nd.opening)
			dayOpenKnown = true
			dayOpenEst = nd.quality == QualityEstimate
		} else if i > 0 && dense[i-1].hasTotal {
			dayOpen = cloneRat(dense[i-1].total)
			dayOpenKnown = true
			dayOpenEst = dense[i-1].quality == QualityEstimate
		}
		if dayOpenKnown {
			v := RatFloatRounded(dayOpen, 2)
			pt.OpeningAssetsCNY = &v
			pt.PeriodStartAt = periodStart.In(beijingLoc).Format("2006-01-02 15:04:05 -07:00")
		}
		pt.CumFlowUnknown = true
		if originIdx >= 0 && i >= originIdx {
			pt.CumOpeningAssetsCNY = roundedPerformanceAmount(originAssets)
			_, cumIn := flowsInWindow(flows, originStart, dayEndEval)
			pt.CumInflowCNY = RatFloatRounded(cumIn, 2)
			pt.CumFlowUnknown = cumIn == nil
		}

		isAnchorOnly := nd.isOrigin && i == originIdx && nd.hasTotal && len(dayFlows) == 0 && (!dayOpenKnown || dayOpen.Cmp(nd.total) == 0)
		if isAnchorOnly && nd.calendarOpening == nil && pt.OpeningAssetsCNY == nil && pt.ClosingAssetsCNY != nil {
			v := *pt.ClosingAssetsCNY
			pt.OpeningAssetsCNY = &v
		}

		if dayOpenKnown && nd.hasTotal && (!isAnchorOnly || nd.calendarOpening != nil) {
			res := computeWindowMetrics(periodStart, dayEndEval, dayOpen, dayOpenEst, nd.total, nd.quality == QualityEstimate, flows, true)
			pt.PeriodPnLCNY, pt.PeriodReturnPct, pt.PeriodMethod = windowValues(res)
			pt.PeriodEstimated = res.pnl != nil && res.estimated
			if (res.method == MethodDietz || dayOpenEst) && pt.Quality != QualityPending {
				pt.Quality = QualityEstimate
			}
		}
		if isAnchorOnly && !pt.CumFlowUnknown && pt.PeriodMethod == MethodNone {
			zeroF := 0.0
			pt.CumPnLCNY = &zeroF
			pt.CumReturnPct = &zeroF
			pt.CumMethod = MethodTWR
			pt.CumEstimated = originEstimated
			pt.StatusBadge = buildBadge(pt.Quality, pt.PeriodMethod, pt.AsOfText, true)
			pt.MethodNote = "期初基准起点"
		} else {
			// Cumulative from origin to this day's end.
			if originIdx >= 0 && i >= originIdx && nd.hasTotal && !pt.CumFlowUnknown {
				if !dayEndEval.After(originStart) && len(dayFlows) == 0 {
					zeroF := 0.0
					pt.CumPnLCNY = &zeroF
					pt.CumReturnPct = &zeroF
					pt.CumMethod = MethodTWR
					pt.IsOrigin = true
					pt.CumEstimated = originEstimated
				} else {
					res := computeWindowMetrics(originStart, dayEndEval, originAssets, originEstimated, nd.total, nd.quality == QualityEstimate, flows, true)
					pt.CumPnLCNY, pt.CumReturnPct, pt.CumMethod = windowValues(res)
					pt.CumEstimated = res.estimated
					if res.method == MethodDietz && pt.Quality != QualityPending {
						pt.Quality = QualityEstimate
					}
				}
			}
			pt.StatusBadge = buildBadge(pt.Quality, preferMethod(pt.CumMethod, pt.PeriodMethod), pt.AsOfText, pt.IsOrigin)
			pt.MethodNote = buildMethodNote(pt.Quality, pt.PeriodMethod, pt.CumMethod)
		}

		if pt.Quality == QualityEstimate {
			out.Estimated = true
		}
		if pt.Quality == QualityPending {
			out.HasPendingGaps = true
		}
		out.Daily = append(out.Daily, pt)
		dailyByDate[nd.date] = pt
	}

	// Group Weekly and Monthly views directly from natural calendar boundaries.
	out.Windows = buildPerformanceWindows(dense, out.Daily, flows, originIdx, originStart, nowCST)
	out.Weekly = buildPeriodSeries(dense, dailyByDate, flows, originIdx, originStart, originAssets, originEstimated, nowCST, false, &out)
	out.Monthly = buildPeriodSeries(dense, dailyByDate, flows, originIdx, originStart, originAssets, originEstimated, nowCST, true, &out)
	return out
}

func performanceWindowStarts(now time.Time) map[string]time.Time {
	year, month, day := now.In(beijingLoc).Date()
	midnight := time.Date(year, month, day, 0, 0, 0, 0, beijingLoc)
	return map[string]time.Time{
		"w1":  midnight.AddDate(0, 0, -6),
		"m1":  midnight.AddDate(0, 0, -29),
		"m3":  midnight.AddDate(0, 0, -89),
		"ytd": time.Date(year, time.January, 1, 0, 0, 0, 0, beijingLoc),
	}
}

func buildPerformanceWindows(
	dense []normalizedDay, daily []PerformancePoint, flows []CashFlowInput,
	originIdx int, originStart, now time.Time,
) map[string]PerformanceWindow {
	windows := make(map[string]PerformanceWindow, 4)
	for name, requested := range performanceWindowStarts(now) {
		requestedDate := ToBeijingDate(requested)
		first := sort.Search(len(dense), func(i int) bool { return dense[i].date >= requestedDate })
		start := performanceOpening{at: requested, source: openingMissing}
		explicitlyMissing := first < len(dense) && dense[first].date == requestedDate &&
			dense[first].calendarOpening != nil && dense[first].calendarOpening.source == openingMissing
		useOrigin := originIdx >= 0 && (requested.Before(originStart) || (requested.Equal(originStart) && !explicitlyMissing))
		var openingAmount *float64
		switch {
		case useOrigin:
			start.at, start.source = originStart, "origin"
			openingAmount = daily[originIdx].CumOpeningAssetsCNY
			first = max(first, originIdx)
		case first < len(dense) && dense[first].date == requestedDate:
			nd := dense[first]
			switch {
			case nd.calendarOpening != nil:
				start = *nd.calendarOpening
			case nd.openingKnown && nd.effectiveFrom.Equal(requested):
				start.assets, start.estimated, start.source = nd.opening, nd.quality == QualityEstimate, openingMidnight
			case first > 0 && dense[first-1].hasTotal:
				// A legacy valuation without ledger evidence can still use the preceding mark as an estimate.
				start.assets, start.estimated, start.source = dense[first-1].total, true, openingPrevious
			}
			openingAmount = roundedPerformanceAmount(start.assets)
		}
		window := PerformanceWindow{
			RequestedStartDate: requestedDate,
			EffectiveStartAt:   start.at.Format("2006-01-02 15:04:05 -07:00"),
			OpeningAssetsCNY:   openingAmount,
			OpeningSource:      start.source,
			Points:             make(map[string]PerformanceWindowPoint, len(dense)-first),
		}
		windowFlows := flowSlice(flows, start.at, effectiveDayEvalEnd(dense[len(dense)-1], now))
		for i := first; i < len(dense); i++ {
			nd := dense[i]
			var point PerformanceWindowPoint
			if useOrigin {
				pt := daily[i]
				point.PnLCNY, point.ReturnPct, point.Method, point.Estimated = pt.CumPnLCNY, pt.CumReturnPct, pt.CumMethod, pt.CumEstimated
				if !pt.CumFlowUnknown {
					point.NetFlowCNY = &pt.CumInflowCNY
				}
			} else {
				end := effectiveDayEvalEnd(nd, now)
				if start.assets != nil && nd.hasTotal {
					result := computeWindowMetrics(start.at, end, start.assets, start.estimated, nd.total, nd.quality == QualityEstimate, windowFlows, true)
					point.PnLCNY, point.ReturnPct, point.Method = windowValues(result)
					point.NetFlowCNY = roundedPerformanceAmount(result.netInflow)
					point.Estimated = result.pnl != nil && result.estimated
				} else {
					_, net := flowsInWindow(windowFlows, start.at, end)
					point.NetFlowCNY = roundedPerformanceAmount(net)
				}
			}
			window.Points[nd.date] = point
		}
		windows[name] = window
	}
	return windows
}

// computeTodayIntraday computes today's intraday curve points in Asia/Shanghai, preserving
// daily opening/prev-close as Period baseline and earliest verifiable origin for Cumulative metrics.
func computeTodayIntraday(
	todayStr string,
	originStart time.Time,
	originAssets *big.Rat,
	originEstimated bool,
	opening performanceOpening,
	samples []IntradayValuationInput,
	flows []CashFlowInput,
	openingNetInvested *big.Rat,
) []PerformancePoint {
	sorted := make([]IntradayValuationInput, 0, len(samples))
	for _, s := range samples {
		if s.TotalAssetsCNY == nil || s.At.IsZero() || s.Quality == QualityPending || s.Quality == QualityFuture {
			continue
		}
		cp := s
		cp.At = s.At.In(beijingLoc).Truncate(time.Second)
		if cp.Quality == "" {
			cp.Quality = QualityVerified
		}
		if ToBeijingDate(cp.At) != todayStr {
			continue
		}
		sorted = append(sorted, cp)
	}
	if len(sorted) == 0 {
		return nil
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].At.Before(sorted[j].At)
	})
	unique := sorted[:0]
	for _, sample := range sorted {
		if len(unique) > 0 && unique[len(unique)-1].At.Equal(sample.At) {
			unique[len(unique)-1] = sample
		} else {
			unique = append(unique, sample)
		}
	}
	sorted = unique

	normFlows := normalizePerformanceFlows(flows)
	capital := newInvestedCapital(openingNetInvested, normFlows)

	_, dayEnd, _ := DayWindow(todayStr)
	var openValF, cumOpenValF *float64
	var periodStartAt string
	if opening.assets != nil {
		value := RatFloatRounded(opening.assets, 2)
		openValF = &value
		periodStartAt = opening.at.In(beijingLoc).Format("2006-01-02 15:04:05 -07:00")
	}
	if originAssets != nil {
		value := RatFloatRounded(originAssets, 2)
		cumOpenValF = &value
	}
	out := make([]PerformancePoint, 0, len(sorted))
	for i, s := range sorted {
		isLast := i == len(sorted)-1
		evalEnd := s.At.Truncate(time.Second).Add(time.Second)
		if evalEnd.After(dayEnd) {
			evalEnd = dayEnd
		}
		_, dayIn := flowsInWindow(normFlows, opening.at, evalEnd)
		var pRes, cRes windowCalcResult
		if opening.assets != nil && evalEnd.After(opening.at) {
			pRes = computeWindowMetrics(opening.at, evalEnd, opening.assets, opening.estimated, s.TotalAssetsCNY, s.Quality == QualityEstimate, normFlows, true)
		}
		var cumIn *big.Rat
		if originAssets != nil && !originStart.IsZero() && evalEnd.After(originStart) {
			_, cumIn = flowsInWindow(normFlows, originStart, evalEnd)
			cRes = computeWindowMetrics(originStart, evalEnd, originAssets, originEstimated, s.TotalAssetsCNY, s.Quality == QualityEstimate, normFlows, true)
		}
		pPnLF, pRetF, pMethod := windowValues(pRes)
		cumPnLF, cumRetF, cumMethod := windowValues(cRes)

		q := s.Quality
		if pRes.method == MethodDietz || cumMethod == MethodDietz || (pPnLF != nil && opening.estimated) {
			q = QualityEstimate
		}
		closingF := RatFloatRounded(s.TotalAssetsCNY, 2)
		asOf := ""
		if isLast {
			asOf = "截至 " + s.At.Format("15:04")
		}
		pt := PerformancePoint{
			Key:                 s.At.Format("2006-01-02 15:04:05"),
			Label:               s.At.Format("15:04"),
			StartDate:           todayStr,
			EndDate:             todayStr,
			ValuedAt:            s.At.Format("2006-01-02 15:04:05 -07:00"),
			AsOfText:            asOf,
			InProgress:          isLast,
			OpeningAssetsCNY:    openValF,
			CumOpeningAssetsCNY: cumOpenValF,
			PeriodStartAt:       periodStartAt,
			PeriodOpeningSource: opening.source,
			ClosingAssetsCNY:    &closingF,
			ExternalInflowCNY:   RatFloatRounded(dayIn, 2),
			CumInflowCNY:        RatFloatRounded(cumIn, 2),
			PeriodPnLCNY:        pPnLF,
			CumPnLCNY:           cumPnLF,
			PeriodReturnPct:     pRetF,
			CumReturnPct:        cumRetF,
			PeriodMethod:        pMethod,
			CumMethod:           cumMethod,
			Quality:             q,
			ValuationQuality:    s.Quality,
			PeriodEstimated:     pRes.pnl != nil && pRes.estimated,
			CumEstimated:        cRes.pnl != nil && cRes.estimated,
			PeriodFlowUnknown:   dayIn == nil,
			CumFlowUnknown:      cumIn == nil,
			StatusBadge:         buildBadge(q, preferMethod(cumMethod, pRes.method), asOf, false),
			MethodNote:          buildMethodNote(q, pRes.method, cumMethod),
		}
		if s.PositionsMVCNY != nil {
			v := RatFloatRounded(s.PositionsMVCNY, 2)
			pt.PositionsMVCNY = &v
		}
		if s.CashCNY != nil {
			v := RatFloatRounded(s.CashCNY, 2)
			pt.CashCNY = &v
		}
		capital.setAccountPerformance(&pt, s.TotalAssetsCNY, evalEnd)
		out = append(out, pt)
	}
	return out
}

// Keep the live endpoint on the exact account summary numbers. Stored
// valuations are rounded to cents; the summary uses unrounded market values.
func (p *PortfolioPerformance) applyCurrentAccountSummary(summary SummarySnapshot, at time.Time) {
	if summary.TotalAssetsCNY == nil {
		return
	}
	stamp := at.In(beijingLoc).Format("2006-01-02 15:04:05 -07:00")
	var accountPnL *float64
	if summary.TotalLossCNY != nil {
		value := -*summary.TotalLossCNY
		accountPnL = &value
	}
	apply := func(pt *PerformancePoint) {
		if pt.ValuedAt == stamp && pt.ClosingAssetsCNY != nil && *pt.ClosingAssetsCNY == *summary.TotalAssetsCNY {
			pt.NetInvestedCNY = summary.NetInvestedCNY
			pt.AccountPnLCNY = accountPnL
			pt.AccountReturnPct = summary.TotalReturnPct
		}
	}
	for _, series := range [][]PerformancePoint{p.Today, p.Daily, p.Weekly, p.Monthly} {
		if len(series) == 0 {
			continue
		}
		end := &series[len(series)-1]
		apply(end)
		for i := range end.Days {
			apply(&end.Days[i])
		}
	}
}

func buildPeriodSeries(
	dense []normalizedDay,
	dailyByDate map[string]PerformancePoint,
	flows []CashFlowInput,
	originIdx int,
	originStart time.Time,
	originAssets *big.Rat,
	originEstimated bool,
	now time.Time,
	monthly bool,
	summary *PortfolioPerformance,
) []PerformancePoint {
	todayStr := ToBeijingDate(now)
	type bucket struct {
		key       string
		label     string
		startDate string
		endDate   string
		winStart  time.Time
		winEnd    time.Time
	}
	var order []string
	buckets := make(map[string]bucket)

	for _, nd := range dense {
		var k, sd, ed, label string
		var ws, we time.Time
		if monthly {
			k, sd, ed, ws, we, _ = MonthWindow(nd.date)
			label = k
		} else {
			k, sd, ed, ws, we, _ = WeekWindow(nd.date)
			label = sd[5:] + "~" + ed[5:]
		}
		if _, exists := buckets[k]; !exists {
			order = append(order, k)
			buckets[k] = bucket{key: k, label: label, startDate: sd, endDate: ed, winStart: ws, winEnd: we}
		}
	}

	denseIdx := make(map[string]int, len(dense))
	for i, nd := range dense {
		denseIdx[nd.date] = i
	}

	res := make([]PerformancePoint, 0, len(order))
	for _, k := range order {
		b := buckets[k]
		inProgress := todayStr >= b.startDate && todayStr <= b.endDate

		// Collect full calendar days (Mon-Sun or 1st-lastDay) for click-to-expand daily drilldown.
		var drillDays []PerformancePoint
		firstDay, _ := ParseBeijingDate(b.startDate)
		lastDay, _ := ParseBeijingDate(b.endDate)
		for cur := firstDay; !cur.After(lastDay); cur = cur.AddDate(0, 0, 1) {
			ds := cur.Format("2006-01-02")
			if dp, ok := dailyByDate[ds]; ok {
				drillDays = append(drillDays, dp)
			} else if ds > todayStr {
				drillDays = append(drillDays, PerformancePoint{
					Key:       ds,
					Label:     ds[5:],
					StartDate: ds,
					EndDate:   ds,
					Future:    true,
					Quality:   QualityFuture,
				})
			} else {
				// Before origin date -> leave blank without pending flag.
				q := QualityPending
				badge := "待补"
				if summary.OriginDate != "" && ds < summary.OriginDate {
					q = QualityFuture
					badge = ""
				}
				drillDays = append(drillDays, PerformancePoint{
					Key:         ds,
					Label:       ds[5:],
					StartDate:   ds,
					EndDate:     ds,
					Quality:     q,
					StatusBadge: badge,
				})
			}
		}

		// Find effective start/end bounds within dense records for this period.
		effStart := b.winStart
		var pOpen *big.Rat
		var pOpenKnown, pOpenEst bool
		prevDayStr := firstDay.AddDate(0, 0, -1).Format("2006-01-02")
		var openingSource string
		startIdx, hasStart := denseIdx[b.startDate]
		if hasStart && dense[startIdx].calendarOpening != nil && dense[startIdx].calendarOpening.assets != nil {
			open := dense[startIdx].calendarOpening
			effStart, pOpen, pOpenKnown, pOpenEst = open.at, open.assets, open.assets != nil, open.estimated
			openingSource = open.source
		} else if originIdx >= 0 && dense[originIdx].date >= b.startDate && dense[originIdx].date <= b.endDate {
			// Origin begins inside this week/month.
			effStart = originStart
			pOpen = cloneRat(originAssets)
			pOpenKnown = true
			pOpenEst = originEstimated
		} else if idx, ok := denseIdx[prevDayStr]; ok && dense[idx].hasTotal {
			pOpen = cloneRat(dense[idx].total)
			pOpenKnown = true
			pOpenEst = dense[idx].quality == QualityEstimate
		}

		// Period closing uses the actual end of the period (endDate if covered, or latest recorded date if inProgress).
		// If today / period end is missing (`pending`), do not silently substitute an older closing date as period end!
		targetEndDate := b.endDate
		if inProgress && todayStr < targetEndDate {
			targetEndDate = todayStr
		}
		if len(dense) > 0 && dense[len(dense)-1].date < targetEndDate {
			targetEndDate = dense[len(dense)-1].date
		}

		var endND *normalizedDay
		var hasPendingInside bool
		var closedCount, estCount, verifiedCount int
		for cur := firstDay; !cur.After(lastDay); cur = cur.AddDate(0, 0, 1) {
			ds := cur.Format("2006-01-02")
			if ds > targetEndDate {
				continue
			}
			if idx, ok := denseIdx[ds]; ok {
				if !dense[idx].hasTotal {
					if originIdx >= 0 && idx >= originIdx {
						hasPendingInside = true
					}
					continue
				}
				switch dense[idx].quality {
				case QualityEstimate:
					estCount++
				case QualityClosed:
					closedCount++
				case QualityVerified:
					verifiedCount++
				}
			} else if summary.OriginDate != "" && ds >= summary.OriginDate {
				hasPendingInside = true
			}
		}
		if idx, ok := denseIdx[targetEndDate]; ok && dense[idx].hasTotal {
			cp := dense[idx]
			endND = &cp
		}

		pt := PerformancePoint{
			Key:                 b.key,
			Label:               b.label,
			StartDate:           b.startDate,
			EndDate:             b.endDate,
			InProgress:          inProgress,
			HasGap:              hasPendingInside || endND == nil,
			Days:                drillDays,
			Quality:             QualityPending,
			ValuationQuality:    QualityPending,
			CumFlowUnknown:      true,
			PeriodOpeningSource: openingSource,
		}
		if inProgress {
			pt.AsOfText = "截至今日"
		}
		if pOpenKnown {
			v := RatFloatRounded(pOpen, 2)
			pt.OpeningAssetsCNY = &v
			pt.PeriodStartAt = effStart.In(beijingLoc).Format("2006-01-02 15:04:05 -07:00")
			pt.PeriodOpeningSource = openingSource
		}

		// Period flows inside [effStart, evalEnd)
		evalEnd := b.winEnd
		if idx, ok := denseIdx[targetEndDate]; ok {
			evalEnd = effectiveDayEvalEnd(dense[idx], now)
		}
		pFlows, pInflow := flowsInWindow(flows, effStart, evalEnd)
		pt.ExternalInflowCNY = RatFloatRounded(pInflow, 2)
		pt.FlowCount = len(pFlows)
		pt.PeriodFlowUnknown = pInflow == nil
		if originIdx >= 0 && targetEndDate >= dense[originIdx].date {
			pt.CumOpeningAssetsCNY = roundedPerformanceAmount(originAssets)
			_, cumIn := flowsInWindow(flows, originStart, evalEnd)
			pt.CumInflowCNY = RatFloatRounded(cumIn, 2)
			pt.CumFlowUnknown = cumIn == nil
		}

		if endND != nil {
			pt.ValuationQuality = endND.quality
			pt.IsCarryForward = endND.isCarryForward
			closingF := RatFloatRounded(endND.total, 2)
			pt.ClosingAssetsCNY = &closingF
			dailyClose := dailyByDate[targetEndDate]
			pt.NetInvestedCNY = dailyClose.NetInvestedCNY
			pt.AccountPnLCNY = dailyClose.AccountPnLCNY
			pt.AccountReturnPct = dailyClose.AccountReturnPct
			if endND.posMV != nil {
				v := RatFloatRounded(endND.posMV, 2)
				pt.PositionsMVCNY = &v
			}
			if endND.cash != nil {
				v := RatFloatRounded(endND.cash, 2)
				pt.CashCNY = &v
			}
			if !endND.valuedAt.IsZero() {
				pt.ValuedAt = endND.valuedAt.Format("2006-01-02 15:04:05 -07:00")
			}

			switch {
			case estCount > 0 || endND.quality == QualityEstimate:
				pt.Quality = QualityEstimate
			case verifiedCount > 0:
				pt.Quality = QualityVerified
			case closedCount > 0:
				pt.Quality = QualityClosed
			default:
				pt.Quality = endND.quality
			}

			if pOpenKnown {
				// If anchor day alone and zero change/flows on anchor-only start? Only true on single anchor day before further days.
				pRes := computeWindowMetrics(effStart, evalEnd, pOpen, pOpenEst, endND.total, endND.quality == QualityEstimate, flows, true)
				pt.PeriodPnLCNY, pt.PeriodReturnPct, pt.PeriodMethod = windowValues(pRes)
				pt.PeriodEstimated = pRes.pnl != nil && pRes.estimated
				if pRes.method == MethodDietz || pOpenEst {
					pt.Quality = QualityEstimate
				}
			}

			// Use the same origin calculation as the matching daily endpoint.
			pt.CumPnLCNY = dailyClose.CumPnLCNY
			pt.CumReturnPct = dailyClose.CumReturnPct
			pt.CumMethod = dailyClose.CumMethod
			pt.CumEstimated = dailyClose.CumEstimated
			pt.IsOrigin = dailyClose.IsOrigin
			if pt.CumMethod == MethodDietz {
				pt.Quality = QualityEstimate
			}
			pt.EvidenceNotes = append([]string(nil), endND.notes...)
		} else {
			pt.EvidenceNotes = []string{"期末估值缺失"}
		}

		if pt.Quality == QualityEstimate {
			summary.Estimated = true
		}
		if pt.Quality == QualityPending {
			summary.HasPendingGaps = true
		}
		pt.StatusBadge = buildBadge(pt.Quality, preferMethod(pt.CumMethod, pt.PeriodMethod), pt.AsOfText, pt.IsOrigin)
		pt.MethodNote = buildMethodNote(pt.Quality, pt.PeriodMethod, pt.CumMethod)
		res = append(res, pt)
	}
	return res
}

func effectiveDayEvalEnd(nd normalizedDay, now time.Time) time.Time {
	if nd.date < ToBeijingDate(now) {
		return nd.dayEnd
	}
	mark := nd.valuedAt
	if mark.IsZero() || !nd.hasTotal || mark.After(now) {
		mark = now
	}
	evalEnd := mark.Truncate(time.Second).Add(time.Second)
	if evalEnd.After(nd.dayEnd) {
		return nd.dayEnd
	}
	return evalEnd
}

func normalizePerformanceFlows(input []CashFlowInput) []CashFlowInput {
	flows := make([]CashFlowInput, 0, len(input))
	for _, flow := range input {
		if flow.At.IsZero() {
			continue
		}
		flow.At = flow.At.In(beijingLoc)
		if flow.NetAmountCNY != nil {
			if flow.PreKnown && !flow.PostKnown && flow.PreAssetsCNY != nil {
				flow.PostAssetsCNY = new(big.Rat).Add(flow.PreAssetsCNY, flow.NetAmountCNY)
				flow.PostKnown = true
			} else if flow.PostKnown && !flow.PreKnown && flow.PostAssetsCNY != nil {
				flow.PreAssetsCNY = new(big.Rat).Sub(flow.PostAssetsCNY, flow.NetAmountCNY)
				flow.PreKnown = true
			}
		}
		flows = append(flows, flow)
	}
	sort.SliceStable(flows, func(i, j int) bool {
		if flows[i].At.Equal(flows[j].At) {
			return flows[i].ID < flows[j].ID
		}
		return flows[i].At.Before(flows[j].At)
	})
	return flows
}

func flowSlice(flows []CashFlowInput, start, end time.Time) []CashFlowInput {
	if !end.After(start) {
		return nil
	}
	first := sort.Search(len(flows), func(i int) bool { return !flows[i].At.Before(start) })
	last := sort.Search(len(flows), func(i int) bool { return !flows[i].At.Before(end) })
	return flows[first:last]
}

func flowsInWindow(flows []CashFlowInput, start, end time.Time) ([]CashFlowInput, *big.Rat) {
	window := flowSlice(flows, start, end)
	sum := zeroRat()
	for _, f := range window {
		if f.NetAmountCNY == nil {
			return window, nil
		}
		sum.Add(sum, f.NetAmountCNY)
	}
	return window, sum
}

func roundedPerformanceAmount(amount *big.Rat) *float64 {
	if amount == nil {
		return nil
	}
	value := RatFloatRounded(amount, 2)
	return &value
}

func windowValues(result windowCalcResult) (pnl, returnPct *float64, method ReturnMethod) {
	if result.retPct != nil {
		value := RatFloat(result.retPct)
		returnPct = &value
	}
	return roundedPerformanceAmount(result.pnl), returnPct, result.method
}

func computeWindowMetrics(
	startTime, endTime time.Time,
	startAssets *big.Rat,
	startEstimated bool,
	endAssets *big.Rat,
	endEstimated bool,
	allFlows []CashFlowInput,
	allowDietz bool,
) windowCalcResult {
	winFlows, netInflow := flowsInWindow(allFlows, startTime, endTime)
	if netInflow == nil {
		return windowCalcResult{flowCount: len(winFlows)}
	}
	pnl := new(big.Rat).Sub(endAssets, startAssets)
	pnl.Sub(pnl, netInflow)

	out := windowCalcResult{
		netInflow: netInflow,
		pnl:       pnl,
		estimated: startEstimated || endEstimated,
		flowCount: len(winFlows),
	}

	// Group consecutive equal-timestamp flows into boundary batches.
	var batches []flowBatch
	for _, f := range winFlows {
		if n := len(batches); n > 0 && batches[n-1].at.Equal(f.At) {
			b := &batches[n-1]
			b.net = new(big.Rat).Add(b.net, f.NetAmountCNY)
			if f.PostKnown {
				b.post = cloneRat(f.PostAssetsCNY)
				b.postKnown = true
			} else if b.preKnown {
				b.post = new(big.Rat).Add(b.pre, b.net)
				b.postKnown = true
			}
			b.preEstimated = b.preEstimated || f.PreEstimated
			continue
		}
		b := flowBatch{
			at:           f.At,
			net:          cloneRat(f.NetAmountCNY),
			pre:          cloneRat(f.PreAssetsCNY),
			preKnown:     f.PreKnown && f.PreAssetsCNY != nil,
			preEstimated: f.PreEstimated,
			post:         cloneRat(f.PostAssetsCNY),
			postKnown:    f.PostKnown && f.PostAssetsCNY != nil,
		}
		if b.preKnown && !b.postKnown {
			b.post = new(big.Rat).Add(b.pre, b.net)
			b.postKnown = true
		} else if b.postKnown && !b.preKnown {
			b.pre = new(big.Rat).Sub(b.post, b.net)
			b.preKnown = true
		}
		batches = append(batches, b)
	}

	canTWR := true
	for _, b := range batches {
		if !b.preKnown || !b.postKnown {
			canTWR = false
			break
		}
	}

	if canTWR {
		curStart := cloneRat(startAssets)
		factor := big.NewRat(1, 1)
		hasActiveSubPeriod := false
		zeroDenomErr := false
		twrEst := out.estimated

		for _, b := range batches {
			if curStart.Sign() > 0 {
				sub := new(big.Rat).Quo(b.pre, curStart)
				factor.Mul(factor, sub)
				hasActiveSubPeriod = true
			} else if b.pre.Sign() != 0 {
				zeroDenomErr = true
				break
			}
			curStart = cloneRat(b.post)
			if b.preEstimated {
				twrEst = true
			}
		}

		if !zeroDenomErr {
			if curStart.Sign() > 0 {
				sub := new(big.Rat).Quo(endAssets, curStart)
				factor.Mul(factor, sub)
				hasActiveSubPeriod = true
			} else if endAssets.Sign() != 0 {
				zeroDenomErr = true
			}
		}

		if zeroDenomErr || !hasActiveSubPeriod {
			out.method = MethodZeroBase
			out.retPct = nil
			return out
		}
		retPct := new(big.Rat).Mul(new(big.Rat).Sub(factor, ratOne), rat100)
		out.method = MethodTWR
		out.retPct = retPct
		out.estimated = twrEst
		return out
	}

	if !allowDietz {
		out.method = MethodNone
		return out
	}

	// Modified Dietz fallback: R = PnL / (V0 + sum(W_j * CF_j))
	durNs := endTime.Sub(startTime).Nanoseconds()
	if durNs <= 0 {
		out.method = MethodNone
		return out
	}
	weightedFlows := zeroRat()
	for _, f := range winFlows {
		remNs := endTime.Sub(f.At).Nanoseconds()
		if remNs < 0 {
			remNs = 0
		}
		if remNs > durNs {
			remNs = durNs
		}
		w := big.NewRat(remNs, durNs)
		weightedFlows.Add(weightedFlows, new(big.Rat).Mul(f.NetAmountCNY, w))
	}
	avgCap := new(big.Rat).Add(startAssets, weightedFlows)
	if avgCap.Sign() <= 0 {
		out.method = MethodZeroBase
		out.retPct = nil
		return out
	}
	out.retPct = new(big.Rat).Mul(new(big.Rat).Quo(pnl, avgCap), rat100)
	out.method = MethodDietz
	out.estimated = true
	return out
}

func preferMethod(primary, secondary ReturnMethod) ReturnMethod {
	if primary != "" {
		return primary
	}
	return secondary
}

func buildBadge(q ValuationQuality, method ReturnMethod, asOf string, isOrigin bool) string {
	switch q {
	case QualityFuture:
		return ""
	case QualityPending:
		return "待补"
	case QualityClosed:
		if asOf != "" {
			return "休市 · " + asOf
		}
		return "休市"
	case QualityEstimate:
		if asOf != "" {
			return "估算 · " + asOf
		}
		return "估算"
	default:
		if method == MethodDietz {
			return "估算"
		}
		if isOrigin && asOf == "" {
			return "起点"
		}
		return asOf
	}
}

func buildMethodNote(q ValuationQuality, periodMethod, cumMethod ReturnMethod) string {
	m := preferMethod(cumMethod, periodMethod)
	switch m {
	case MethodDietz:
		return "Modified Dietz 估算（出入金缺少当时估值，按资金占用时间加权）"
	case MethodZeroBase:
		return "期初资金为空或本金归零，收益率按 — 显示"
	case MethodTWR:
		if q == QualityEstimate {
			return "时间加权（TWR，含缓存/基准/手工暂估资产）"
		}
		if q == QualityClosed {
			return "时间加权（TWR，相关市场休市沿用最近有效估值）"
		}
		return "时间加权（TWR）"
	default:
		if q == QualityPending {
			return "待补（缺少有效行情、汇率或历史日点）"
		}
		return ""
	}
}
