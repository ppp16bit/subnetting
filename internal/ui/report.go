package ui

import (
	"fmt"
	"io"
	"math/big"
	"net/netip"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/ppp16bit/subnetting/internal/network"
)

const (
	minReportWidth = 24
	maxReportWidth = 84
)

// Report is a one-shot calculation to print for a person, outside the TUI.
type Report struct {
	Network *network.NetworkInfo
	Split   *network.Split // nil when no split was requested
	Offset  *big.Int
	Page    []netip.Prefix
	Address func(netip.Addr) string
}

func (r Report) Render(output io.Writer, mode ColorMode, width int) string {
	styles := newStyles(newRenderer(output, mode, noColorRequested()))
	width = max(minReportWidth, min(width, maxReportWidth))
	family := "IPv6"
	if r.Network.IPv4 != nil {
		family = "IPv4"
	}
	parts := []string{
		renderHeader(styles, width, true, family, motion{}),
		renderResultWith(styles, r.Network, width, r.Address),
	}
	if r.Split != nil {
		parts = append(parts, r.renderSplit(styles, width))
	}
	return lipgloss.JoinVertical(lipgloss.Left, parts...) + "\n"
}

func (r Report) renderSplit(styles styleSet, width int) string {
	rows := []string{
		styles.eyebrowStyle.Render("SUBNETS"),
		styles.statLabelStyle.Render("TOTAL  ") + styles.statValueStyle.Render(formatDecimal(r.Split.Count().String())),
		styles.statLabelStyle.Render("ADDRESSES EACH  ") + styles.statValueStyle.Render(formatDecimal(r.Split.AddressesPerSubnet().String())),
		"",
	}
	next := new(big.Int).Add(r.Offset, big.NewInt(int64(len(r.Page))))
	indexWidth := len(new(big.Int).Sub(next, big.NewInt(1)).String())
	index := new(big.Int).Set(r.Offset)
	for _, child := range r.Page {
		rows = append(rows, styles.hintStyle.Render(fmt.Sprintf("%*s", indexWidth, index))+"  "+
			styles.statValueStyle.Render(r.Address(child.Addr()))+
			styles.stepStyle.Render(fmt.Sprintf("/%d", child.Bits())))
		index.Add(index, big.NewInt(1))
	}
	if next.Cmp(r.Split.Count()) < 0 {
		rows = append(rows, "", styles.hintStyle.Render("More available: --offset "+next.String()))
	}
	return renderFrame(styles.resultPanelStyle, width, strings.Join(rows, "\n"))
}
