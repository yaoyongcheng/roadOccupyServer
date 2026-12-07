package svc

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"

	"roadoccupy.local/server/internal/core"
)

// buildSVG 对应 Java 的 buildSvg：地块 + 外围道路 + 路网 + 建筑名 + 外围路名。
func buildSVG(parcels []*Parcel, lines []*LineShape, proj *projector, viewW, viewH int, labels []MapLabel) string {
	var svg strings.Builder
	svg.Grow(48000)
	svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 `)
	svg.WriteString(strconv.Itoa(viewW))
	svg.WriteString(" ")
	svg.WriteString(strconv.Itoa(viewH))
	svg.WriteString(`"><rect width="`)
	svg.WriteString(strconv.Itoa(viewW))
	svg.WriteString(`" height="`)
	svg.WriteString(strconv.Itoa(viewH))
	svg.WriteString(`" fill="#EDEFF2"/>`)

	ordered := make([]*Parcel, len(parcels))
	copy(ordered, parcels)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].ZIndex < ordered[j].ZIndex })
	svg.WriteString(`<g stroke-linejoin="round">`)
	for _, parcel := range ordered {
		svg.WriteString(`<path d="`)
		svg.WriteString(pathOf(parcel.Projected))
		svg.WriteString(`" fill="`)
		svg.WriteString(parcel.Fill)
		svg.WriteString(`" stroke="`)
		svg.WriteString(parcel.Frame)
		svg.WriteString(`" stroke-width="`)
		svg.WriteString(fmtNum(parcel.FrameW))
		svg.WriteString(`"/>`)
	}
	svg.WriteString(`</g>`)

	svg.WriteString(`<g class="context-roads" fill="none" stroke-linecap="round" stroke-linejoin="round">`)
	for _, road := range contextRoads {
		line := polylineOf(road.Points, proj)
		width := road.WidthM * proj.scale
		svg.WriteString(`<polyline points="`)
		svg.WriteString(line)
		svg.WriteString(`" stroke="`)
		svg.WriteString(road.Casing)
		svg.WriteString(`" stroke-width="`)
		svg.WriteString(fmtNum(width + 1.6))
		svg.WriteString(`"/>`)
		svg.WriteString(`<polyline points="`)
		svg.WriteString(line)
		svg.WriteString(`" stroke="`)
		svg.WriteString(road.Fill)
		svg.WriteString(`" stroke-width="`)
		svg.WriteString(fmtNum(width))
		svg.WriteString(`"/>`)
	}
	svg.WriteString(`</g>`)

	svg.WriteString(`<g fill="none" stroke-linecap="round" stroke-linejoin="round">`)
	for _, line := range lines {
		width := roadWidth(line.Width)
		points := polylineOf(line.Pts, proj)
		svg.WriteString(`<polyline points="`)
		svg.WriteString(points)
		svg.WriteString(`" stroke="`)
		svg.WriteString(darken(line.Color, 0.92))
		svg.WriteString(`" stroke-width="`)
		svg.WriteString(fmtNum(width + 0.8))
		svg.WriteString(`"/>`)
		svg.WriteString(`<polyline points="`)
		svg.WriteString(points)
		svg.WriteString(`" stroke="`)
		svg.WriteString(line.Color)
		svg.WriteString(`" stroke-width="`)
		svg.WriteString(fmtNum(width))
		svg.WriteString(`"/>`)
	}
	svg.WriteString(`</g>`)

	svg.WriteString(`<g class="labels" fill="`)
	svg.WriteString(LabelColor)
	svg.WriteString(`" font-family="`)
	svg.WriteString(LabelFont)
	svg.WriteString(`" font-size="`)
	svg.WriteString(fmtNum(LabelSize))
	svg.WriteString(`" font-weight="500" text-anchor="middle">`)
	for _, label := range labels {
		svg.WriteString(`<text class="bld-label" x="`)
		svg.WriteString(fmtNum(label.X))
		svg.WriteString(`" y="`)
		svg.WriteString(fmtNum(core.Round1(label.Y + LabelSize*0.34)))
		svg.WriteString(`" font-size="`)
		svg.WriteString(fmtNum(LabelSize))
		svg.WriteString(`">`)
		svg.WriteString(label.Name)
		svg.WriteString(`</text>`)
	}
	svg.WriteString(`</g>`)

	svg.WriteString(contextLabels(proj, viewW, viewH))
	svg.WriteString(`</svg>`)
	return svg.String()
}

