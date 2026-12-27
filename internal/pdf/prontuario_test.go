package pdf

import (
	"bytes"
	"testing"

	"odontoarch/internal/chart"
	"odontoarch/internal/documents"
	"odontoarch/internal/ortho"
	"odontoarch/internal/patients"
)

func TestRenderProntuario(t *testing.T) {
	weeks := 5
	data := ProntuarioData{
		Patient: patients.Patient{
			Name: "Maria da Silva Teste", BirthDate: "1990-05-12", Phone: "(11) 99999-0000",
			CPF: "123.456.789-00", InsuranceType: "particular", Allergies: "Penicilina",
			Alerts: "Paciente ansiosa", MedicalHistory: "Hipertensão controlada", Notes: "Prefere atendimento pela manhã",
		},
		ProfessionalName: "dr.ramon",
		ChartCurrent: []chart.ChartEntry{
			{ToothNumber: 16, Surface: "oclusal", Status: "cariado"},
			{ToothNumber: 16, Surface: "", Status: "higido", BracketStatus: "colado"},
			{ToothNumber: 26, Surface: "", Status: "ausente"},
			{ToothNumber: 11, Surface: "vestibular", Status: "tratado"},
		},
		ChartHistory: []chart.ChartEntry{
			{ToothNumber: 16, Surface: "oclusal", Status: "cariado", Note: "Lesão identificada em exame de rotina", RecordedAt: "2026-06-01T10:00:00Z", CreatedByName: "dr.ramon"},
			{ToothNumber: 26, Surface: "", Status: "ausente", Note: "Extração realizada", RecordedAt: "2026-05-15T14:30:00Z", CreatedByName: "dr.ramon"},
		},
		OrthoTreatments: []ortho.OrthoTreatment{
			{
				ApplianceType: "Fixo metálico", Arch: "ambos", Status: "ativo", StartDate: "2026-01-10",
				ExpectedEndDate: "2027-06-10", Notes: "Paciente colaborativo", CreatedByName: "dr.ramon",
				Visits: []ortho.OrthoVisit{
					{VisitDate: "2026-06-10", UpperWire: "0.016 NiTi", LowerWire: "0.016 NiTi", ProcedureType: "ativacao", Notes: "Ativação de rotina", NextVisitWeeks: &weeks, CreatedByName: "dr.ramon"},
				},
			},
		},
		Documents: []documents.Document{
			{OriginalName: "radiografia-panoramica.jpg", MimeType: "image/jpeg", Phase: "inicial", UploadedAt: "2026-01-05T09:00:00Z", CreatedByName: "dr.ramon"},
		},
	}

	var buf bytes.Buffer
	if err := RenderProntuario(&buf, data); err != nil {
		t.Fatalf("RenderProntuario: %v", err)
	}
	if buf.Len() < 1000 {
		t.Fatalf("PDF gerado parece vazio demais: %d bytes", buf.Len())
	}
	if string(buf.Bytes()[:5]) != "%PDF-" {
		t.Fatalf("saída não começa com o cabeçalho PDF esperado")
	}
}

func TestRenderProntuarioEmpty(t *testing.T) {
	var buf bytes.Buffer
	err := RenderProntuario(&buf, ProntuarioData{Patient: patients.Patient{Name: "Paciente Sem Dados"}})
	if err != nil {
		t.Fatalf("RenderProntuario com dados vazios: %v", err)
	}
}
