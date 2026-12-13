package cycle

import (
	"sort"
	"time"

	"appuntukmycewek/internal/db"
)

const dateLayout = "2006-01-02"

// PeriodCycle represents a grouped menstrual period and the cycle length until the next period.
type PeriodCycle struct {
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
	Duration    int    `json:"duration"`
	CycleLength int    `json:"cycle_length,omitempty"` // Days from this start_date to next start_date
}

// PhaseInfo describes the current menstrual cycle phase and educational insights.
type PhaseInfo struct {
	CycleDay        int    `json:"cycle_day"`
	PhaseName       string `json:"phase_name"`
	PregnancyChance string `json:"pregnancy_chance"`
	Summary         string `json:"summary"`
	SelfCareTip     string `json:"self_care_tip"`
}

// Prediction holds computed averages and upcoming dates.
type Prediction struct {
	AverageCycleLength  int        `json:"average_cycle_length"`
	AveragePeriodDays   int        `json:"average_period_days"`
	NextPeriodStart     string     `json:"next_period_start,omitempty"`
	NextPeriodEnd       string     `json:"next_period_end,omitempty"`
	PredictedPeriodDays []string   `json:"predicted_period_days"`
	FertileWindowDays   []string   `json:"fertile_window_days"`
	OvulationDay        string     `json:"ovulation_day,omitempty"`
	DaysUntilNextPeriod *int       `json:"days_until_next_period,omitempty"`
	CurrentPeriodDay    *int       `json:"current_period_day,omitempty"`
	CurrentPhase        *PhaseInfo `json:"current_phase,omitempty"`
}

// Analyze groups consecutive period days (allowing a 1-day gap within the same period)
// and computes cycle history and predictions.
func Analyze(logs []db.DailyLog, settings db.Settings, today time.Time) ([]PeriodCycle, Prediction) {
	var periodDates []time.Time
	for _, l := range logs {
		if !l.IsPeriod {
			continue
		}
		t, err := time.Parse(dateLayout, l.LogDate)
		if err != nil {
			continue
		}
		periodDates = append(periodDates, t)
	}

	sort.Slice(periodDates, func(i, j int) bool {
		return periodDates[i].Before(periodDates[j])
	})

	cycles := groupPeriods(periodDates)

	// Calculate cycle lengths between consecutive period starts.
	var cycleLengths []int
	var periodDurations []int
	for i := range cycles {
		periodDurations = append(periodDurations, cycles[i].Duration)
		if i+1 < len(cycles) {
			s1, _ := time.Parse(dateLayout, cycles[i].StartDate)
			s2, _ := time.Parse(dateLayout, cycles[i+1].StartDate)
			diff := int(s2.Sub(s1).Hours() / 24)
			if diff >= 15 && diff <= 60 {
				cycles[i].CycleLength = diff
				cycleLengths = append(cycleLengths, diff)
			}
		}
	}

	avgCycle := settings.DefaultCycleLength
	if avgCycle < 18 || avgCycle > 45 {
		avgCycle = 28
	}
	if len(cycleLengths) > 0 {
		avgCycle = averageInt(cycleLengths)
	}

	avgPeriod := settings.DefaultPeriodDays
	if avgPeriod < 2 || avgPeriod > 10 {
		avgPeriod = 5
	}
	if len(periodDurations) > 0 {
		avgPeriod = averageInt(periodDurations)
	}

	pred := Prediction{
		AverageCycleLength:  avgCycle,
		AveragePeriodDays:   avgPeriod,
		PredictedPeriodDays: []string{},
		FertileWindowDays:   []string{},
	}

	if len(cycles) == 0 {
		// Return cycles in reverse chronological order for UI display.
		return cycles, pred
	}

	latest := cycles[len(cycles)-1]
	latestStart, _ := time.Parse(dateLayout, latest.StartDate)
	latestEnd, _ := time.Parse(dateLayout, latest.EndDate)
	todayDate := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)

	// Check if currently on period (today is within latest period or within 1 day of latestEnd and ongoing).
	if !todayDate.Before(latestStart) && !todayDate.After(latestEnd) {
		dayNum := int(todayDate.Sub(latestStart).Hours()/24) + 1
		pred.CurrentPeriodDay = &dayNum
	}

	nextStart := latestStart.AddDate(0, 0, avgCycle)
	// If predicted start is already in the past, project forward by avgCycle.
	for nextStart.Before(todayDate) && pred.CurrentPeriodDay == nil {
		nextStart = nextStart.AddDate(0, 0, avgCycle)
	}

	nextEnd := nextStart.AddDate(0, 0, avgPeriod-1)
	pred.NextPeriodStart = nextStart.Format(dateLayout)
	pred.NextPeriodEnd = nextEnd.Format(dateLayout)

	daysUntil := int(nextStart.Sub(todayDate).Hours() / 24)
	pred.DaysUntilNextPeriod = &daysUntil

	for i := 0; i < avgPeriod; i++ {
		pred.PredictedPeriodDays = append(pred.PredictedPeriodDays, nextStart.AddDate(0, 0, i).Format(dateLayout))
	}

	// Standard luteal phase ~14 days before next period start.
	ovulation := nextStart.AddDate(0, 0, -14)
	pred.OvulationDay = ovulation.Format(dateLayout)
	for offset := -4; offset <= 1; offset++ {
		pred.FertileWindowDays = append(pred.FertileWindowDays, ovulation.AddDate(0, 0, offset).Format(dateLayout))
	}

	pred.CurrentPhase = buildPhaseInfo(todayDate, latestStart, ovulation, pred)

	// Reverse cycles so newest appears first in history.
	reversed := make([]PeriodCycle, len(cycles))
	for i := range cycles {
		reversed[i] = cycles[len(cycles)-1-i]
	}

	return reversed, pred
}