// contextLabels 外围道路路名：沿道路走向旋转，取折线中部，越界的文字夹回画面内。
func contextLabels(proj *projector, viewW, viewH int) string {
	var group strings.Builder
	for _, road := range contextRoads {
		if !road.Label || len(road.Points) < 2 {
			continue
		}
		mid := int(math.Floor(road.LabelAt*float64(len(road.Points)-1) + 0.5))
		cur := road.Points[mid]
		prev := road.Points[maxInt(0, mid-1)]
		next := road.Points[minInt(len(road.Points)-1, mid+1)]
		curX, curY := proj.view(cur[0], cur[1])
		prevX, prevY := proj.view(prev[0], prev[1])
		nextX, nextY := proj.view(next[0], next[1])
		x, y := curX, curY
		angle := toDegrees(math.Atan2(nextY-prevY, nextX-prevX))
		if angle > 90 || angle < -90 {
			angle += 180
		}
		x = math.Min(math.Max(x, 20), float64(viewW)-20)
		y = math.Min(math.Max(y, 14), float64(viewH)-12)
		group.WriteString(`<text x="`)
		group.WriteString(fmtNum(core.Round1(x)))
		group.WriteString(`" y="`)
		group.WriteString(fmtNum(core.Round1(y)))
		group.WriteString(`" font-size="7" transform="rotate(`)
		group.WriteString(fmtNum(core.Round1(angle)))
		group.WriteString(" ")
		group.WriteString(fmtNum(core.Round1(x)))
		group.WriteString(" ")
		group.WriteString(fmtNum(core.Round1(y)))
		group.WriteString(`)">`)
		group.WriteString(road.Name)
		group.WriteString(`</text>`)
	}
	if group.Len() == 0 {
		return ""
	}
	var svg strings.Builder
	svg.WriteString(`<g class="context-labels" fill="#5D6B7A" font-size="7" font-weight="600"`)
	svg.WriteString(` text-anchor="middle" font-family="-apple-system,BlinkMacSystemFont,'PingFang SC',`)
	svg.WriteString(`'Microsoft YaHei',sans-serif" paint-order="stroke" stroke="#FFFFFF"`)
	svg.WriteString(` stroke-width="1.6" stroke-linejoin="round">`)
	svg.WriteString(group.String())
	svg.WriteString(`</g>`)
	return svg.String()
}

// roadWidth 源系统 line_width（编辑器像素）→ 视口线宽：主路 9 与支路 3 分两档。
func roadWidth(sourceWidth int) float64 {
	if sourceWidth >= 9 {
		return 3.2
	}
	return 1.6
}

// hexOr 只接受 #RGB / #RRGGBB，其余（transparent、空）走兜底色。
func hexOr(value, fallback string) string {
	text := strings.TrimSpace(value)
	if len(text) != 4 && len(text) != 7 {
		return fallback
	}
	if text[0] != '#' {
		return fallback
	}
	for _, r := range text[1:] {
		if !isHexDigit(r) {
			return fallback
		}
	}
	return strings.ToUpper(text)
}

func isHexDigit(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
}

// borderOf 边框色：源系统给透明或与填充同色时，压深一档。
func borderOf(fill, frame string) string {
	value := hexOr(frame, "")
	if value == "" || value == "#FFFFFF" || strings.EqualFold(value, fill) {
		if fill == "none" {
			return "#DDE2E9"
		}
		return darken(fill, 0.9)
	}
	return value
}

func darken(hex string, factor float64) string {
	value := hexOr(hex, "#CCCCCC")
	if value == "" {
		value = "#CCCCCC"
	}
	value = value[1:]
	if len(value) == 3 {
		value = string([]byte{value[0], value[0], value[1], value[1], value[2], value[2]})
	}
	var out strings.Builder
	out.WriteString("#")
	for i := 0; i < 3; i++ {
		part, err := strconv.ParseInt(value[i*2:i*2+2], 16, 32)
		if err != nil {
			part = 0
		}
		scaled := int(math.Floor(float64(part)*factor + 0.5))
		if scaled < 0 {
			scaled = 0
		}
		if scaled > 255 {
			scaled = 255
		}
		out.WriteString(strings.ToUpper(hexByte(scaled)))
	}
	return out.String()
}

