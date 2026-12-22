package M3u8Downloader

import (
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

// 30  40  黑色
// 31  41  红色
// 32  42  绿色
// 33  43  黄色
// 34  44  蓝色
// 35  45  紫红色
// 36  46  青蓝色
// 37  47  白色
const (
	LinuxTerminal        ModelType = true
	WindowsCmd           ModelType = false
	Highlight            ShowType  = 1
	Flicker              ShowType  = 5
	BasicCompletedIcon   rune      = '█'
	BasicUnCompletedIcon byte      = ' '
)

// 前景颜色
const (
	FrontBlack PrintColor = 30 + iota
	FrontRed
	FrontGreen
	FrontYellow
	FrontBlue
	FrontAmaranth
	FrontUltramarine
	FrontWhite
)

// 背景颜色
const (
	BackBlack PrintColor = 40 + iota
	BackRed
	BackGreen
	BackYellow
	BackBlue
	BackAmaranth
	BackUltramarine
	BackWhite
)

var (
	printModel = map[ModelType]string{
		LinuxTerminal: "\rProgress:[\u001B[%d;%d;%dm%s\u001B[0m] %3.2f%% Completed:[%3d] Total:[%3d]",
		WindowsCmd:    "\rProgress:[%s] %3.2f%% Completed:[%3d] Total:[%3d]",
	}
)

type ShowType int
type PrintColor int
type ModelType bool
type ModelFunc func([]byte, float32, int64, int64)

type Bar interface {
	// Play 执行一次记录
	Update(cur int64)
	// Finish 完成处理方法，在完成后会将相关数据归零，以便重新使用
	Finish()
	// Setting 设置信息方法，通过此方法调用其他设置方法
	Setting() *BarConfig
	// UpdateConfig 更新配置信息对象
	UpdateConfig(newConfig *BarConfig)
	// ReSetRange 重新设置范围
	ReSetRange(start, total int64)
}

// X  0  终端默认设置
//
//	1  高亮显示
//
// X  4  使用下划线
//
//	5  闪烁
//
// X  7  反白显示
// X  8  不可见
type __bar struct {
	percent         float32 //百分比
	currentPosition int64   //当前进度位置
	total           int64   //总进度
	bar             []byte  //进度条
	left            int
	right           int
	config          *BarConfig //进度条配置
	startTime       time.Time
}

type BarConfig struct {
	completedIcon   rune       //已完成的图案
	unCompletedIcon byte       //未完成的图案
	frontColor      PrintColor // 前景色
	backColor       PrintColor //背景色
	showWay         ShowType   //显示方式
	printModel      ModelType  //打印模式
	printFunc       ModelFunc  //两种打印模式下的打印函数
}

// NewBar 创建进度条对象，显示模式默认为在Linux Terminal下
// 默认范围:[0，total),默认显示图案：=，默认显示颜色：绿色（32）
func NewBar(total int64) Bar {
	return NewOptionWithGraphAndModel(0, total, BasicCompletedIcon, LinuxTerminal)
}

// NewOptionWithGraphAndModel 创建自定义范围、图案的进度条对象，并自定义显示模式
func NewOptionWithGraphAndModel(start, total int64, completedIcon rune, model ModelType) Bar {
	config := NewDefaultBarConfig()
	config.completedIcon = completedIcon
	config.printModel = model
	return NewBarWithConfig(start, total, config)
}

// NewDefaultBarConfig 创建默认配置对象
func NewDefaultBarConfig() *BarConfig {
	return &BarConfig{
		completedIcon: BasicCompletedIcon,
		//unCompletedIcon: BasicUnCompletedIcon,
		frontColor: FrontGreen,
		backColor:  BackBlack,
		showWay:    Highlight,
		printModel: LinuxTerminal,
		printFunc:  nil,
	}
}

// NewBarWithConfig 通过自定义配置对象创建进度条对象
func NewBarWithConfig(start, total int64, config *BarConfig) Bar {
	b := &__bar{
		currentPosition: start,
		total:           total,
		percent:         0.0,
		bar:             make([]byte, 201),
		config:          config,
		left:            0,
		right:           50,
		startTime:       time.Now(),
	}
	b.config.SetShowModel(b.config.printModel)
	//fill the area of uncompleted with the uncompleted icon
	for i := 0; i < 50; i++ {
		b.bar[i] = BasicUnCompletedIcon //b.config.unCompletedIcon
	}
	return b
}

// Setting 设置入口
func (b *__bar) Setting() *BarConfig {
	return b.config
}

// UpdateConfig 更新配置信息，将新的结构体传入，替换原有的结构体
func (b *__bar) UpdateConfig(newConfig *BarConfig) {
	b.config = newConfig
}

// SetShowModel 设置显示模式
func (bc *BarConfig) SetShowModel(model ModelType) {
	bc.printModel = model
	if model {
		bc.printFunc = bc.printInLinux
	} else {
		bc.printFunc = bc.printInWindows
	}
}

// SetCompletedIcon 设置已完成进度的显示图案
func (bc *BarConfig) SetCompletedIcon(icon rune) {
	if utf8.RuneLen(icon) < 0 {
		bc.completedIcon = BasicCompletedIcon
	} else {
		bc.completedIcon = icon
	}
}

//// SetUnCompletedIcon 设置未完成进度的显示图案
//func (bc *BarConfig) SetUnCompletedIcon(icon byte) {
//	bc.unCompletedIcon = icon
//}

// SetCursorIcon 设置游标的显示图案
func (bc *BarConfig) SetCursorIcon(icon rune) {
	bc.completedIcon = icon
}

// SetFrontColorInTerminal 设置显示的前景颜色
// 若颜色值异常，则默认为绿色
func (bc *BarConfig) SetFrontColorInTerminal(color PrintColor) {
	if color < 30 || color > 37 {
		color = 32
	}
	bc.frontColor = color
}

// SetBackColorInTerminal 设置显示的前景颜色
// 若颜色值异常，则默认为绿色
func (bc *BarConfig) SetBackColorInTerminal(color PrintColor) {
	if color < 40 || color > 47 {
		color = 40
	}
	bc.backColor = color
}

// ReSetRange 重新设置范围
func (b *__bar) ReSetRange(start, total int64) {
	b.currentPosition = start
	b.total = total
	b.startTime = time.Now()
}

// getPercent 获取当前状态百分比
func (b *__bar) getPercent() float32 {
	return float32(b.currentPosition) / float32(b.total) * 100
}

func (b *__bar) renderBar(filled int) []byte {
	const barWidth = 50
	if filled > barWidth {
		filled = barWidth
	}
	var buf strings.Builder
	for i := 0; i < filled; i++ {
		buf.WriteRune(b.config.completedIcon)
	}
	for i := filled; i < barWidth; i++ {
		buf.WriteByte(BasicUnCompletedIcon)
	}
	return []byte(buf.String())
}

// Update 执行一次记录
func (b *__bar) Update(cur int64) {
	if b.total <= 0 {
		return
	}
	if cur < b.currentPosition {
		return
	}
	if cur > b.total {
		cur = b.total
	}
	b.currentPosition = cur
	b.percent = b.getPercent()

	const barWidth = 50
	filled := int(b.currentPosition * barWidth / b.total)
	b.config.printFunc(b.renderBar(filled), b.percent, b.currentPosition, b.total)
}

func formatBytesPerSec(bps float64) string {
	switch {
	case bps >= 1024*1024:
		return fmt.Sprintf("%.1f MB/s", bps/(1024*1024))
	case bps >= 1024:
		return fmt.Sprintf("%.1f KB/s", bps/1024)
	default:
		return fmt.Sprintf("%.0f B/s", bps)
	}
}

func formatETA(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	totalSec := int64(d.Round(time.Second) / time.Second)
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	s := totalSec % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// UpdateWithBytes updates the progress bar along with live throughput and ETA.
func (b *__bar) UpdateWithBytes(cur, bytesDone int64) {
	if b.total <= 0 {
		return
	}
	if cur < b.currentPosition {
		return
	}
	if cur > b.total {
		cur = b.total
	}
	b.currentPosition = cur
	b.percent = b.getPercent()

	const barWidth = 50
	filled := int(b.currentPosition * barWidth / b.total)
	barStr := string(b.renderBar(filled))

	speedStr := "--"
	etaStr := "--:--"
	elapsed := time.Since(b.startTime)
	if elapsed > 0 && b.currentPosition > 0 {
		if bytesDone > 0 {
			speedStr = formatBytesPerSec(float64(bytesDone) / elapsed.Seconds())
		}
		if b.currentPosition >= b.total {
			etaStr = "00:00"
		} else {
			remaining := time.Duration(float64(elapsed) * float64(b.total-b.currentPosition) / float64(b.currentPosition))
			etaStr = formatETA(remaining)
		}
	}

	if b.config.printModel {
		_, _ = fmt.Fprintf(os.Stdout, "\rProgress:[\u001B[%d;%d;%dm%s\u001B[0m] %6.2f%% [%3d/%3d] %8s ETA %s   ",
			b.config.showWay, b.config.backColor, b.config.frontColor, barStr, b.percent, b.currentPosition, b.total, speedStr, etaStr)
	} else {
		_, _ = fmt.Fprintf(os.Stdout, "\rProgress:[%s] %6.2f%% [%3d/%3d] %8s ETA %s   ",
			barStr, b.percent, b.currentPosition, b.total, speedStr, etaStr)
	}
}

// printInLinux 在linux模式下的打印函数
func (bc *BarConfig) printInLinux(str []byte, percent float32, currPos, total int64) {
	_, _ = fmt.Fprintf(os.Stdout, printModel[bc.printModel], bc.showWay, bc.backColor, bc.frontColor, string(str), percent, currPos, total)
}

// printInWindows windows模式下的打印函数
func (bc *BarConfig) printInWindows(str []byte, percent float32, currPos, total int64) {
	_, _ = fmt.Fprintf(os.Stdout, printModel[bc.printModel], string(str), percent, currPos, total)
}

// Finish 完成处理方法，在完成后会将相关数据归零，以便重新使用
func (b *__bar) Finish() {
	fmt.Printf("\n")
	b.left = 0
	b.right = 50
	b.currentPosition = 0
	b.percent = 0.0
	b.startTime = time.Now()
}