func groupPeriods(dates []time.Time) []PeriodCycle {
	if len(dates) == 0 {
		return nil
	}

	var cycles []PeriodCycle
	start := dates[0]
	end := dates[0]

	for i := 1; i < len(dates); i++ {
		gap := int(dates[i].Sub(end).Hours() / 24)
		// Same period if consecutive or at most 2 days apart (e.g. spotting gap).
		if gap <= 2 {
			end = dates[i]
			continue
		}
		cycles = append(cycles, PeriodCycle{
			StartDate: start.Format(dateLayout),
			EndDate:   end.Format(dateLayout),
			Duration:  int(end.Sub(start).Hours()/24) + 1,
		})
		start = dates[i]
		end = dates[i]
	}

	cycles = append(cycles, PeriodCycle{
		StartDate: start.Format(dateLayout),
		EndDate:   end.Format(dateLayout),
		Duration:  int(end.Sub(start).Hours()/24) + 1,
	})

	return cycles
}

func averageInt(nums []int) int {
	sum := 0
	for _, n := range nums {
		sum += n
	}
	return (sum + len(nums)/2) / len(nums)
}

func buildPhaseInfo(today, latestStart, ovulation time.Time, pred Prediction) *PhaseInfo {
	cycleDay := int(today.Sub(latestStart).Hours()/24) + 1
	if cycleDay < 1 {
		return nil
	}

	todayStr := today.Format(dateLayout)
	isFertile := false
	for _, d := range pred.FertileWindowDays {
		if d == todayStr {
			isFertile = true
			break
		}
	}

	if pred.CurrentPeriodDay != nil {
		return &PhaseInfo{
			CycleDay:        cycleDay,
			PhaseName:       "Fase Menstruasi",
			PregnancyChance: "Rendah",
			Summary:         "Dinding rahim sedang meluruh. Energi biasanya agak turun dan wajar kalau merasa sedikit kram atau cepat lelah.",
			SelfCareTip:     "Perbanyak minum air hangat, kompres perut kalau nyeri, dan kurangi aktivitas berat.",
		}
	}

	if todayStr == pred.OvulationDay {
		return &PhaseInfo{
			CycleDay:        cycleDay,
			PhaseName:       "Hari Ovulasi (Puncak Subur)",
			PregnancyChance: "Sangat Tinggi",
			Summary:         "Sel telur dilepaskan hari ini. Suhu tubuh bisa sedikit naik dan energi biasanya terasa lebih aktif.",
			SelfCareTip:     "Ini puncak masa subur. Jaga hidrasi dan perhatikan sinyal tubuhmu.",
		}
	}

	if isFertile {
		return &PhaseInfo{
			CycleDay:        cycleDay,
			PhaseName:       "Masa Subur (Jendela Ovulasi)",
			PregnancyChance: "Tinggi",
			Summary:         "Mendekati atau baru melewati ovulasi. Hormon estrogen sedang tinggi sehingga mood sering terasa lebih ceria.",
			SelfCareTip:     "Peluang kehamilan sedang tinggi pada hari-hari ini (perkiraan kalender).",
		}
	}

	if today.Before(ovulation) {
		return &PhaseInfo{
			CycleDay:        cycleDay,
			PhaseName:       "Fase Folikular",
			PregnancyChance: "Rendah - Sedang",
			Summary:         "Tubuh sedang bersiap menuju ovulasi. Biasanya stamina membaik, kulit terasa lebih segar, dan mood lebih stabil.",
			SelfCareTip:     "Waktu yang pas untuk olahraga ringan atau aktivitas produktif.",
		}
	}

	return &PhaseInfo{
		CycleDay:        cycleDay,
		PhaseName:       "Fase Luteal (Menjelang Haid)",
		PregnancyChance: "Rendah",
		Summary:         "Setelah ovulasi lewat, progesteron naik. Menjelang haid bisa muncul tanda PMS seperti sensitif, pegal, atau nafsu makan naik.",
		SelfCareTip:     "Kurangi kafein atau makanan terlalu asin, dan sempatkan istirahat cukup biar mood tetap nyaman.",
	}
}