func hexByte(value int) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{digits[value>>4], digits[value&0xF]})
}

func pathOf(projected [][2]float64) string {
	var builder strings.Builder
	for i, pt := range projected {
		if i == 0 {
			builder.WriteString("M")
		} else {
			builder.WriteString("L")
		}
		builder.WriteString(fmtNum(pt[0]))
		builder.WriteString(" ")
		builder.WriteString(fmtNum(pt[1]))
		if i < len(projected)-1 {
			builder.WriteString(" ")
		}
	}
	builder.WriteString(" Z")
	return builder.String()
}

func polylineOf(pts [][2]float64, proj *projector) string {
	var builder strings.Builder
	for i, pt := range pts {
		if i > 0 {
			builder.WriteString(" ")
		}
		x, y := proj.view(pt[0], pt[1])
		builder.WriteString(fmtNum(core.Round1(x)))
		builder.WriteString(",")
		builder.WriteString(fmtNum(core.Round1(y)))
	}
	return builder.String()
}

/* ------------------------------ 源 JSON 访问 ------------------------------ */

// RawMap 一次完整的源系统地图快照（原始 JSON 对象，不含凭据）。
type RawMap struct {
	Polygons  []map[string]any
	Polylines []map[string]any
	Points    []map[string]any
}

// DecodeNodes 把源系统 data 数组解码成 map 集合（数字保留原文，便于 asText/asLong 对齐）。
func DecodeNodes(raw json.RawMessage) ([]map[string]any, error) {
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	var nodes []map[string]any
	if err := decoder.Decode(&nodes); err != nil {
		return nil, err
	}
	return nodes, nil
}

func jsonValue(node map[string]any, key string) any {
	value, ok := node[key]
	if !ok {
		return nil
	}
	return value
}

// jsonText 对应 JsonNode.asText(default)。
func jsonText(node map[string]any, key, fallback string) string {
	switch value := jsonValue(node, key).(type) {
	case nil:
		return fallback
	case string:
		return value
	case json.Number:
		return value.String()
	case bool:
		if value {
			return "true"
		}
		return "false"
	default:
		return fallback
	}
}

// jsonLong 对应 JsonNode.asLong(0)。
func jsonLong(node map[string]any, key string) int64 {
	switch value := jsonValue(node, key).(type) {
	case json.Number:
		parsed, err := value.Int64()
		if err == nil {
			return parsed
		}
		if floatValue, ferr := value.Float64(); ferr == nil {
			return int64(math.Floor(floatValue + 0.5))
		}
	case string:
		trimmed := strings.TrimSpace(value)
		if parsed, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
			return parsed
		}
		if floatValue, err := strconv.ParseFloat(trimmed, 64); err == nil {
			return int64(math.Floor(floatValue + 0.5))
		}
	case float64:
		return int64(math.Floor(value + 0.5))
	}
	return 0
}

func jsonInt(node map[string]any, key string, fallback int) int {
	if jsonValue(node, key) == nil {
		return fallback
	}
	return int(jsonLong(node, key))
}

// jsonFloat 对应 JsonNode.asDouble(default)。
func jsonFloat(node map[string]any, key string, fallback float64) float64 {
	switch value := jsonValue(node, key).(type) {
	case json.Number:
		parsed, err := value.Float64()
		if err == nil {
			return parsed
		}
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err == nil {
			return parsed
		}
	case float64:
		return value
	}
	return fallback
}

// LabelsOf 把投影标签转成接口出参。
func LabelsOf(labels []MapLabel) []core.MapLabelVO {
	out := make([]core.MapLabelVO, 0, len(labels))
	for _, label := range labels {
		out = append(out, core.MapLabelVO{Name: label.Name, X: label.X, Y: label.Y, W: label.W, H: label.H})
	}
	return out
}
