package pdf

import (
	"fmt"
	"strconv"
	"time"
)

func nowBR() string {
	return time.Now().Format("02/01/2006 15:04")
}

// formatDateOnlyBR converte uma data no formato "2006-01-02" (ou já em
// branco) para o formato brasileiro dd/mm/aaaa usado no restante da UI.
func formatDateOnlyBR(iso string) string {
	if iso == "" {
		return ""
	}
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	return t.Format("02/01/2006")
}

// formatDateTimeBR converte um timestamp RFC3339 para o formato brasileiro
// dd/mm/aaaa hh:mm.
func formatDateTimeBR(iso string) string {
	if iso == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return iso
	}
	return t.Format("02/01/2006 15:04")
}

// formatCentsBR converte um valor em centavos para o formato de moeda
// brasileiro (ex: 123456 -> "R$ 1.234,56"), no mesmo estilo usado pelo
// frontend (Intl.NumberFormat pt-BR).
func formatCentsBR(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	reais := strconv.FormatInt(cents/100, 10)
	centavos := cents % 100

	grouped := make([]byte, 0, len(reais)+len(reais)/3)
	for i, c := range []byte(reais) {
		if i > 0 && (len(reais)-i)%3 == 0 {
			grouped = append(grouped, '.')
		}
		grouped = append(grouped, c)
	}

	return fmt.Sprintf("%sR$ %s,%02d", sign, grouped, centavos)
}
