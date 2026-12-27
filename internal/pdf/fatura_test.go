package pdf

import (
	"bytes"
	"testing"

	"odontoarch/internal/billing"
	"odontoarch/internal/patients"
	"odontoarch/internal/treatments"
)

func TestRenderFatura(t *testing.T) {
	tooth := 46
	data := FaturaData{
		Patient:          patients.Patient{Name: "Maria da Silva Teste"},
		ProfessionalName: "dr.ramon",
		Plans: []treatments.TreatmentPlan{
			{
				ID: "plan-1", Status: "em_andamento",
				Items: []treatments.TreatmentItem{
					{ToothNumber: &tooth, Description: "Tratamento de canal", EstimatedCost: 120000, Status: "concluido"},
					{Description: "Coroa provisória", EstimatedCost: 35000, Status: "planejado"},
				},
			},
		},
		Payments: []billing.Payment{
			{Amount: 50000, PaidAt: "2026-07-10", Method: "PIX"},
		},
	}

	var buf bytes.Buffer
	if err := RenderFatura(&buf, data); err != nil {
		t.Fatalf("RenderFatura: %v", err)
	}
	if string(buf.Bytes()[:5]) != "%PDF-" {
		t.Fatalf("saída não começa com o cabeçalho PDF esperado")
	}
}

func TestRenderFaturaEmpty(t *testing.T) {
	var buf bytes.Buffer
	err := RenderFatura(&buf, FaturaData{Patient: patients.Patient{Name: "Paciente Sem Fatura"}})
	if err != nil {
		t.Fatalf("RenderFatura com dados vazios: %v", err)
	}
}
