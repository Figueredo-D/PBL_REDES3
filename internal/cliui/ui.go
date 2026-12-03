package cliui

import (
	"bufio"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Paleta de cores ANSI (100% stdlib, sem dependências externas).
const (
	Reset     = "\033[0m"
	Bold      = "\033[1m"
	Dim       = "\033[2m"
	Red       = "\033[31m"
	Green     = "\033[32m"
	Yellow    = "\033[33m"
	Blue      = "\033[34m"
	Magenta   = "\033[35m"
	Cyan      = "\033[36m"
	White     = "\033[97m"
	BrightRed = "\033[91m"
	BrightGrn = "\033[92m"
	BrightYel = "\033[93m"
	BrightCyn = "\033[96m"
)

// MenuItem representa uma opção individual dentro de um grupo do menu.
type MenuItem struct {
	Key   string
	Color string
	Label string
}

// MenuGroup agrupa opções relacionadas sob um subtítulo elegante.
type MenuGroup struct {
	Title string
	Items []MenuItem
}

// StripANSI remove códigos de escape ANSI para cálculo preciso de largura visual.
func StripANSI(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inEsc := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inEsc {
			if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') {
				inEsc = false
			}
			continue
		}
		if ch == '\033' && i+1 < len(s) && s[i+1] == '[' {
			inEsc = true
			i++
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}

// VisibleLen retorna a quantidade real de caracteres visíveis (runes) ignorando ANSI.
func VisibleLen(s string) int {
	return utf8.RuneCountInString(StripANSI(s))
}

// Truncate limita texto sem ANSI ao máximo de caracteres visíveis, adicionando "…" se necessário.
func Truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string(runes[:max-1]) + "…"
}

// PadRight preenche à direita com espaços considerando a largura visual (ANSI-safe).
func PadRight(s string, width int) string {
	v := VisibleLen(s)
	if v >= width {
		return s
	}
	return s + strings.Repeat(" ", width-v)
}

// PadLeft preenche à esquerda com espaços considerando a largura visual (ANSI-safe).
func PadLeft(s string, width int) string {
	v := VisibleLen(s)
	if v >= width {
		return s
	}
	return strings.Repeat(" ", width-v) + s
}

// Center centraliza uma string considerando a largura visual (ANSI-safe).
func Center(s string, width int) string {
	v := VisibleLen(s)
	if v >= width {
		return s
	}
	left := (width - v) / 2
	right := width - v - left
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", right)
}

// ShortKey abrevia chaves públicas/hashes longos para exibição limpa em tabelas.
func ShortKey(key string) string {
	if len(key) <= 16 {
		return key
	}
	return key[:8] + "…" + key[len(key)-6:]
}

// FormatMoneyCents formata centavos em R$ XX,XX.
func FormatMoneyCents(cents int64) string {
	return FormatMoneyFloat(float64(cents) / 100.0)
}

// FormatMoneyFloat formata reais em R$ XX,XX.
func FormatMoneyFloat(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	return "R$ " + strings.Replace(s, ".", ",", 1)
}

// FormatUnix formata um timestamp Unix em data/hora local legível.
func FormatUnix(ts int64) string {
	if ts <= 0 {
		return "-"
	}
	return time.Unix(ts, 0).Local().Format("02/01/2006 15:04")
}

// FormatRating formata nota média de reputação de forma amigável.
func FormatRating(avg float64, total int) string {
	if total == 0 {
		return Dim + "Sem aval." + Reset
	}
	color := BrightGrn
	if avg < 3.0 {
		color = BrightRed
	} else if avg < 4.0 {
		color = BrightYel
	}
	return fmt.Sprintf("%s★ %.1f%s %s(%d)%s", color+Bold, avg, Reset, Dim, total, Reset)
}

// StatusBadge devolve um selo colorido para status de reserva, escrow ou resposta.
func StatusBadge(status string) string {
	u := strings.ToUpper(strings.TrimSpace(status))
	switch u {
	case "CONFIRMED", "COMPLETED", "SUCCESS", "OK":
		return BrightGrn + Bold + "● " + u + Reset
	case "LOCKED", "PREPARED":
		return BrightCyn + Bold + "● " + u + Reset
	case "CANCELLED", "CANCELLED_BY_DRIVER":
		return BrightYel + Bold + "▲ " + u + Reset
	case "NO_SHOW", "ABORTED", "ERROR":
		return BrightRed + Bold + "✖ " + u + Reset
	default:
		return White + u + Reset
	}
}

