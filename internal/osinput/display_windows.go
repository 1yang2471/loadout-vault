//go:build windows

package osinput

import (
	"fmt"
	"math"
	"unsafe"

	"golang.org/x/sys/windows"
)

// devModeW mirrors the part of DEVMODEW we need. The struct must stay the
// documented 220 bytes: EnumDisplaySettingsW writes the full struct.
type devModeW struct {
	DeviceName         [32]uint16
	SpecVersion        uint16
	DriverVersion      uint16
	Size               uint16
	DriverExtra        uint16
	Fields             uint32
	PositionX          int32
	PositionY          int32
	DisplayOrientation uint32
	DisplayFixedOutput uint32
	Color              int16
	Duplex             int16
	YResolution        int16
	TTOption           int16
	Collate            int16
	FormName           [32]uint16
	LogPixels          uint16
	BitsPerPel         uint32
	PelsWidth          uint32
	PelsHeight         uint32
	DisplayFlags       uint32
	DisplayFrequency   uint32
	ICMMethod          uint32
	ICMIntent          uint32
	MediaType          uint32
	DitherType         uint32
	Reserved1          uint32
	Reserved2          uint32
	PanningWidth       uint32
	PanningHeight      uint32
}

var (
	user32                            = windows.NewLazySystemDLL("user32.dll")
	procGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	procEnumDisplaySettingsW          = user32.NewProc("EnumDisplaySettingsW")
	procGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
)

// The struct must match DEVMODEW exactly; a wrong dmSize makes
// EnumDisplaySettingsW write past the buffer.
var _ [220 - int(unsafe.Sizeof(devModeW{}))]struct{}
var _ [int(unsafe.Sizeof(devModeW{})) - 220]struct{}

const (
	smCXScreen          = 0
	smCYScreen          = 1
	enumCurrentSettings = 0xFFFFFFFF
)

// ensureDPIAwareness makes GetDpiForSystem report the real scale instead of
// always 96. The GUI carries a per-monitor-v2 manifest; the CLI binary and test
// binaries do not, and an unaware process gets 96 on every monitor.
func ensureDPIAwareness() {
	if err := procSetProcessDpiAwarenessContext.Find(); err == nil {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 is the handle -4.
		if ok, _, _ := procSetProcessDpiAwarenessContext.Call(^uintptr(3)); ok != 0 {
			return
		}
	}
	if err := procSetProcessDPIAware.Find(); err == nil {
		procSetProcessDPIAware.Call()
	}
}

func scalePercentFromDPI(dpi uint32) int {
	if dpi == 0 {
		return 0
	}
	return int(math.Round(float64(dpi) / 96 * 100))
}

// ReadDisplay reads the primary monitor size, refresh rate and DPI scale.
// Missing pieces are left at zero; a zero-size display is an error.
func ReadDisplay() (Display, error) {
	ensureDPIAwareness()
	width, _, _ := procGetSystemMetrics.Call(smCXScreen)
	height, _, _ := procGetSystemMetrics.Call(smCYScreen)

	mode := devModeW{}
	mode.Size = uint16(unsafe.Sizeof(mode))
	ok, _, _ := procEnumDisplaySettingsW.Call(0, enumCurrentSettings, uintptr(unsafe.Pointer(&mode)))
	refresh := 0
	if ok != 0 {
		if mode.PelsWidth > 0 {
			width = uintptr(mode.PelsWidth)
		}
		if mode.PelsHeight > 0 {
			height = uintptr(mode.PelsHeight)
		}
		// 1 means "hardware default"; 540 Hz and 24 Hz modes are real.
		if mode.DisplayFrequency > 1 && mode.DisplayFrequency <= 1000 {
			refresh = int(mode.DisplayFrequency)
		}
	}

	scale := 0
	if err := procGetDpiForSystem.Find(); err == nil {
		if dpi, _, _ := procGetDpiForSystem.Call(); dpi > 0 {
			scale = scalePercentFromDPI(uint32(dpi))
		}
	}
	if width == 0 || height == 0 {
		return Display{}, fmt.Errorf("display size is unavailable")
	}
	return Display{Width: int(width), Height: int(height), RefreshHz: refresh, ScalePercent: scale}, nil
}
