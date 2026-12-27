package pdf

import (
	"bytes"
	"testing"

	"odontoarch/internal/patients"
	"odontoarch/internal/treatments"
)

func TestRenderOrcamento(t *testing.T) {
	tooth := 16
	data := OrcamentoData{
		Patient:          patients.Patient{Name: "Maria da Silva Teste"},
		ProfessionalName: "dr.ramon",
		Plans: []treatments.TreatmentPlan{
			{
				ID: "plan-1", Status: "planejado",
				Items: []treatments.TreatmentItem{
					{ToothNumber: &tooth, Description: "Restauração", EstimatedCost: 25000, Status: "planejado"},
					{Description: "Limpeza", EstimatedCost: 15000, Status: "planejado"},
				},
			},
		},
	}

	var buf bytes.Buffer
	if err := RenderOrcamento(&buf, data); err != nil {
		t.Fatalf("RenderOrcamento: %v", err)
	}
	if string(buf.Bytes()[:5]) != "%PDF-" {
		t.Fatalf("saída não começa com o cabeçalho PDF esperado")
	}
}

func TestRenderOrcamentoEmpty(t *testing.T) {
	var buf bytes.Buffer
	err := RenderOrcamento(&buf, OrcamentoData{Patient: patients.Patient{Name: "Paciente Sem Plano"}})
	if err != nil {
		t.Fatalf("RenderOrcamento com dados vazios: %v", err)
	}
}