// PrintBanner exibe o cabeçalho de boas-vindas do portal.
func PrintBanner(portalTitle, subtitle, accentColor string) {
	const w = 78
	fmt.Println()
	fmt.Printf(" %s╭%s╮%s\n", accentColor, strings.Repeat("─", w), Reset)
	fmt.Printf(" %s│%s%s%s│%s\n", accentColor, Reset, Center(Bold+White+"VAIJUNTO • CONSÓRCIO DESCENTRALIZADO DE CARONAS"+Reset, w), accentColor, Reset)
	fmt.Printf(" %s│%s%s%s│%s\n", accentColor, Reset, Center(accentColor+Bold+portalTitle+Reset, w), accentColor, Reset)
	if subtitle != "" {
		fmt.Printf(" %s│%s%s%s│%s\n", accentColor, Reset, Center(Dim+subtitle+Reset, w), accentColor, Reset)
	}
	fmt.Printf(" %s╰%s╯%s\n", accentColor, strings.Repeat("─", w), Reset)
}

// PrintSection exibe um título elegante de seção.
func PrintSection(title, accentColor string) {
	const totalWidth = 78
	label := " " + title + " "
	rem := totalWidth - VisibleLen(label) - 2
	if rem < 4 {
		rem = 4
	}
	fmt.Println()
	fmt.Printf(" %s╭─%s%s%s%s%s\n",
		accentColor, Reset,
		accentColor+Bold+label+Reset,
		accentColor, strings.Repeat("─", rem), Reset)
}

// PrintMenuBox exibe o menu principal agrupado por seções com alinhamento perfeito.
func PrintMenuBox(title string, metaLines []string, groups []MenuGroup, accentColor string) {
	const w = 78
	fmt.Println()
	fmt.Printf(" %s╭%s╮%s\n", accentColor, strings.Repeat("─", w), Reset)
	fmt.Printf(" %s│%s  %s  %s│%s\n", accentColor, Reset, PadRight(Bold+White+title+Reset, w-4), accentColor, Reset)
	for _, m := range metaLines {
		fmt.Printf(" %s│%s  %s  %s│%s\n", accentColor, Reset, PadRight(m, w-4), accentColor, Reset)
	}

	for _, g := range groups {
		fmt.Printf(" %s├%s┤%s\n", accentColor, strings.Repeat("─", w), Reset)
		if g.Title != "" {
			fmt.Printf(" %s│%s  %s  %s│%s\n", accentColor, Reset, PadRight(Dim+Bold+g.Title+Reset, w-4), accentColor, Reset)
		}
		for _, item := range g.Items {
			badge := fmt.Sprintf("%s[%s]%s", item.Color, item.Key, Reset)
			line := fmt.Sprintf("  %s  %s", badge, item.Label)
			fmt.Printf(" %s│%s  %s  %s│%s\n", accentColor, Reset, PadRight(line, w-4), accentColor, Reset)
		}
	}
	fmt.Printf(" %s╰%s╯%s\n", accentColor, strings.Repeat("─", w), Reset)
}

// PrintKeyValueCard renderiza um card de pares Chave -> Valor com bordas arredondadas.
func PrintKeyValueCard(title, accentColor string, rows [][2]string) {
	keyWidth := 0
	valWidth := 0
	for _, r := range rows {
		if l := VisibleLen(r[0]); l > keyWidth {
			keyWidth = l
		}
		if l := VisibleLen(r[1]); l > valWidth {
			valWidth = l
		}
	}
	inner := keyWidth + 3 + valWidth + 4
	if min := VisibleLen(title) + 6; inner < min {
		inner = min
	}
	if inner < 64 {
		inner = 64
	}
	valCol := inner - 4 - keyWidth - 3

	fmt.Println()
	fmt.Printf(" %s╭%s╮%s\n", accentColor, strings.Repeat("─", inner), Reset)
	if title != "" {
		fmt.Printf(" %s│%s  %s  %s│%s\n", accentColor, Reset, PadRight(accentColor+Bold+title+Reset, inner-4), accentColor, Reset)
		fmt.Printf(" %s├%s┤%s\n", accentColor, strings.Repeat("─", inner), Reset)
	}
	for _, r := range rows {
		line := fmt.Sprintf("%s %s %s",
			Dim+PadRight(r[0], keyWidth)+Reset,
			accentColor+"│"+Reset,
			PadRight(r[1], valCol))
		fmt.Printf(" %s│%s  %s  %s│%s\n", accentColor, Reset, PadRight(line, inner-4), accentColor, Reset)
	}
	fmt.Printf(" %s╰%s╯%s\n", accentColor, strings.Repeat("─", inner), Reset)
}

