package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"odontoarch/internal/chart"
	"odontoarch/internal/generalnotes"
	"odontoarch/internal/implants"
	"odontoarch/internal/treatments"
)

func (h *Handler) handleTreatmentPlansList(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	plans, err := h.deps.Treatments.ListPlans(patientID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plans)
}

func (h *Handler) handleTreatmentPlanCreate(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	plan, err := h.deps.Treatments.CreatePlan(patientID, userFromContext(r).ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, plan)
}

func (h *Handler) handleTreatmentPlanUpdate(w http.ResponseWriter, r *http.Request) {
	planID := r.PathValue("planId")
	var body struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	if err := h.deps.Treatments.UpdatePlanStatus(planID, body.Status, userFromContext(r).ID); err != nil {
		if errors.Is(err, treatments.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleTreatmentPlanApplyRetroactive marca o plano como um orçamento
// retroativo (migrado da solução antiga): grava a data original e, para os
// itens informados, se já foram realizados e o preço cobrado na época.
func (h *Handler) handleTreatmentPlanApplyRetroactive(w http.ResponseWriter, r *http.Request) {
	planID := r.PathValue("planId")
	var body struct {
		Date  string                             `json:"date"`
		Items []treatments.RetroactiveItemUpdate `json:"items"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	plan, err := h.deps.Treatments.ApplyRetroactive(planID, body.Date, body.Items, userFromContext(r).ID)
	if err != nil {
		if errors.Is(err, treatments.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (h *Handler) handleTreatmentPlanDelete(w http.ResponseWriter, r *http.Request) {
	planID := r.PathValue("planId")
	if err := h.deps.Treatments.DeletePlan(planID); err != nil {
		if errors.Is(err, treatments.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleTreatmentItemCreate(w http.ResponseWriter, r *http.Request) {
	planID := r.PathValue("planId")
	var item treatments.TreatmentItem
	if err := decodeJSON(r, &item); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	item.CreatedBy = userFromContext(r).ID
	created, err := h.deps.Treatments.CreateItem(planID, item)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleTreatmentItemUpdate(w http.ResponseWriter, r *http.Request) {
	itemID := r.PathValue("itemId")
	var item treatments.TreatmentItem
	if err := decodeJSON(r, &item); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	item.UpdatedBy = userFromContext(r).ID
	updated, err := h.deps.Treatments.UpdateItem(itemID, item)
	if err != nil {
		if errors.Is(err, treatments.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// handlePatientTreatmentItemQuickAdd cria um item de tratamento para o
// paciente sem exigir que o cliente já tenha um planId em mãos — usado pelo
// atalho de orçar procedimentos direto do odontograma. Reaproveita o plano
// de tratamento em aberto do paciente (ou cria um) via EnsureOpenPlan.
func (h *Handler) handlePatientTreatmentItemQuickAdd(w http.ResponseWriter, r *http.Request) {
	patientID := r.PathValue("id")
	var item treatments.TreatmentItem
	if err := decodeJSON(r, &item); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	userID := userFromContext(r).ID

	plan, err := h.deps.Treatments.EnsureOpenPlan(patientID, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	item.CreatedBy = userID
	created, err := h.deps.Treatments.CreateItem(plan.ID, item)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// handleTreatmentItemComplete marca um item de tratamento como concluído e,
// na sequência, deduz do estoque os produtos vinculados ao procedimento que
// o originou — uso único sempre, múltiplos usos só os confirmados em
// nearEmptyProductIds (ver internal/inventory.ConsumeForTreatmentItem). Se a
// dedução falhar depois que o status já foi salvo, o erro é reportado mas o
// item continua concluído — mesma postura pragmática do resto do código
// (sem transação distribuída entre os dois serviços).
func (h *Handler) handleTreatmentItemComplete(w http.ResponseWriter, r *http.Request) {
	itemID := r.PathValue("itemId")
	var body struct {
		NearEmptyProductIDs []string `json:"nearEmptyProductIds"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}

	item, err := h.deps.Treatments.GetItem(itemID)
	if err != nil {
		if errors.Is(err, treatments.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	userID := userFromContext(r).ID
	item.Status = "concluido"
	item.UpdatedBy = userID
	updated, err := h.deps.Treatments.UpdateItem(itemID, item)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.deps.Inventory.ConsumeForTreatmentItem(itemID, body.NearEmptyProductIDs, userID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	h.applyToothCompletionEffect(item, userID)

	writeJSON(w, http.StatusOK, updated)
}

// applyToothCompletionEffect atualiza automaticamente o odontograma (ou o
// histórico geral, se o item não tem dente nem ponto de mini-implante)
// quando um item de tratamento é concluído — melhor esforço, sem interromper
// a conclusão do item caso algo aqui falhe.
//   - Sem dente e sem ponto: cria uma nota geral, pra continuar aparecendo no
//     Histórico/Resumo mesmo sem nada pra marcar no odontograma (antes disso,
//     itens assim eram faturados mas desapareciam sem deixar rastro).
//   - Com dente: se o procedimento estiver marcado com MarksToothAusente (ex:
//     Extração), o dente inteiro vira "ausente". Se o procedimento for o
//     gatilho de bracket colado/removido (orçado manualmente, não pelo
//     atalho automático — ver maybeTriggerBracketProcedure), marca o
//     bracketStatus do dente em vez de mudar o status da face, preservando o
//     status atual (mesma lógica de handleSetBracketStatus). Caso contrário,
//     a face (ou dente inteiro, se orçado sem face específica) vira "tratado".
//   - Com ponto de mini-implante: o ponto vira "colocado".
func (h *Handler) applyToothCompletionEffect(item treatments.TreatmentItem, userID string) {
	if item.ToothNumber == nil && item.ImplantPointID == nil {
		h.recordToothlessCompletion(item, userID)
		return
	}
	var procName string
	marksAusente := false
	autoTrigger := ""
	if item.ProcedureID != nil {
		if proc, err := h.deps.Procedures.Get(*item.ProcedureID); err == nil {
			procName = proc.Name
			marksAusente = proc.MarksToothAusente
			autoTrigger = proc.AutoTrigger
		}
	}
	plan, err := h.deps.Treatments.GetPlan(item.TreatmentPlanID)
	if err != nil {
		return
	}
	if item.ImplantPointID != nil {
		_, _ = h.deps.Implants.Create(implants.Entry{
			PatientID: plan.PatientID,
			PointID:   *item.ImplantPointID,
			Status:    "colocado",
			Note:      fmt.Sprintf("Marcado automaticamente após conclusão de %s", item.Description),
			CreatedBy: userID,
		})
		return
	}
	note := "Marcado automaticamente após conclusão"
	if procName != "" {
		note = fmt.Sprintf("%s de %s", note, procName)
	}
	if marksAusente {
		_, _ = h.deps.Chart.Create(chart.ChartEntry{
			PatientID:   plan.PatientID,
			ToothNumber: *item.ToothNumber,
			Surface:     "",
			Status:      "ausente",
			Note:        note,
			CreatedBy:   userID,
		})
		return
	}
	if autoTrigger == "colado" || autoTrigger == "removido" {
		// Bracket é um atributo do dente inteiro (bracketStatus só existe na
		// entrada de surface=""), então é sempre aplicado ali, independente
		// de qual face foi selecionada ao orçar. Mas se o item foi orçado
		// numa face específica (ex: Vestibular, o lugar natural pra clicar
		// ao planejar "colar bracket nesse dente"), aquela face também tinha
		// sido marcada como "planejado" na hora — sem reverter ela também,
		// a face continua aparecendo como pendente pra sempre, mesmo com o
		// bracket já colado no dente inteiro.
		if item.Surface != "" {
			// A face vira "hígido" sempre — colar OU remover um bracket só
			// acontece numa face saudável, então isso não é uma suposição,
			// é fato clínico (a face oposta pode continuar cariada,
			// independente desta). StatusSilent: true porque essa mudança
			// não é uma decisão do dentista digna de virar uma linha no
			// histórico — é só a consequência lógica de concluir o
			// bracket, então some das telas de histórico (Por
			// visita/Por episódio) mas continua valendo pro estado atual
			// do odontograma.
			_, _ = h.deps.Chart.Create(chart.ChartEntry{
				PatientID:    plan.PatientID,
				ToothNumber:  *item.ToothNumber,
				Surface:      item.Surface,
				Status:       "higido",
				StatusSilent: true,
				Note:         note,
				CreatedBy:    userID,
			})
		}
		// Status aqui só preserva o que o dente inteiro já tinha (nunca é
		// forçado pra hígido — a face oposta pode estar cariada,
		// independente da face onde o bracket foi colado). Sem
		// StatusSilent: toda entrada de dente inteiro com bracketStatus
		// preenchido já é excluída da trilha de status pelo agrupamento em
		// episódios (ver groupHistoryIntoEpisodes), então marcar a flag
		// aqui seria redundante.
		_, _ = h.deps.Chart.Create(chart.ChartEntry{
			PatientID:     plan.PatientID,
			ToothNumber:   *item.ToothNumber,
			Surface:       "",
			Status:        h.currentWholeToothStatus(plan.PatientID, *item.ToothNumber),
			BracketStatus: autoTrigger,
			Note:          note,
			CreatedBy:     userID,
		})
		return
	}
	_, _ = h.deps.Chart.Create(chart.ChartEntry{
		PatientID:   plan.PatientID,
		ToothNumber: *item.ToothNumber,
		Surface:     item.Surface,
		Status:      "tratado",
		Note:        fmt.Sprintf("Marcado automaticamente após conclusão de %s", item.Description),
		CreatedBy:   userID,
	})
}

// currentWholeToothStatus busca o status atual do dente inteiro (não de uma
// face específica) — usado ao marcar bracketStatus via conclusão de item,
// pra preservar o status existente em vez de sobrescrevê-lo (mesma regra que
// upsertPendingWhole já aplica no frontend ao marcar bracket manualmente).
// Assume "higido" se não houver nenhum registro ainda.
func (h *Handler) currentWholeToothStatus(patientID string, toothNumber int) string {
	current, err := h.deps.Chart.CurrentStatus(patientID)
	if err != nil {
		return "higido"
	}
	for _, e := range current {
		if e.ToothNumber == toothNumber && e.Surface == "" {
			return e.Status
		}
	}
	return "higido"
}

// recordToothlessCompletion registra a conclusão de um item de tratamento
// sem dente nem ponto de mini-implante (ex: orçado direto pelo Financeiro,
// ou "Manutenção realizada") como uma nota geral — mesmo mecanismo já usado
// pelo campo "Procedimento sem dente" no odontograma, que já aparece no
// Histórico/Resumo. Sem isso, o item era faturado mas não deixava rastro
// nenhum no prontuário.
func (h *Handler) recordToothlessCompletion(item treatments.TreatmentItem, userID string) {
	plan, err := h.deps.Treatments.GetPlan(item.TreatmentPlanID)
	if err != nil {
		return
	}
	_, _ = h.deps.GeneralNotes.Create(generalnotes.Note{
		PatientID:   plan.PatientID,
		Description: fmt.Sprintf("%s (realizado)", item.Description),
		CreatedBy:   userID,
	})
}

func (h *Handler) handleTreatmentItemDelete(w http.ResponseWriter, r *http.Request) {
	itemID := r.PathValue("itemId")

	item, err := h.deps.Treatments.GetItem(itemID)
	hadItem := err == nil

	if err := h.deps.Treatments.DeleteItem(itemID); err != nil {
		if errors.Is(err, treatments.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if hadItem {
		h.revertPlannedMarking(item, userFromContext(r).ID)
	}

	w.WriteHeader(http.StatusNoContent)
}

// revertPlannedMarking desfaz a marcação "planejado" no odontograma/ponto de
// mini-implante quando o item de orçamento que a causou é excluído (ex:
// paciente desistiu do procedimento) — melhor esforço, sem interromper a
// exclusão caso algo aqui falhe. Só se aplica a itens que ainda estavam
// "planejado"; a UI não expõe excluir para itens concluídos, mas o guard
// evita reverter algo que já foi de fato realizado.
func (h *Handler) revertPlannedMarking(item treatments.TreatmentItem, userID string) {
	if item.Status != "planejado" {
		return
	}
	plan, err := h.deps.Treatments.GetPlan(item.TreatmentPlanID)
	if err != nil {
		return
	}
	note := fmt.Sprintf("Marcado automaticamente após exclusão de %s do orçamento", item.Description)

	if item.ImplantPointID != nil {
		// Mini-implante não tem um status "neutro" próprio (só
		// planejado/colocado/removido) — status vazio é a convenção interna
		// pra "sem marcação", equivalente ao dente voltar a não ter nenhuma
		// intervenção (ver comentário em implants.Entry.Status).
		_, _ = h.deps.Implants.Create(implants.Entry{
			PatientID: plan.PatientID,
			PointID:   *item.ImplantPointID,
			Status:    "",
			Note:      note,
			CreatedBy: userID,
		})
		return
	}
	if item.ToothNumber == nil {
		return
	}
	// Volta a face pro status que ela tinha antes de ser orçada (que pode
	// ser "cariado", "tratado" etc., não necessariamente "hígido" — cancelar
	// o orçamento não trata nada) em vez de assumir hígido às cegas. Se a
	// face nunca teve nenhum registro além do(s) "planejado", não há nada
	// pra restaurar: não cria nenhuma entrada (a ausência de registro já
	// aparece como hígido implícito na tela, sem precisar gravar isso como
	// se o dentista tivesse escolhido explicitamente esse status).
	previousStatus, ok := h.previousNonPlannedStatus(plan.PatientID, *item.ToothNumber, item.Surface)
	if !ok {
		return
	}
	_, _ = h.deps.Chart.Create(chart.ChartEntry{
		PatientID:   plan.PatientID,
		ToothNumber: *item.ToothNumber,
		Surface:     item.Surface,
		Status:      previousStatus,
		Note:        note,
		CreatedBy:   userID,
	})
}

// previousNonPlannedStatus busca, no histórico do dente/face, o status mais
// recente que não seja "planejado" — usado por revertPlannedMarking. Retorna
// ok=false se a face nunca teve nenhum registro além de "planejado" (nada a
// restaurar).
func (h *Handler) previousNonPlannedStatus(patientID string, toothNumber int, surface string) (string, bool) {
	history, err := h.deps.Chart.History(patientID)
	if err != nil {
		return "", false
	}
	for _, e := range history {
		if e.ToothNumber == toothNumber && e.Surface == surface && e.Status != "planejado" {
			return e.Status, true
		}
	}
	return "", false
}
