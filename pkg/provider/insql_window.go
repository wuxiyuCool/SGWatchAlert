package provider

import (
	"math"
	"strings"
	"sync"
	"time"
)

type insqlRow struct {
	DateTime time.Time
	TagName  string
	Value    float64
	Quality  int
}

func parseInSQLRows(rows []insqlRow) []Metrics {
	result := make([]Metrics, 0, len(rows))
	for _, row := range rows {
		if math.IsNaN(row.Value) || math.IsInf(row.Value, 0) || row.Quality != 0 || row.TagName == "" {
			continue
		}

		// 约定 tag 名前缀为 "<产线>_<区域>_<设备>_..."，取第三段作为设备名；无足够信息时留空。
		deviceName := ""
		parts := strings.Split(strings.Split(row.TagName, ".")[0], "_")
		if len(parts) >= 3 {
			deviceName = parts[2]
		}

		result = append(result, Metrics{
			Name: row.TagName,
			Labels: map[string]any{
				"tag_name":    row.TagName,
				"device_name": deviceName,
			},
			Value:     row.Value,
			Timestamp: row.DateTime.UnixMilli(),
		})
	}
	return result
}

type ringWindow struct {
	mu       sync.Mutex
	capacity int
	items    []Metrics
}

func newRingWindow(capacity int) *ringWindow {
	return &ringWindow{capacity: capacity, items: make([]Metrics, 0, capacity)}
}

func (w *ringWindow) Push(m Metrics) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if len(w.items) == w.capacity {
		copy(w.items, w.items[1:])
		w.items[w.capacity-1] = m
		return
	}
	w.items = append(w.items, m)
}

func (w *ringWindow) Snapshot() []Metrics {
	w.mu.Lock()
	defer w.mu.Unlock()

	out := make([]Metrics, len(w.items))
	copy(out, w.items)
	return out
}