// PrintTable renderiza uma tabela Unicode perfeitamente alinhada (com suporte a ANSI e alinhamento à direita).
func PrintTable(headers []string, rows [][]string, rightAlign []bool, accentColor string) {
	if len(headers) == 0 {
		return
	}
	cols := len(headers)
	widths := make([]int, cols)
	for i, h := range headers {
		widths[i] = VisibleLen(h)
	}
	for _, row := range rows {
		for i := 0; i < cols && i < len(row); i++ {
			if l := VisibleLen(row[i]); l > widths[i] {
				widths[i] = l
			}
		}
	}

	buildBorder := func(left, mid, right string) string {
		var b strings.Builder
		b.WriteString(" " + accentColor + left)
		for i, w := range widths {
			b.WriteString(strings.Repeat("─", w+2))
			if i < cols-1 {
				b.WriteString(mid)
			}
		}
		b.WriteString(right + Reset)
		return b.String()
	}

	fmt.Println(buildBorder("┌", "┬", "┐"))

	// Cabeçalho
	fmt.Printf(" %s│%s", accentColor, Reset)
	for i, h := range headers {
		cell := PadRight(Bold+White+h+Reset, widths[i])
		if i < len(rightAlign) && rightAlign[i] {
			cell = PadLeft(Bold+White+h+Reset, widths[i])
		}
		fmt.Printf(" %s %s│%s", cell, accentColor, Reset)
	}
	fmt.Println()
	fmt.Println(buildBorder("├", "┼", "┤"))

	// Linhas
	for _, row := range rows {
		fmt.Printf(" %s│%s", accentColor, Reset)
		for i := 0; i < cols; i++ {
			val := ""
			if i < len(row) {
				val = row[i]
			}
			var cell string
			if i < len(rightAlign) && rightAlign[i] {
				cell = PadLeft(val, widths[i])
			} else {
				cell = PadRight(val, widths[i])
			}
			fmt.Printf(" %s %s│%s", cell, accentColor, Reset)
		}
		fmt.Println()
	}
	fmt.Println(buildBorder("└", "┴", "┘"))
}

// Prompt exibe um prompt limpo e estilizado.
func Prompt(label string) {
	fmt.Printf(" %s❯%s %s", BrightCyn+Bold, Reset, label)
}

// PrintSuccess exibe feedback de sucesso.
func PrintSuccess(msg string) {
	fmt.Printf("\n %s✔%s %s%s%s\n", BrightGrn+Bold, Reset, Green, msg, Reset)
}

// PrintError exibe feedback de erro.
func PrintError(code, msg string) {
	if code != "" {
		fmt.Printf("\n %s✖ [%s]%s %s\n", BrightRed+Bold, code, Reset, msg)
		return
	}
	fmt.Printf("\n %s✖ [ERRO]%s %s\n", BrightRed+Bold, Reset, msg)
}

// PrintWarn exibe um aviso estilizado.
func PrintWarn(msg string) {
	fmt.Printf("\n %s⚠%s %s%s%s\n", BrightYel+Bold, Reset, Yellow, msg, Reset)
}

// PrintInfo exibe uma mensagem informativa estilizada.
func PrintInfo(msg string) {
	fmt.Printf("\n %sℹ%s %s\n", BrightCyn+Bold, Reset, msg)
}

// WaitContinue pausa brevemente antes de redesenhar o menu principal.
func WaitContinue(scanner *bufio.Scanner) {
	fmt.Printf("\n %sPressione [Enter] para voltar ao menu...%s", Dim, Reset)
	scanner.Scan()
}
