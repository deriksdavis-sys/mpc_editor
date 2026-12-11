package server

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"github.com/maxgarvey/mpc_editor/internal/db"
)

// Low-vision mode: one size control scales the whole UI, plus a high-contrast
// color layer (web/static/css/lowvision.css). The size is the base text size in
// px; style.css multiplies every font size by --ui-scale = size / 13, because
// 13 px is the stylesheet's body text size.
const (
	lowVisionDefaultOn   = true
	lowVisionDefaultSize = 28
	lowVisionMinSize     = 16
	lowVisionMaxSize     = 72
	styleBaseSizePx      = 13
)

// lowVision returns the saved low-vision setting and base text size (px).
// Defaults: on, 28 px. The size is always clamped to 16–72.
func (s *Server) lowVision(ctx context.Context) (enabled bool, sizePx int) {
	enabled, sizePx = lowVisionDefaultOn, lowVisionDefaultSize
	if v, ok, err := db.GetSetting(ctx, s.sqlDB, db.KeyLowVision); err != nil {
		log.Printf("read low-vision setting: %v", err)
	} else if ok {
		enabled = v == "1"
	}
	if v, ok, err := db.GetSetting(ctx, s.sqlDB, db.KeyLowVisionSize); err != nil {
		log.Printf("read low-vision size: %v", err)
	} else if ok {
		if n, err := strconv.Atoi(v); err == nil {
			sizePx = n
		}
	}
	return enabled, clampLowVisionSize(sizePx)
}

func clampLowVisionSize(px int) int {
	return max(lowVisionMinSize, min(lowVisionMaxSize, px))
}

// uiScale is the value for the --ui-scale CSS variable: "1" in normal mode.
func uiScale(enabled bool, sizePx int) string {
	if !enabled {
		return "1"
	}
	return fmt.Sprintf("%.3f", float64(sizePx)/styleBaseSizePx)
}

// pageLowVision returns the two values every full page template needs.
func (s *Server) pageLowVision(ctx context.Context) (lowVision bool, scale string) {
	on, size := s.lowVision(ctx)
	return on, uiScale(on, size)
}

// saveLowVision stores the low-vision fields of the settings form. It does
// nothing when the form has no lowvision_size field, so callers that post only
// the workspace or the profile do not switch low-vision mode off.
func (s *Server) saveLowVision(r *http.Request) {
	sizeText := r.FormValue("lowvision_size")
	if sizeText == "" {
		return
	}
	size, err := strconv.Atoi(sizeText)
	if err != nil {
		size = lowVisionDefaultSize
	}
	enabled := "0"
	if r.FormValue("lowvision") != "" {
		enabled = "1"
	}
	ctx := r.Context()
	if err := db.SetSetting(ctx, s.sqlDB, db.KeyLowVision, enabled); err != nil {
		log.Printf("save low-vision setting: %v", err)
	}
	if err := db.SetSetting(ctx, s.sqlDB, db.KeyLowVisionSize, strconv.Itoa(clampLowVisionSize(size))); err != nil {
		log.Printf("save low-vision size: %v", err)
	}
}
